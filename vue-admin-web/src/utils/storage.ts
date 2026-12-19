import type { LoginResult } from '@/types/menu'
import { storageKey } from '@/config/app'

const SESSION_KEY = storageKey('session', 3)
type SessionListener = (session: LoginResult | null) => void
const listeners = new Set<SessionListener>()

function notify(session: LoginResult | null) {
  listeners.forEach((listener) => listener(session))
}

export function saveSession(session: LoginResult, remember: boolean) {
  localStorage.removeItem(SESSION_KEY)
  sessionStorage.removeItem(SESSION_KEY)
  const storage = remember ? localStorage : sessionStorage
  storage.setItem(SESSION_KEY, JSON.stringify(session))
  notify(session)
}

export function readSession(): LoginResult | null {
  const raw = sessionStorage.getItem(SESSION_KEY) ?? localStorage.getItem(SESSION_KEY)
  if (!raw) return null

  try {
    const session = JSON.parse(raw) as LoginResult
    if (
      !session ||
      typeof session !== 'object' ||
      typeof session.tokens?.access_token !== 'string' ||
      typeof session.tokens?.refresh_token !== 'string' ||
      typeof session.user?.id !== 'number' ||
      !Array.isArray(session.permissions) ||
      !Array.isArray(session.menus)
    ) {
      clearSession()
      return null
    }
    return session
  } catch {
    clearSession()
    return null
  }
}

export function clearSession() {
  localStorage.removeItem(SESSION_KEY)
  sessionStorage.removeItem(SESSION_KEY)
  notify(null)
}

export function updateSavedSession(session: LoginResult) {
  if (sessionStorage.getItem(SESSION_KEY)) {
    sessionStorage.setItem(SESSION_KEY, JSON.stringify(session))
    notify(session)
    return
  }
  if (localStorage.getItem(SESSION_KEY)) {
    localStorage.setItem(SESSION_KEY, JSON.stringify(session))
    notify(session)
  }
}

export function onSessionChange(listener: SessionListener) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}
