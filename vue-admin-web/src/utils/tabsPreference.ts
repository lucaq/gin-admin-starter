import { storageKey } from '@/config/app'

export const TABS_STORAGE_KEY = storageKey('tabs', 1)

export function readTabsPreference(storage?: Pick<Storage, 'getItem'>) {
  try {
    return (storage ?? window.localStorage).getItem(TABS_STORAGE_KEY) === 'true'
  } catch {
    return false
  }
}

export function saveTabsPreference(visible: boolean, storage?: Pick<Storage, 'setItem'>) {
  try {
    ;(storage ?? window.localStorage).setItem(TABS_STORAGE_KEY, String(visible))
  } catch {
    // Keep the active preference when storage is unavailable.
  }
}
