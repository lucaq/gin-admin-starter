import { ref, watch } from 'vue'
import en from 'element-plus/es/locale/lang/en'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import dayjs from 'dayjs'
import 'dayjs/locale/zh-cn'
import messages from './messages'
import seeds from './seeds.json'

export type Locale = 'en' | 'zh-CN'
export type MessageKey = keyof typeof messages
type Pair = { zh: string; en: string }
type CatalogGroup = Record<string, Pair>
const key = `${import.meta.env.VITE_APP_STORAGE_PREFIX?.trim() || 'gin-admin-vue'}:locale:v1`
function initialLocale(): Locale {
  try {
    return globalThis.localStorage?.getItem(key) === 'zh-CN' ? 'zh-CN' : 'en'
  } catch {
    return 'en'
  }
}
export const locale = ref<Locale>(initialLocale())
export function setLocale(value: unknown) {
  if (value === 'en' || value === 'zh-CN') locale.value = value
}
watch(
  locale,
  (value) => {
    try {
      globalThis.localStorage?.setItem(key, value)
    } catch {
      /* optional persistence */
    }
    if (typeof document !== 'undefined') document.documentElement.lang = value
    dayjs.locale(value === 'zh-CN' ? 'zh-cn' : 'en')
  },
  { immediate: true, flush: 'sync' },
)

export const elementLocale = () => (locale.value === 'zh-CN' ? zhCn : en)
export function t(key: MessageKey, ...args: unknown[]) {
  const raw =
    key === 'ADMIN SYSTEM READY' && locale.value === 'zh-CN'
      ? '管理系统已就绪'
      : locale.value === 'en' && Object.hasOwn(messages, key)
        ? messages[key]
        : key
  return raw.replace(/\{(\d+)\}/g, (_, index: string) => String(args[Number(index)] ?? ''))
}
export function uiText(raw: string) {
  return Object.hasOwn(messages, raw) ? t(raw as MessageKey) : raw
}
function knownSeed(group: CatalogGroup, code: string | undefined, raw: string | undefined): string {
  const pair = code && Object.hasOwn(group, code) ? group[code] : undefined
  return pair && raw === pair.zh && locale.value === 'en' ? pair.en : (raw ?? '')
}
export const menuTitle = (code: string | undefined, raw: string | undefined) =>
  knownSeed(seeds.routeTitles, code, raw)
export const permissionTitle = (code: string | undefined, raw: string | undefined) =>
  knownSeed(seeds.permissionTitles, code, raw)
export const departmentName = (code: string | undefined, raw: string | undefined) =>
  knownSeed(seeds.departments, code, raw)
export const roleName = (code: string | undefined, raw: string | undefined) =>
  knownSeed(seeds.roles, code, raw)
export const jobName = (code: string | undefined, raw: string | undefined) =>
  knownSeed(seeds.jobs, code, raw)
export const dictionaryName = (code: string | undefined, raw: string | undefined) =>
  knownSeed(seeds.dictionaryTypes, code, raw)
export function dictionaryLabel(code: string | undefined, value: string, raw: string) {
  const group =
    code && Object.hasOwn(seeds.dictionaryItems, code)
      ? (seeds.dictionaryItems as Record<string, CatalogGroup>)[code]
      : undefined
  return group ? knownSeed(group, value, raw) : raw
}
export function seedDescription(kind: keyof typeof seeds.descriptions, code: string, raw: string) {
  return knownSeed(seeds.descriptions[kind], code, raw)
}
export function enumText(
  group:
    | 'userStatus'
    | 'commonStatus'
    | 'dataScope'
    | 'permissionType'
    | 'loginStatus'
    | 'auditResult'
    | 'loginMessages'
    | 'auditResources'
    | 'auditActions',
  code: string,
) {
  const catalog = seeds[group] as CatalogGroup
  const pair = Object.hasOwn(catalog, code) ? catalog[code] : undefined
  return pair ? pair[locale.value === 'en' ? 'en' : 'zh'] : code
}
export function errorText(code: string | undefined, raw: string) {
  const pair =
    code && Object.hasOwn(seeds.errors, code) ? (seeds.errors as CatalogGroup)[code] : undefined
  if (
    pair &&
    code &&
    [
      'USER_REVISION_CONFLICT',
      'AUTHORIZATION_CHANGED',
      'COMMIT_UNKNOWN',
      'PASSWORD_REUSED',
      'PASSWORD_CHANGE_FAILED',
      'PAYLOAD_TOO_LARGE',
    ].includes(code)
  )
    return pair[locale.value === 'zh-CN' ? 'zh' : 'en']
  if (locale.value !== 'zh-CN' || !pair) return raw
  const generic = /VALIDATION|INVALID_ARGUMENT|PASSWORD_INVALID|CONFLICT/.test(code ?? '')
  return generic && raw && raw.toLowerCase() !== pair.en.toLowerCase()
    ? pair.zh + '：' + raw
    : pair.zh
}
export function brandDescription(raw: string) {
  return ['开箱即用的现代后台管理基础模板', 'Ready-to-use modern admin starter'].includes(raw)
    ? t('开箱即用的现代后台管理基础模板')
    : raw
}
export function formatDate(raw: string | undefined) {
  if (!raw) return '—'
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return raw
  return new Intl.DateTimeFormat(locale.value, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(d)
}

const staticRouteLabels: Record<string, MessageKey> = {
  Login: '登录',
  AccountProfile: '个人中心',
  AccountPassword: '修改密码',
  AccountSecurity: '账户安全',
  AccountLoginLogs: '登录日志',
  Forbidden: '无权访问',
  NotFound: '页面不存在',
}
export function routeTitle(code: unknown, raw: string | undefined) {
  const name = typeof code === 'string' ? code : ''
  const key = Object.hasOwn(staticRouteLabels, name) ? staticRouteLabels[name] : undefined
  if (key && raw === key) return t(key)
  if (raw === '未命名页面' && !name) return t('未命名页面')
  return menuTitle(name, raw)
}
export function nodeTitle(node: {
  type?: string
  permission?: string
  name?: string
  title: string
}) {
  return node.type === 'action'
    ? permissionTitle(node.permission, node.title)
    : menuTitle(node.name, node.title)
}
export function roleList(names: { code?: string; name: string }[]) {
  return names
    .map((item) => roleName(item.code, item.name))
    .join(locale.value === 'en' ? ', ' : '、')
}
export function jobList(names: { code?: string; name: string }[]) {
  return names
    .map((item) => jobName(item.code, item.name))
    .join(locale.value === 'en' ? ', ' : '、')
}
