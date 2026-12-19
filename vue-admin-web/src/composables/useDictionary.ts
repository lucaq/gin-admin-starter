import { dictionaryLabel } from '@/i18n'
import { computed, ref, type Ref } from 'vue'
import { dictionaryValues } from '@/api/admin'
import type { DictionaryItemRecord } from '@/types/rbac'

const cache = new Map<string, DictionaryItemRecord[]>()
const pending = new Map<string, Promise<DictionaryItemRecord[]>>()

export async function loadDictionary(code: string, force = false) {
  if (!force && cache.has(code)) return cache.get(code) ?? []
  if (!force && pending.has(code)) return pending.get(code) as Promise<DictionaryItemRecord[]>
  const request = dictionaryValues(code)
    .then((items) => {
      cache.set(code, items)
      return items
    })
    .finally(() => pending.delete(code))
  pending.set(code, request)
  return request
}

export function invalidateDictionary(code?: string) {
  if (code) cache.delete(code)
  else cache.clear()
}

export function useDictionary(code: string) {
  const items: Ref<DictionaryItemRecord[]> = ref(cache.get(code) ?? [])
  const loading = ref(false)
  const load = async (force = false) => {
    loading.value = true
    try {
      items.value = await loadDictionary(code, force)
    } finally {
      loading.value = false
    }
    return items.value
  }
  const options = computed(() =>
    items.value.map((item) => ({
      label: dictionaryLabel(code, item.value, item.label),
      value: item.value,
      color: item.color,
      default: item.default,
    })),
  )
  return { items, options, loading, load }
}
