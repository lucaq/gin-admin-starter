/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_APP_NAME?: string
  readonly VITE_APP_SHORT_NAME?: string
  readonly VITE_APP_MARK?: string
  readonly VITE_APP_DESCRIPTION?: string
  readonly VITE_APP_LOGO?: string
  readonly VITE_APP_FAVICON?: string
  readonly VITE_APP_SERVICE_NAME?: string
  readonly VITE_APP_STORAGE_PREFIX?: string
  readonly VITE_APP_COPYRIGHT?: string
  readonly VITE_API_BASE_URL?: string
  readonly VITE_DEV_API_TARGET?: string
  readonly VITE_AUTH_PASSWORD_MIN_LENGTH?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

declare module 'nprogress' {
  interface NProgressOptions {
    minimum: number
    showSpinner: boolean
    trickleSpeed: number
  }

  const NProgress: {
    configure(options: Partial<NProgressOptions>): typeof NProgress
    start(): typeof NProgress
    done(force?: boolean): typeof NProgress
  }

  export default NProgress
}

declare module 'vue-router' {
  interface RouteMeta {
    title?: string
    icon?: string
    hidden?: boolean
    affix?: boolean
    permissions?: string[]
    breadcrumb?: boolean
    noCache?: boolean
  }
}

export {}
