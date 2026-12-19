import { beforeEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/i18n'
import { maskEmail, maskPhone, passwordRuleError, passwordStrength } from '@/utils/account'

describe('account self-service rules', () => {
  beforeEach(() => setLocale('zh-CN'))
  it('requires a password with at least ten characters, letters and numbers', () => {
    expect(passwordRuleError('123456789')).toContain('10 位')
    expect(passwordRuleError('abcdefghij')).toContain('字母和数字')
    expect(passwordRuleError('abc1234567')).toBeNull()
  })

  it('rejects reusing the current password and reports password strength', () => {
    expect(passwordRuleError('abc1234567', 'abc1234567')).toContain('不能与当前密码相同')
    expect(passwordStrength('abc1234567')).toBe(2)
    expect(passwordStrength('SafePassword#2026')).toBe(3)
  })

  it('masks phone numbers and email addresses', () => {
    expect(maskPhone('13800138000')).toBe('138****8000')
    expect(maskEmail('admin@example.com')).toBe('ad***@example.com')
  })
})
