import { useSyncExternalStore } from "react";
import dayjs from "dayjs";
import "dayjs/locale/zh-cn";

import { englishMessages, type MessageKey } from "./messages";
import seedCatalog from "./seeds.json";

export type Language = "en" | "zh-CN";
export const languageStorageKey = `${import.meta.env.VITE_APP_STORAGE_PREFIX?.trim() || "gin-admin-react"}:language:v1`;

function browserStorage(): Storage | undefined {
  try {
    return typeof window === "undefined" ? undefined : window.localStorage;
  } catch {
    return undefined;
  }
}
export function readLanguage(storage?: Pick<Storage, "getItem">): Language {
  try {
    return storage?.getItem(languageStorageKey) === "zh-CN" ? "zh-CN" : "en";
  } catch {
    return "en";
  }
}
let language: Language = readLanguage(browserStorage());
const listeners = new Set<() => void>();
function syncDocument() {
  dayjs.locale(language === "zh-CN" ? "zh-cn" : "en");
  if (typeof document !== "undefined") document.documentElement.lang = language;
}
syncDocument();
export function getLanguage() {
  return language;
}
export function setLanguage(next: Language, storage = browserStorage()) {
  if (next !== "en" && next !== "zh-CN") return;
  try {
    storage?.setItem(languageStorageKey, next);
  } catch {
    /* in-memory fallback */
  }
  if (next === language) return;
  language = next;
  syncDocument();
  listeners.forEach((listener) => listener());
}
function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
export function useLanguage(): Language {
  return useSyncExternalStore(subscribe, getLanguage, () => "en");
}
export function t(key: MessageKey, ...args: unknown[]) {
  if (key === "共 {0} 条" && language === "en" && args[0] === 1)
    return "1 record";
  const text = language === "zh-CN" ? key : (englishMessages[key] ?? key);
  return text.replace(/\{(\d+)\}/g, (_, index: string) =>
    String(args[Number(index)] ?? ""),
  );
}

type Pair = { zh: string; en: string };
type Pairs = Record<string, Pair>;
function seeded(
  map: Pairs,
  key: string | undefined,
  raw: string,
  locale: Language = language,
) {
  const match = key && Object.hasOwn(map, key) ? map[key] : undefined;
  return match && raw === match.zh && locale === "en" ? match.en : raw;
}
export type SeedKind =
  | "routeTitles"
  | "permissionTitles"
  | "departments"
  | "jobs"
  | "roles"
  | "dictionaryTypes";
export function seedLabel(
  kind: SeedKind,
  key: string | undefined,
  raw: string,
  locale: Language = language,
) {
  return seeded(seedCatalog[kind] as Pairs, key, raw, locale);
}
export function seedDescription(
  kind: keyof typeof seedCatalog.descriptions,
  code: string,
  raw: string,
  locale: Language = language,
) {
  return seeded(seedCatalog.descriptions[kind] as Pairs, code, raw, locale);
}
export function dictionaryLabel(type: string, value: string, raw: string) {
  const dictionaries = seedCatalog.dictionaryItems as Record<string, Pairs>;
  return Object.hasOwn(dictionaries, type)
    ? seeded(dictionaries[type], value, raw)
    : raw;
}
export function menuTitle(item: { name: string; meta: { title: string } }) {
  return seedLabel("routeTitles", item.name, item.meta.title);
}
export function permissionTitle(
  item: { name?: string; permission?: string; title: string },
  locale: Language = language,
) {
  return item.permission
    ? seedLabel("permissionTitles", item.permission, item.title, locale)
    : seedLabel("routeTitles", item.name, item.title, locale);
}
type EnumKind =
  | "userStatus"
  | "commonStatus"
  | "dataScope"
  | "permissionType"
  | "loginStatus"
  | "auditResult"
  | "loginMessages"
  | "auditResources"
  | "auditActions";
export function enumLabel(kind: EnumKind, raw: string) {
  const map = seedCatalog[kind] as Pairs;
  return Object.hasOwn(map, raw)
    ? map[raw][language === "zh-CN" ? "zh" : "en"]
    : raw;
}
export function apiErrorLabel(code: string | undefined, raw: string) {
  const map = seedCatalog.errors as Pairs;
  if (
    code &&
    [
      "USER_REVISION_CONFLICT",
      "AUTHORIZATION_CHANGED",
      "COMMIT_UNKNOWN",
      "PASSWORD_REUSED",
      "PASSWORD_CHANGE_FAILED",
      "PAYLOAD_TOO_LARGE",
    ].includes(code)
  )
    return map[code][language === "zh-CN" ? "zh" : "en"];
  if (language !== "zh-CN" || !code || !Object.hasOwn(map, code)) return raw;
  const pair = map[code];
  return /VALIDATION|INVALID_ARGUMENT|PASSWORD_INVALID/.test(code) &&
    raw &&
    raw.toLowerCase() !== pair.en.toLowerCase()
    ? pair.zh + " (" + raw + ")"
    : pair.zh;
}
export function summaryRoleLabel(
  user?: {
    roles: Array<{ code: string; name: string }>;
    role?: string;
    roleName?: string;
  } | null,
) {
  if (!user) return "";
  if (user.roleName && user.role)
    return seedLabel("roles", user.role, user.roleName);
  if (
    user.roleName &&
    user.roleName !== user.roles.map((role) => role.name).join("、")
  )
    return user.roleName;
  return (
    user.roles
      .map((role) => seedLabel("roles", role.code, role.name))
      .join(language === "en" ? ", " : "、") ||
    user.roleName ||
    ""
  );
}
