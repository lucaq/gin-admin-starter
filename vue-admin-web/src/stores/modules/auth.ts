import { t } from '@/i18n'
import { ApiError } from '@/utils/request'
import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import * as adminApi from '@/api/admin'
import type { LoginResult, MenuItem, SessionUser } from '@/types/menu'
import type { UserProfileInput } from '@/types/account'
import {
  clearSession,
  onSessionChange,
  readSession,
  saveSession,
  updateSavedSession,
} from '@/utils/storage'
import { hasPermission } from '@/utils/permission'
import { useRbacStore } from './rbac'

export const useAuthStore = defineStore('auth', () => {
  const token = ref('')
  const user = ref<SessionUser | null>(null)
  const permissions = ref<string[]>([])
  const menus = ref<MenuItem[]>([])
  let restorePromise: Promise<boolean> | null = null

  const isLoggedIn = computed(() => Boolean(token.value && user.value))

  function applySession(session: LoginResult) {
    token.value = session.tokens.access_token
    const unchanged =
      user.value?.id === session.user.id &&
      JSON.stringify(permissions.value) === JSON.stringify(session.permissions)
    user.value = session.user
    if (!unchanged) permissions.value = session.permissions
    menus.value = session.menus
  }

  function clearLocal() {
    token.value = ''
    user.value = null
    permissions.value = []
    menus.value = []
    useRbacStore().clear()
  }

  onSessionChange((session) => {
    if (session) applySession(session)
    else clearLocal()
  })

  async function restore() {
    if (isLoggedIn.value) return true
    if (restorePromise) return restorePromise
    const saved = readSession()
    if (!saved?.tokens?.access_token || !saved.tokens.refresh_token) {
      if (saved) clearSession()
      return false
    }

    restorePromise = adminApi
      .currentSession(saved)
      .then(async (session) => {
        applySession(session)
        updateSavedSession(session)
        if (!session.user.mustChangePassword)
          await useRbacStore()
            .loadCoreData()
            .catch(() => undefined)
        return true
      })
      .catch((error: unknown) => {
        const current = readSession()
        if (error instanceof ApiError && error.status === 401) {
          if (
            current?.tokens.refresh_token.split('.')[0] === saved.tokens.refresh_token.split('.')[0]
          ) {
            clearSession()
            clearLocal()
          }
          return false
        }
        if (
          current?.tokens.refresh_token.split('.')[0] === saved.tokens.refresh_token.split('.')[0]
        ) {
          applySession(current)
          return true
        }
        return false
      })
      .finally(() => {
        restorePromise = null
      })
    return restorePromise
  }

  async function login(
    username: string,
    password: string,
    remember: boolean,
    captchaId: string,
    captchaAnswer: string,
  ) {
    const session = await adminApi.login(username, password, remember, captchaId, captchaAnswer)
    applySession(session)
    saveSession(session, remember)
    if (!session.user.mustChangePassword)
      await useRbacStore()
        .loadCoreData(true)
        .catch(() => undefined)
  }

  async function logout() {
    try {
      if (token.value) await adminApi.logout()
    } finally {
      clearSession()
      clearLocal()
    }
  }

  async function updateOwnProfile(profile: UserProfileInput) {
    await adminApi.updateProfile(profile)
    const saved = readSession()
    if (!saved) throw new Error(t('当前会话已失效'))
    const session = await adminApi.currentSession(saved)
    applySession(session)
    updateSavedSession(session)
    return session.user
  }

  async function changeOwnPassword(currentPassword: string, newPassword: string) {
    await adminApi.changePassword(currentPassword, newPassword)
    clearSession()
    clearLocal()
  }

  function can(required: string | string[], match: 'some' | 'every' = 'some') {
    return hasPermission(required, permissions.value, match)
  }

  return {
    token,
    user,
    permissions,
    menus,
    isLoggedIn,
    restore,
    login,
    logout,
    clearLocal,
    updateOwnProfile,
    changeOwnPassword,
    can,
  }
})
