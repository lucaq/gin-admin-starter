import { beforeEach, describe, expect, it } from 'vitest'
import { clearSession, readSession, saveSession } from '@/utils/storage'
import { storageKey } from '@/config/app'
import type { LoginResult } from '@/types/menu'

const session: LoginResult = {
  token: 'access',
  tokens: {
    access_token: 'access',
    refresh_token: 'refresh',
    token_type: 'Bearer',
    expires_at: '2026-08-13T12:00:00Z',
    expires_in: 900,
  },
  user: {
    id: 1,
    username: 'admin',
    nickname: 'Admin',
    avatar: 'A',
    role: 'super_admin',
    roleName: 'Super administrator',
    gender: '未设置',
    phone: '',
    email: '',
    department: { id: 1, name: 'Root' },
    roles: [],
    jobs: [],
    superAdmin: true,
    mustChangePassword: false,
    authVersion: 1,
  },
  permissions: ['*:*:*'],
  menus: [],
}

describe('session storage', () => {
  beforeEach(() => clearSession())

  it('stores persistent and tab sessions in only one storage', () => {
    saveSession(session, true)
    expect(readSession()).toEqual(session)
    expect(localStorage.length).toBe(1)
    expect(sessionStorage.length).toBe(0)

    saveSession(session, false)
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(1)
  })

  it('rejects malformed or incomplete browser session data', () => {
    localStorage.setItem(storageKey('session', 3), JSON.stringify({ token: 'legacy-only-token' }))
    expect(readSession()).toBeNull()
    expect(localStorage.length).toBe(0)
  })
})
