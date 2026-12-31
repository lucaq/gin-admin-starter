import { Modal } from "antd";
import { t } from "@/i18n";
import { ApiError } from "@/utils/request";
import { create } from "zustand";

import * as adminApi from "@/api/admin";
import type { UserProfileInput } from "@/types/account";
import type { LoginResult, MenuItem, SessionUser } from "@/types/menu";
import { hasPermission } from "@/utils/permission";
import {
  clearSession,
  onSessionChange,
  readSession,
  saveSession,
  updateSavedSession,
} from "@/utils/storage";
import { useRbacStore } from "@/stores/rbac";

interface AuthState {
  token: string;
  user: SessionUser | null;
  permissions: string[];
  menus: MenuItem[];
  restored: boolean;
  restoring: boolean;
  applySession: (session: LoginResult) => void;
  restore: () => Promise<boolean>;
  login: (
    username: string,
    password: string,
    remember: boolean,
    captchaId: string,
    captchaAnswer: string,
  ) => Promise<void>;
  logout: () => Promise<void>;
  clearLocal: () => void;
  updateOwnProfile: (profile: UserProfileInput) => Promise<SessionUser>;
  changeOwnPassword: (
    currentPassword: string,
    newPassword: string,
  ) => Promise<void>;
  can: (required: string | string[]) => boolean;
}

let restorePromise: Promise<boolean> | null = null;

export const useAuthStore = create<AuthState>((set, get) => ({
  token: "",
  user: null,
  permissions: [],
  menus: [],
  restored: false,
  restoring: false,

  applySession: (session) =>
    set({
      token: session.tokens.access_token,
      user: session.user,
      permissions:
        get().user?.id === session.user.id &&
        JSON.stringify(get().permissions) ===
          JSON.stringify(session.permissions)
          ? get().permissions
          : session.permissions,
      menus: session.menus,
    }),

  clearLocal: () => {
    Modal.destroyAll();
    set({ token: "", user: null, permissions: [], menus: [] });
    useRbacStore.getState().clear();
  },

  restore: async () => {
    if (get().token && get().user) {
      set({ restored: true });
      return true;
    }
    if (restorePromise) return restorePromise;
    const saved = readSession();
    if (!saved) {
      set({ restored: true });
      return false;
    }

    set({ restoring: true });
    restorePromise = adminApi
      .currentSession(saved)
      .then(async (session) => {
        get().applySession(session);
        updateSavedSession(session);
        if (!session.user.mustChangePassword)
          await useRbacStore
            .getState()
            .loadCoreData()
            .catch(() => undefined);
        return true;
      })
      .catch((error: unknown) => {
        const current = readSession();
        if (error instanceof ApiError && error.status === 401) {
          if (
            current?.tokens.refresh_token.split(".")[0] ===
            saved.tokens.refresh_token.split(".")[0]
          ) {
            clearSession();
            get().clearLocal();
          }
          return false;
        }
        // Keep the cached login on temporary failures; every API request
        // is still checked by the server.
        if (
          current?.tokens.refresh_token.split(".")[0] ===
          saved.tokens.refresh_token.split(".")[0]
        ) {
          get().applySession(current);
          return true;
        }
        return false;
      })
      .finally(() => {
        set({ restored: true, restoring: false });
        restorePromise = null;
      });
    return restorePromise;
  },

  login: async (username, password, remember, captchaId, captchaAnswer) => {
    const session = await adminApi.login(
      username,
      password,
      remember,
      captchaId,
      captchaAnswer,
    );
    get().applySession(session);
    saveSession(session, remember);
    set({ restored: true });
    if (!session.user.mustChangePassword)
      await useRbacStore
        .getState()
        .loadCoreData(true)
        .catch(() => undefined);
  },

  logout: async () => {
    try {
      if (get().token) await adminApi.logout();
    } finally {
      clearSession();
      get().clearLocal();
    }
  },

  updateOwnProfile: async (profile) => {
    await adminApi.updateProfile(profile);
    const saved = readSession();
    if (!saved) throw new Error(t("当前会话已失效"));
    const session = await adminApi.currentSession(saved);
    get().applySession(session);
    updateSavedSession(session);
    return session.user;
  },

  changeOwnPassword: async (currentPassword, newPassword) => {
    await adminApi.changePassword(currentPassword, newPassword);
    clearSession();
    get().clearLocal();
  },

  can: (required) => hasPermission(get().permissions, required),
}));

onSessionChange((session) => {
  if (session) useAuthStore.getState().applySession(session);
  else useAuthStore.getState().clearLocal();
});
