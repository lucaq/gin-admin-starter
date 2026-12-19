import { describe, expect, it, vi } from 'vitest'
import {
  applyPalette,
  normalizePalette,
  palettes,
  PALETTE_STORAGE_KEY,
  readPalette,
  savePalette,
} from '@/utils/palette'
import { applyTheme } from '@/utils/theme'

describe('palette preference', () => {
  it('defaults to blue for absent, obsolete and invalid values', () => {
    expect(normalizePalette(null)).toBe('blue')
    expect(normalizePalette('purple')).toBe('blue')
    expect(normalizePalette('green')).toBe('green')
    expect(normalizePalette('blue')).toBe('blue')
  })

  it('reads and saves a palette independently of light/dark preference', () => {
    const getItem = vi.fn(() => 'green')
    const setItem = vi.fn()
    expect(readPalette({ getItem })).toBe('green')
    expect(getItem).toHaveBeenCalledWith(PALETTE_STORAGE_KEY)
    savePalette('blue', { setItem })
    expect(setItem).toHaveBeenCalledWith(PALETTE_STORAGE_KEY, 'blue')
    expect(
      readPalette({
        getItem: () => {
          throw new Error('blocked')
        },
      }),
    ).toBe('blue')
    expect(() =>
      savePalette('green', {
        setItem: () => {
          throw new Error('blocked')
        },
      }),
    ).not.toThrow()
  })

  it('sets catalog variables without disturbing dark mode, including after switching back', () => {
    const root = document.documentElement
    applyTheme('dark')
    applyPalette('green')
    expect(root.dataset.palette).toBe('green')
    expect(root.style.getPropertyValue('--palette-primary')).toBe(palettes.green.primary)
    expect(root.style.getPropertyValue('--palette-sidebar-hover')).toBe(palettes.green.sidebarHover)
    expect(root.classList.contains('dark')).toBe(true)
    expect(root.dataset.theme).toBe('dark')

    applyTheme('light')
    expect(root.dataset.palette).toBe('green')
    expect(root.style.getPropertyValue('--palette-primary')).toBe(palettes.green.primary)
    applyPalette('blue')
    expect(root.dataset.palette).toBe('blue')
    expect(root.style.getPropertyValue('--palette-primary')).toBe(palettes.blue.primary)
    expect(root.style.colorScheme).toBe('light')
  })
})
