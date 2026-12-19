import { storageKey } from '@/config/app'

export type ThemeMode = 'light' | 'dark'

export const THEME_STORAGE_KEY = storageKey('theme', 1)

export function normalizeTheme(value: string | null | undefined): ThemeMode {
  return value === 'dark' ? 'dark' : 'light'
}

export function readTheme(storage: Pick<Storage, 'getItem'> = window.localStorage): ThemeMode {
  try {
    return normalizeTheme(storage.getItem(THEME_STORAGE_KEY))
  } catch {
    return 'light'
  }
}

export function applyTheme(
  theme: ThemeMode,
  root: Pick<HTMLElement, 'classList' | 'dataset' | 'style'> = document.documentElement,
) {
  root.classList.toggle('dark', theme === 'dark')
  root.dataset.theme = theme
  root.style.colorScheme = theme
}

export function saveTheme(
  theme: ThemeMode,
  storage: Pick<Storage, 'setItem'> = window.localStorage,
) {
  try {
    storage.setItem(THEME_STORAGE_KEY, theme)
  } catch {
    // 存储不可用时仍保留当前页面主题。
  }
}
