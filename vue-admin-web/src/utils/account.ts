import { t } from '@/i18n'
export function passwordRuleError(password: string, currentPassword = ''): string | null {
  const minimum = Number(import.meta.env.VITE_AUTH_PASSWORD_MIN_LENGTH ?? 10)
  if (new TextEncoder().encode(password).length > 72) return t('新密码不能超过 72 个 UTF-8 字节')
  if (Array.from(password).length < minimum) return t('新密码至少需要 {0} 位', minimum)
  if (!/[A-Za-z]/.test(password) || !/\d/.test(password)) return t('新密码必须同时包含字母和数字')
  if (password === currentPassword) return t('新密码不能与当前密码相同')
  return null
}

export function passwordStrength(password: string) {
  if (!password) return 0
  let score = 0
  if (Array.from(password).length >= 8) score += 1
  if (/[A-Za-z]/.test(password) && /\d/.test(password)) score += 1
  if (Array.from(password).length >= 12 || /[^A-Za-z\d]/.test(password)) score += 1
  return score
}

export function maskPhone(phone: string) {
  return phone.replace(/^(\d{3})\d{4}(\d{4})$/, '$1****$2')
}

export function maskEmail(email: string) {
  const [name, domain] = email.split('@')
  if (!name || !domain) return email
  return `${name.slice(0, 2)}***@${domain}`
}
