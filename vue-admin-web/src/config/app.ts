function envValue(value: string | undefined, fallback: string) {
  return value?.trim() || fallback
}

export const appConfig = Object.freeze({
  name: envValue(import.meta.env.VITE_APP_NAME, 'Gin Admin Starter'),
  shortName: envValue(import.meta.env.VITE_APP_SHORT_NAME, 'GIN ADMIN'),
  mark: envValue(import.meta.env.VITE_APP_MARK, 'GA'),
  description: envValue(import.meta.env.VITE_APP_DESCRIPTION, 'Ready-to-use modern admin starter'),
  logo: envValue(import.meta.env.VITE_APP_LOGO, '/brand/logo.svg'),
  favicon: envValue(import.meta.env.VITE_APP_FAVICON, '/brand/favicon.svg'),
  serviceName: envValue(import.meta.env.VITE_APP_SERVICE_NAME, 'vue-admin-web'),
  storagePrefix: envValue(import.meta.env.VITE_APP_STORAGE_PREFIX, 'gin-admin-vue'),
  copyright: envValue(import.meta.env.VITE_APP_COPYRIGHT, 'Gin Admin Starter · Vue 3'),
})

export function buildPageTitle(pageTitle?: string) {
  return pageTitle ? `${pageTitle} - ${appConfig.name}` : appConfig.name
}

export function storageKey(name: string, version: number) {
  return `${appConfig.storagePrefix}:${name}:v${version}`
}
