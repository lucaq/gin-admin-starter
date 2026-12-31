import { ElMessageBox } from 'element-plus'
import { useTagsStore } from '@/stores/modules/tags'
import { locale, routeTitle } from '@/i18n'
import { watch } from 'vue'
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import NProgress from 'nprogress'
import { useAuthStore } from '@/stores/modules/auth'
import { store } from '@/stores'
import { buildPageTitle } from '@/config/app'
import { buildDynamicRoutes } from './dynamic'

NProgress.configure({ showSpinner: false, trickleSpeed: 180 })

const staticRoutes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/login/index.vue'),
    meta: { title: '登录', hidden: true },
  },
  {
    path: '/',
    name: 'Root',
    component: () => import('@/layout/index.vue'),
    redirect: '/dashboard',
    children: [
      {
        path: 'account/profile',
        name: 'AccountProfile',
        component: () => import('@/views/account/index.vue'),
        meta: { title: '个人中心' },
      },
      {
        path: 'account/password',
        name: 'AccountPassword',
        component: () => import('@/views/account/index.vue'),
        meta: { title: '修改密码' },
      },
      {
        path: 'account/security',
        name: 'AccountSecurity',
        component: () => import('@/views/account/index.vue'),
        meta: { title: '账户安全' },
      },
      {
        path: 'account/login-logs',
        name: 'AccountLoginLogs',
        component: () => import('@/views/account/index.vue'),
        meta: { title: '登录日志' },
      },
    ],
  },
  {
    path: '/403',
    name: 'Forbidden',
    component: () => import('@/views/errors/403.vue'),
    meta: { title: '无权访问', hidden: true },
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('@/views/errors/404.vue'),
    meta: { title: '页面不存在', hidden: true },
  },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: staticRoutes,
  scrollBehavior: () => ({ top: 0 }),
})

let routesReady = false
let removeDynamicRoutes: Array<() => void> = []

export function installDynamicRoutes() {
  const authStore = useAuthStore(store)
  if (routesReady) return

  removeDynamicRoutes = buildDynamicRoutes(authStore.menus).map((route) =>
    router.addRoute('Root', route),
  )
  routesReady = true
}

export function resetDynamicRoutes() {
  removeDynamicRoutes.forEach((removeRoute) => removeRoute())
  removeDynamicRoutes = []
  routesReady = false
}

router.beforeEach(async (to) => {
  NProgress.start()
  const authStore = useAuthStore(store)
  const restored = await authStore.restore()

  if (to.path === '/login') return restored ? '/dashboard' : true
  if (!restored) return { path: '/login', query: { redirect: to.fullPath } }

  if (authStore.user?.mustChangePassword && to.path !== '/account/password') {
    return { path: '/account/password', query: { required: '1' } }
  }

  if (!routesReady) {
    installDynamicRoutes()
    return { path: to.fullPath, replace: true }
  }

  return true
})

router.afterEach((to) => {
  document.title = buildPageTitle(routeTitle(to.name, to.meta.title))
  NProgress.done()
})
router.onError(() => NProgress.done())
watch(locale, () => {
  const route = router.currentRoute.value
  document.title = buildPageTitle(routeTitle(route.name, route.meta.title))
})

window.addEventListener('admin-session-expired', () => {
  const authStore = useAuthStore(store)
  ElMessageBox.close()
  authStore.clearLocal()
  useTagsStore(store).reset()
  resetDynamicRoutes()
  if (router.currentRoute.value.path !== '/login') {
    void router.replace({ path: '/login', query: { redirect: router.currentRoute.value.fullPath } })
  }
})

window.addEventListener('admin-password-change-required', () => {
  if (router.currentRoute.value.path !== '/account/password') {
    void router.replace({ path: '/account/password', query: { required: '1' } })
  }
})

export default router
