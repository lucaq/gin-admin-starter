import { ref } from 'vue'
import { defineStore } from 'pinia'
import * as adminApi from '@/api/admin'
import type {
  AdminUserRecord,
  DepartmentRecord,
  JobRecord,
  PermissionNode,
  RbacState,
  RoleRecord,
  UserStatus,
} from '@/types/rbac'
import { buildPermissionTree, togglePermissionBranch } from '@/utils/rbac'
import { hasPermission } from '@/utils/permission'
import { readSession } from '@/utils/storage'

const emptyState = (): RbacState => ({
  users: [],
  roles: [],
  departments: [],
  jobs: [],
  permissionNodes: [],
})

function upsert<T extends { id: number }>(rows: T[], record: T) {
  const index = rows.findIndex((item) => item.id === record.id)
  if (index >= 0) rows[index] = record
  else rows.push(record)
}

export const useRbacStore = defineStore('rbac', () => {
  const state = ref<RbacState>(emptyState())
  const loading = ref(false)
  const loaded = new Set<string>()

  function can(permission: string) {
    return hasPermission(permission, readSession()?.permissions ?? [])
  }

  async function loadCoreData(force = false) {
    if (loading.value) return
    loading.value = true
    const tasks: Promise<void>[] = []
    const schedule = <T>(
      key: string,
      allowed: boolean,
      request: () => Promise<T>,
      apply: (data: T) => void,
    ) => {
      if (!allowed || (!force && loaded.has(key))) return
      tasks.push(
        request().then((data) => {
          apply(data)
          loaded.add(key)
        }),
      )
    }

    schedule(
      'users',
      ['user:list', 'user:add', 'user:edit', 'user:del', 'user:reset'].some(can),
      adminApi.listUsers,
      (items) => (state.value.users = items),
    )
    schedule(
      'roles',
      ['roles:list', 'roles:add', 'roles:edit', 'roles:del', 'user:add', 'user:edit'].some(can),
      adminApi.listRoles,
      (items) => (state.value.roles = items),
    )
    schedule(
      'departments',
      [
        'dept:list',
        'dept:add',
        'dept:edit',
        'dept:del',
        'user:add',
        'user:edit',
        'roles:add',
        'roles:edit',
      ].some(can),
      adminApi.listDepartments,
      (items) => (state.value.departments = items),
    )
    schedule(
      'jobs',
      ['job:list', 'job:add', 'job:edit', 'job:del', 'user:add', 'user:edit'].some(can),
      adminApi.listJobs,
      (items) => (state.value.jobs = items),
    )
    schedule(
      'permissions',
      ['menu:list', 'menu:add', 'menu:edit', 'menu:del', 'roles:list', 'roles:edit'].some(can),
      adminApi.listPermissionNodes,
      (items) => (state.value.permissionNodes = items),
    )

    try {
      await Promise.all(tasks)
    } finally {
      loading.value = false
    }
  }

  function clear() {
    state.value = emptyState()
    loaded.clear()
  }

  async function saveUser(record: AdminUserRecord, initialPassword = '') {
    const current = state.value.users.find((item) => item.id === record.id)
    const saved = record.id
      ? await adminApi.updateUser(record)
      : await adminApi.createUser(record, initialPassword)
    if (record.id && current && current.status !== record.status) {
      await adminApi.setUserStatus(record.id, record.status)
      saved.status = record.status
      saved.enabled = record.status === 'ACTIVE'
    }
    upsert(state.value.users, saved)
    return saved
  }

  async function setUserStatus(id: number, status: UserStatus) {
    await adminApi.setUserStatus(id, status)
    const user = state.value.users.find((item) => item.id === id)
    if (user) {
      user.status = status
      user.enabled = status === 'ACTIVE'
    }
  }

  async function deleteUser(id: number) {
    await adminApi.deleteUser(id)
    state.value.users = state.value.users.filter((item) => item.id !== id)
  }

  function resetUserPassword(id: number, newPassword: string) {
    return adminApi.resetUserPassword(id, newPassword)
  }

  async function saveRole(record: RoleRecord) {
    const saved = record.id ? await adminApi.updateRole(record) : await adminApi.createRole(record)
    upsert(state.value.roles, saved)
    return saved
  }

  async function deleteRole(id: number) {
    await adminApi.deleteRole(id)
    state.value.roles = state.value.roles.filter((item) => item.id !== id)
  }

  async function updateRolePermissions(roleId: number, permissionIds: number[]) {
    const saved = await adminApi.replaceRolePermissions(roleId, permissionIds)
    upsert(state.value.roles, saved)
    return saved
  }

  function toggleRolePermission(selectedIds: number[], nodeId: number, checked: boolean) {
    return togglePermissionBranch(selectedIds, state.value.permissionNodes, nodeId, checked)
  }

  async function savePermissionNode(record: PermissionNode) {
    const saved = record.id
      ? await adminApi.updatePermissionNode(record)
      : await adminApi.createPermissionNode(record)
    upsert(state.value.permissionNodes, saved)
    return saved
  }

  async function deletePermissionNode(id: number) {
    await adminApi.deletePermissionNode(id)
    state.value.permissionNodes = await adminApi.listPermissionNodes()
  }

  async function saveDepartment(record: DepartmentRecord) {
    const saved = record.id
      ? await adminApi.updateDepartment(record)
      : await adminApi.createDepartment(record)
    upsert(state.value.departments, saved)
    return saved
  }

  async function deleteDepartment(id: number) {
    await adminApi.deleteDepartment(id)
    state.value.departments = state.value.departments.filter((item) => item.id !== id)
  }

  async function saveJob(record: JobRecord) {
    const saved = record.id ? await adminApi.updateJob(record) : await adminApi.createJob(record)
    upsert(state.value.jobs, saved)
    return saved
  }

  async function setJobStatus(id: number, enabled: boolean) {
    await adminApi.setJobStatus(id, enabled)
    const job = state.value.jobs.find((item) => item.id === id)
    if (job) job.enabled = enabled
  }

  async function deleteJob(id: number) {
    await adminApi.deleteJob(id)
    state.value.jobs = state.value.jobs.filter((item) => item.id !== id)
  }

  function permissionTree(includeDisabled = false) {
    return buildPermissionTree(state.value.permissionNodes, includeDisabled)
  }

  return {
    state,
    loading,
    loadCoreData,
    clear,
    saveUser,
    setUserStatus,
    deleteUser,
    resetUserPassword,
    saveRole,
    deleteRole,
    updateRolePermissions,
    toggleRolePermission,
    savePermissionNode,
    deletePermissionNode,
    saveDepartment,
    deleteDepartment,
    saveJob,
    setJobStatus,
    deleteJob,
    permissionTree,
  }
})
