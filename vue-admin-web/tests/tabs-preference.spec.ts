import { describe, expect, it, vi } from 'vitest'
import { readTabsPreference, saveTabsPreference, TABS_STORAGE_KEY } from '@/utils/tabsPreference'
import { PALETTE_STORAGE_KEY } from '@/utils/palette'
import { THEME_STORAGE_KEY } from '@/utils/theme'

describe('optional page tabs', () => {
  it('defaults off except for an explicit true persisted preference', () => {
    for (const value of [null, 'invalid', 'false']) {
      expect(readTabsPreference({ getItem: () => value })).toBe(false)
    }
    expect(readTabsPreference({ getItem: () => 'true' })).toBe(true)
  })
  it('saves independently and safely handles storage errors', () => {
    const storage = { setItem: vi.fn() }
    saveTabsPreference(true, storage)
    saveTabsPreference(false, storage)
    expect(storage.setItem).toHaveBeenNthCalledWith(1, TABS_STORAGE_KEY, 'true')
    expect(storage.setItem).toHaveBeenNthCalledWith(2, TABS_STORAGE_KEY, 'false')
    expect(TABS_STORAGE_KEY).not.toBe(PALETTE_STORAGE_KEY)
    expect(TABS_STORAGE_KEY).not.toBe(THEME_STORAGE_KEY)
    expect(
      readTabsPreference({
        getItem: () => {
          throw Error('blocked')
        },
      }),
    ).toBe(false)
  })
})
