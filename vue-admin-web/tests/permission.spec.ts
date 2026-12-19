import { describe, expect, it } from 'vitest'
import { hasPermission } from '@/utils/permission'

describe('hasPermission', () => {
  it('allows a super administrator to perform every operation', () => {
    expect(hasPermission('user:del', ['*:*:*'])).toBe(true)
  })

  it('supports some and every matching strategies', () => {
    const granted = ['user:list', 'user:edit']
    expect(hasPermission(['user:add', 'user:edit'], granted)).toBe(true)
    expect(hasPermission(['user:list', 'user:edit'], granted, 'every')).toBe(true)
    expect(hasPermission(['user:list', 'user:del'], granted, 'every')).toBe(false)
  })
})
