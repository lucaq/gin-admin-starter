import { t } from "@/i18n";

function envValue(value: string | undefined, fallback: string) {
  return value?.trim() || fallback;
}

export const appConfig = Object.freeze({
  name: envValue(import.meta.env.VITE_APP_NAME, "Gin Admin Starter"),
  shortName: envValue(import.meta.env.VITE_APP_SHORT_NAME, "GIN ADMIN"),
  mark: envValue(import.meta.env.VITE_APP_MARK, "GA"),
  description: envValue(
    import.meta.env.VITE_APP_DESCRIPTION,
    "开箱即用的 React 后台管理基础模板",
  ),
  logo: envValue(import.meta.env.VITE_APP_LOGO, "/brand/logo.svg"),
  favicon: envValue(import.meta.env.VITE_APP_FAVICON, "/brand/favicon.svg"),
  serviceName: envValue(
    import.meta.env.VITE_APP_SERVICE_NAME,
    "react-admin-web",
  ),
  storagePrefix: envValue(
    import.meta.env.VITE_APP_STORAGE_PREFIX,
    "gin-admin-react",
  ),
  copyright: envValue(
    import.meta.env.VITE_APP_COPYRIGHT,
    "Gin Admin Starter · React 19",
  ),
  apiBaseUrl: import.meta.env.VITE_API_BASE_URL || "/api/admin/v1",
  requestTimeout: Number(import.meta.env.VITE_REQUEST_TIMEOUT || 10000),
});

export function buildPageTitle(pageTitle?: string) {
  return pageTitle ? `${pageTitle} - ${appConfig.name}` : appConfig.name;
}

export function storageKey(name: string, version = 1) {
  return `${appConfig.storagePrefix}:${name}:v${version}`;
}

export function localizedAppDescription() {
  const original = "开箱即用的 React 后台管理基础模板";
  const english = "A ready-to-use React admin starter";
  return appConfig.description === original || appConfig.description === english
    ? t(original)
    : appConfig.description;
}
