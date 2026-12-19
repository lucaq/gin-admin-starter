import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequest = vi.fn()
vi.mock('@/utils/request', () => ({ apiRequest }))

describe('admin API adapter', () => {
  beforeEach(() => apiRequest.mockReset())

  it('maps backend user fields to the frontend management model', async () => {
    apiRequest.mockResolvedValue({
      items: [
        {
          id: 7,
          username: 'operator',
          nickname: '运营',
          gender: '女',
          phone: '',
          email: '',
          avatar: '',
          primary_department_id: 3,
          department: { id: 3, name: '运营部' },
          roles: [{ id: 2, code: 'operator', name: '运营', level: 10 }],
          role_ids: [2],
          jobs: [{ id: 4, code: 'ops', name: '运营岗' }],
          job_ids: [4],
          status: 'ACTIVE',
          is_super_admin: false,
          must_change_password: true,
          manageable: true,
          created_at: '2026-08-13T00:00:00Z',
          updated_at: '2026-08-13T00:00:00Z',
        },
      ],
      total: 1,
      page: 1,
      page_size: 100,
    })
    const { listUsers } = await import('@/api/admin')
    await expect(listUsers()).resolves.toEqual([
      expect.objectContaining({
        id: 7,
        deptId: 3,
        roleIds: [2],
        jobIds: [4],
        enabled: true,
        status: 'ACTIVE',
        mustChangePassword: true,
        manageable: true,
      }),
    ])
  })

  it('flattens the backend department tree for existing pages', async () => {
    apiRequest.mockResolvedValue([
      {
        id: 1,
        parentId: 0,
        code: 'root',
        name: '总部',
        sort: 0,
        enabled: true,
        createdAt: '2026-08-13T00:00:00Z',
        children: [
          {
            id: 2,
            parentId: 1,
            code: 'ops',
            name: '运营部',
            sort: 1,
            enabled: true,
            createdAt: '2026-08-13T00:00:00Z',
          },
        ],
      },
    ])
    const { listDepartments } = await import('@/api/admin')
    await expect(listDepartments()).resolves.toEqual([
      expect.objectContaining({ id: 1, parentId: 0 }),
      expect.objectContaining({ id: 2, parentId: 1 }),
    ])
  })
})
