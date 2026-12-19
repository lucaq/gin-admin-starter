import { storageKey } from '@/config/app'
import palettes from '@/assets/styles/palettes.json'

export type Palette = keyof typeof palettes
export const PALETTE_STORAGE_KEY = storageKey('palette', 1)
export const DEFAULT_PALETTE: Palette = 'blue'

export function normalizePalette(value: unknown): Palette {
  return value === 'green' ? 'green' : DEFAULT_PALETTE
}

export function readPalette(storage?: Pick<Storage, 'getItem'>): Palette {
  try {
    return normalizePalette((storage ?? window.localStorage).getItem(PALETTE_STORAGE_KEY))
  } catch {
    return DEFAULT_PALETTE
  }
}

export function savePalette(palette: Palette, storage?: Pick<Storage, 'setItem'>) {
  try {
    ;(storage ?? window.localStorage).setItem(PALETTE_STORAGE_KEY, palette)
  } catch {
    // The current selection remains active if persistence is unavailable.
  }
}

export function applyPalette(
  palette: Palette,
  root: Pick<HTMLElement, 'dataset' | 'style'> = document.documentElement,
) {
  const selected = normalizePalette(palette)
  root.dataset.palette = selected
  for (const [name, value] of Object.entries(palettes[selected])) {
    const property = name.replace(/[A-Z]/g, (letter) => '-' + letter.toLowerCase())
    root.style.setProperty('--palette-' + property, value)
  }
}

export { palettes }
