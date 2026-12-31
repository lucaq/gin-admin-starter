import { t } from "@/i18n";
import type {
  AccountSessionRecord,
  LoginLogRecord,
  SecuritySummary,
  UserProfileInput,
} from "@/types/account";
import type {
  LoginResult,
  MenuItem,
  SessionUser,
  TokenPair,
} from "@/types/menu";
import { apiRequest } from "@/utils/request";
import { readSession } from "@/utils/storage";
import type { BackendPage } from "./common";

interface BackendUserSummary {
  id: number;
  username: string;
  nickname: string;
  avatar: string;
  gender: string;
  phone: string;
  email: string;
  department: { id: number; name: string; code?: string };
  roles: Array<{ id: number; code: string; name: string; level: number }>;
  jobs: Array<{ id: number; code: string; name: string }>;
  role: string;
  roleName: string;
  super_admin: boolean;
  must_change_password: boolean;
  auth_version: number;
}

interface BackendBootstrap {
  token: string;
  tokens: TokenPair;
  user: BackendUserSummary;
  permissions: string[];
  menus: MenuItem[];
}

interface BackendMe {
  user: BackendUserSummary;
  permissions: string[];
}

export interface CaptchaChallenge {
  captchaId: string;
  image: string;
  expiresIn: number;
}

function sessionUser(user: BackendUserSummary): SessionUser {
  return {
    id: user.id,
    username: user.username,
    nickname: user.nickname,
    avatar: user.avatar || user.nickname.slice(0, 1),
    role: user.role,
    roleName: user.roleName || user.roles.map((role) => role.name).join("、"),
    gender: user.gender || "未设置",
    phone: user.phone,
    email: user.email,
    department: user.department,
    roles: user.roles,
    jobs: user.jobs,
    superAdmin: user.super_admin,
    mustChangePassword: user.must_change_password,
    authVersion: user.auth_version,
  };
}

export async function login(
  username: string,
  password: string,
  remember: boolean,
  captchaId: string,
  captchaAnswer: string,
) {
  const data = await apiRequest<BackendBootstrap>({
    method: "POST",
    url: "/auth/login",
    data: {
      username,
      password,
      remember,
      captcha_id: captchaId,
      captcha_answer: captchaAnswer,
    },
  });
  return { ...data, user: sessionUser(data.user) } satisfies LoginResult;
}

export async function captcha(): Promise<CaptchaChallenge> {
  const data = await apiRequest<{
    captcha_id: string;
    image: string;
    expires_in: number;
  }>({ method: "GET", url: "/auth/captcha" });
  return {
    captchaId: data.captcha_id,
    image: data.image,
    expiresIn: data.expires_in,
  };
}

export function logout() {
  return apiRequest<void>({ method: "DELETE", url: "/auth/logout" });
}

export async function currentSession(saved: LoginResult): Promise<LoginResult> {
  const [me, menus] = await Promise.all([
    apiRequest<BackendMe>({ method: "GET", url: "/auth/me" }),
    apiRequest<MenuItem[]>({ method: "GET", url: "/auth/menus" }),
  ]);
  const active = readSession();
  if (
    !active ||
    active.tokens.refresh_token.split(".")[0] !==
      saved.tokens.refresh_token.split(".")[0]
  ) {
    throw new Error(t("登录状态已变更"));
  }
  return {
    ...active,
    token: active.tokens.access_token,
    user: sessionUser(me.user),
    permissions: me.permissions,
    menus,
  };
}

export function updateProfile(profile: UserProfileInput) {
  return apiRequest<void>({
    method: "PATCH",
    url: "/auth/profile",
    data: profile,
  });
}

export function changePassword(currentPassword: string, newPassword: string) {
  return apiRequest<void>({
    method: "PUT",
    url: "/auth/password",
    data: { current_password: currentPassword, new_password: newPassword },
  });
}

export async function securitySummary(): Promise<SecuritySummary> {
  const data = await apiRequest<{
    password_changed_at: string | null;
    must_change_password: boolean;
    active_sessions: number;
  }>({ method: "GET", url: "/auth/security" });
  return {
    passwordChangedAt: data.password_changed_at,
    mustChangePassword: data.must_change_password,
    activeSessions: data.active_sessions,
  };
}

export function ownSessions() {
  return apiRequest<AccountSessionRecord[]>({
    method: "GET",
    url: "/auth/sessions",
  });
}

export function revokeOwnSession(id: string) {
  return apiRequest<void>({
    method: "DELETE",
    url: `/auth/sessions/${encodeURIComponent(id)}`,
  });
}

export async function ownLoginLogs() {
  const data = await apiRequest<BackendPage<LoginLogRecord>>({
    method: "GET",
    url: "/auth/login-logs",
    params: { page: 1, page_size: 100 },
  });
  return data.items;
}
