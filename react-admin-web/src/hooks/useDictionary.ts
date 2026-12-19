import { dictionaryLabel, useLanguage } from "@/i18n";
import { useCallback, useEffect, useState } from "react";

import { dictionaryValues } from "@/api/admin";
import type { DictionaryItemRecord } from "@/types/rbac";

const cache = new Map<string, DictionaryItemRecord[]>();
const pending = new Map<string, Promise<DictionaryItemRecord[]>>();

export async function loadDictionary(code: string, force = false) {
  if (!force && cache.has(code)) return cache.get(code) || [];
  if (!force && pending.has(code))
    return pending.get(code) as Promise<DictionaryItemRecord[]>;
  const request = dictionaryValues(code)
    .then((items) => {
      cache.set(code, items);
      return items;
    })
    .finally(() => pending.delete(code));
  pending.set(code, request);
  return request;
}

export function invalidateDictionary(code?: string) {
  if (code) cache.delete(code);
  else cache.clear();
}

export function useDictionary(code: string, enabled = true) {
  useLanguage();
  const [items, setItems] = useState<DictionaryItemRecord[]>(
    cache.get(code) || [],
  );
  const [loading, setLoading] = useState(!cache.has(code));
  const load = useCallback(
    async (force = false) => {
      setLoading(true);
      try {
        const result = await loadDictionary(code, force);
        setItems(result);
        return result;
      } finally {
        setLoading(false);
      }
    },
    [code],
  );

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    void loadDictionary(code)
      .then((result) => {
        if (active) setItems(result);
      })
      .catch(() => undefined)
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [code, enabled]);

  return {
    items,
    options: items.map((item) => ({
      label: dictionaryLabel(code, item.value, item.label),
      value: item.value,
      color: item.color,
      default: item.default,
    })),
    loading: enabled && loading,
    reload: () => (enabled ? load(true) : Promise.resolve([])),
  };
}
