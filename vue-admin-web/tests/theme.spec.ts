import { describe, expect, it, vi } from 'vitest'
import { applyTheme, normalizeTheme, readTheme, saveTheme, THEME_STORAGE_KEY } from '@/utils/theme'

describe('theme preference', () => {
  it('accepts dark and safely falls back to light for invalid values', () => {
    expect(normalizeTheme('dark')).toBe('dark')
    expect(normalizeTheme('system')).toBe('light')
    expect(normalizeTheme(null)).toBe('light')
  })

  it('reads and saves the browser preference', () => {
    const getItem = vi.fn(() => 'dark')
    const setItem = vi.fn()

    expect(readTheme({ getItem })).toBe('dark')
    saveTheme('light', { setItem })
    expect(setItem).toHaveBeenCalledWith(THEME_STORAGE_KEY, 'light')
  })

  it('applies the dark class, data attribute and native color scheme', () => {
    applyTheme('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(document.documentElement.style.colorScheme).toBe('dark')

    applyTheme('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })
})
