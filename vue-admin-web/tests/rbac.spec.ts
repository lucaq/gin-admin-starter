import { describe, expect, it } from 'vitest'
import type { PermissionNode } from '@/types/rbac'
import { buildPermissionTree, togglePermissionBranch } from '@/utils/rbac'

const nodes: PermissionNode[] = [
  {
    id: 1,
    parentId: 0,
    type: 'directory',
    title: '系统',
    path: '/system',
    name: 'System',
    component: 'ParentView',
    sort: 1,
    hidden: false,
    cache: false,
    enabled: true,
  },
  {
    id: 2,
    parentId: 1,
    type: 'menu',
    title: '用户',
    path: 'users',
    name: 'Users',
    component: 'UserView',
    sort: 1,
    hidden: false,
    cache: true,
    enabled: true,
  },
  {
    id: 3,
    parentId: 2,
    type: 'action',
    title: '新增',
    permission: 'user:add',
    sort: 1,
    hidden: true,
    cache: false,
    enabled: true,
  },
  {
    id: 4,
    parentId: 1,
    type: 'menu',
    title: '角色',
    path: 'roles',
    name: 'Roles',
    component: 'RoleView',
    sort: 2,
    hidden: false,
    cache: true,
    enabled: true,
  },
]

describe('RBAC permission tree', () => {
  it('selects a full branch and its ancestors', () => {
    expect(new Set(togglePermissionBranch([], nodes, 2, true))).toEqual(new Set([1, 2, 3]))
  })

  it('removes a node and every descendant when unchecked', () => {
    expect(new Set(togglePermissionBranch([1, 2, 3, 4], nodes, 2, false))).toEqual(new Set([1, 4]))
  })

  it('builds the permission tree used by the role editor', () => {
    const tree = buildPermissionTree(nodes)
    expect(tree).toHaveLength(1)
    expect(tree[0]?.children).toHaveLength(2)
    expect(tree[0]?.children?.[0]?.children?.[0]?.permission).toBe('user:add')
  })
})
