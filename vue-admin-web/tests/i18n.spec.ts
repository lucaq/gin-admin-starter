import { beforeEach, describe, expect, it, vi } from 'vitest'

describe('UI locale and stable seed display', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.resetModules()
  })
  it('starts in English even on a Simplified Chinese browser', async () => {
    vi.stubGlobal('navigator', { language: 'zh-CN', languages: ['zh-CN'] })
    try {
      const i = await import('@/i18n')
      expect(i.locale.value).toBe('en')
      expect(i.t('首页')).toBe('Home')
      expect(document.documentElement.lang).toBe('en')
      expect(i.elementLocale().name).toBe('en')
    } finally {
      vi.unstubAllGlobals()
    }
  })
  it('switches immediately and persists preference', async () => {
    const i = await import('@/i18n')
    i.setLocale('zh-CN')
    expect(i.t('首页')).toBe('首页')
    expect(document.documentElement.lang).toBe('zh-CN')
    expect(i.elementLocale().name).toBe('zh-cn')
    i.setLocale('bad-input')
    expect(i.locale.value).toBe('zh-CN')
    vi.resetModules()
    expect((await import('@/i18n')).locale.value).toBe('zh-CN')
  })
  it('translates only matching stable code and unchanged seed labels', async () => {
    const i = await import('@/i18n')
    expect(i.menuTitle('Dashboard', '工作台')).toBe('Dashboard')
    expect(i.menuTitle('Custom', '工作台')).toBe('工作台')
    expect(i.menuTitle('Dashboard', '自定义标题')).toBe('自定义标题')
    expect(i.menuTitle('constructor', '工作台')).toBe('工作台')
    expect(i.departmentName('example-org', '示例组织')).toBe('Example Organization')
    expect(i.roleName('super_admin', '超级管理员')).toBe('Super Administrator')
    expect(i.jobName('system-admin', '系统管理员')).toBe('System Administrator')
    expect(i.dictionaryLabel('sys_user_gender', '男', '男')).toBe('Male')
    expect(i.dictionaryLabel('custom_gender', '男', '男')).toBe('男')
    expect(i.dictionaryLabel('sys_user_gender', '男', '自填')).toBe('自填')
    i.setLocale('zh-CN')
    expect(i.menuTitle('Dashboard', '工作台')).toBe('工作台')
    expect(i.dictionaryLabel('sys_user_gender', '男', '男')).toBe('男')
  })
})
