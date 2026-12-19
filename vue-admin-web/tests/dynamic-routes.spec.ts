import { describe, expect, it } from 'vitest'
import { buildDynamicRoutes, menuToRoute } from '@/router/dynamic'
import type { MenuItem } from '@/types/menu'

describe('dynamic route builder', () => {
  it('builds nested routes from the backend menu contract', () => {
    const routes = buildDynamicRoutes([
      {
        path: '/system',
        name: 'System',
        component: 'ParentView',
        meta: { title: '系统管理' },
        children: [
          {
            path: 'users',
            name: 'SystemUsers',
            component: 'UserView',
            meta: { title: '用户管理' },
          },
        ],
      },
    ])

    expect(routes).toHaveLength(1)
    expect(routes[0]?.children?.[0]?.name).toBe('SystemUsers')
  })

  it('rejects component names outside the explicit registry', () => {
    const unsafeMenu: MenuItem = {
      path: '/unsafe',
      name: 'Unsafe',
      component: '../../arbitrary-file',
      meta: { title: '不安全组件' },
    }
    expect(menuToRoute(unsafeMenu)).toBeNull()
  })
})
