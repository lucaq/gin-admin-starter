import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useTagsStore } from '@/stores/modules/tags'

const empty = { template: '<div />' }
const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: '/dashboard', name: 'Dashboard', component: empty, meta: { title: '工作台' } },
    { path: '/users', name: 'Users', component: empty, meta: { title: '用户管理' } },
    { path: '/roles', name: 'Roles', component: empty, meta: { title: '角色管理' } },
    { path: '/login', name: 'Login', component: empty, meta: { hidden: true } },
  ],
})

describe('visited page tabs', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('keeps dashboard affixed when revisited without affix metadata', async () => {
    const store = useTagsStore()
    await router.push('/users')
    store.add(router.currentRoute.value)
    await router.push('/dashboard')
    store.add(router.currentRoute.value)
    expect(store.visited[0]?.affix).toBe(true)
    expect(store.closeTag('/dashboard', '/dashboard')).toBeUndefined()
    store.remove('/dashboard')
    store.closeAll()
    expect(store.visited.map((tag) => tag.path)).toEqual(['/dashboard'])
  })

  it('closing active page returns the previous tab; inactive close does not navigate', async () => {
    const store = useTagsStore()
    for (const path of ['/users?state=enabled', '/roles']) {
      await router.push(path)
      store.add(router.currentRoute.value)
    }
    expect(store.closeTag('/roles', '/roles')).toBe('/users?state=enabled')
    expect(store.closeTag('/users', '/dashboard')).toBeUndefined()
    expect(store.visited.map((tag) => tag.path)).toEqual(['/dashboard'])

    await router.push('/users')
    store.add(router.currentRoute.value)
    expect(store.closeTag('/users', '/users')).toBe('/dashboard')
  })

  it('close other pages and logout reset preserve dashboard, hidden routes not added', async () => {
    const store = useTagsStore()
    for (const path of ['/users', '/roles', '/login']) {
      await router.push(path)
      store.add(router.currentRoute.value)
    }
    expect(store.visited.map((tag) => tag.path)).toEqual(['/dashboard', '/users', '/roles'])
    store.closeOthers('/roles')
    expect(store.visited.map((tag) => tag.path)).toEqual(['/dashboard', '/roles'])
    store.reset()
    expect(store.visited).toEqual([expect.objectContaining({ path: '/dashboard', affix: true })])
  })
})
