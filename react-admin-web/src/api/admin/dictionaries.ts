import type { DictionaryItemRecord, DictionaryTypeRecord } from "@/types/rbac";
import { apiRequest } from "@/utils/request";

export function listDictionaryTypes() {
  return apiRequest<DictionaryTypeRecord[]>({
    method: "GET",
    url: "/dictionaries",
  });
}

function dictionaryTypePayload(record: DictionaryTypeRecord) {
  return {
    code: record.code,
    name: record.name,
    enabled: record.enabled,
    description: record.description,
  };
}

export function createDictionaryType(record: DictionaryTypeRecord) {
  return apiRequest<DictionaryTypeRecord>({
    method: "POST",
    url: "/dictionaries",
    data: dictionaryTypePayload(record),
  });
}

export function updateDictionaryType(record: DictionaryTypeRecord) {
  return apiRequest<DictionaryTypeRecord>({
    method: "PUT",
    url: `/dictionaries/${record.id}`,
    data: dictionaryTypePayload(record),
  });
}

export function deleteDictionaryType(id: number) {
  return apiRequest<void>({ method: "DELETE", url: `/dictionaries/${id}` });
}

export function listDictionaryItems(typeId: number) {
  return apiRequest<DictionaryItemRecord[]>({
    method: "GET",
    url: `/dictionaries/${typeId}/items`,
    params: { includeDisabled: true },
  });
}

export function dictionaryValues(code: string) {
  return apiRequest<DictionaryItemRecord[]>({
    method: "GET",
    url: `/dictionaries/values/${encodeURIComponent(code)}`,
  });
}

function dictionaryItemPayload(record: DictionaryItemRecord) {
  return {
    label: record.label,
    value: record.value,
    sort: record.sort,
    color: record.color,
    default: record.default,
    enabled: record.enabled,
    description: record.description,
  };
}

export function createDictionaryItem(record: DictionaryItemRecord) {
  return apiRequest<DictionaryItemRecord>({
    method: "POST",
    url: `/dictionaries/${record.typeId}/items`,
    data: dictionaryItemPayload(record),
  });
}

export function updateDictionaryItem(record: DictionaryItemRecord) {
  return apiRequest<DictionaryItemRecord>({
    method: "PUT",
    url: `/dictionary-items/${record.id}`,
    data: dictionaryItemPayload(record),
  });
}

export function deleteDictionaryItem(id: number) {
  return apiRequest<void>({
    method: "DELETE",
    url: `/dictionary-items/${id}`,
  });
}
