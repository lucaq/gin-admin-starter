<script setup lang="ts">
import { ApiError } from '@/utils/request'
import { t, formatDate, departmentName, roleName, jobName, roleList, uiText } from '@/i18n'
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Key, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/modules/auth'
import { useRbacStore } from '@/stores/modules/rbac'
import type { AdminUserRecord, DepartmentRecord, UserStatus } from '@/types/rbac'
import { getDescendantIds } from '@/utils/rbac'
import { passwordRuleError } from '@/utils/account'
import { useDictionary } from '@/composables/useDictionary'

type DepartmentTreeNode = DepartmentRecord & { children?: DepartmentTreeNode[] }

const authStore = useAuthStore()
const passwordMinimum = Number(import.meta.env.VITE_AUTH_PASSWORD_MIN_LENGTH ?? 10)
const rbacStore = useRbacStore()
const keyword = ref('')
const status = ref<UserStatus | ''>('')
const selectedDeptId = ref(0)
const dialogVisible = ref(false)
const formRef = ref<FormInstance>()
const editing = ref(false)
const initialPassword = ref('')
const genderDictionary = useDictionary('sys_user_gender')
const form = reactive<AdminUserRecord>(emptyUser())

const rules = computed<FormRules<AdminUserRecord>>(() => ({
  username: [
    { required: true, message: t('请输入用户名'), trigger: 'blur' },
    { min: 2, max: 20, message: t('长度为 2 至 20 个字符'), trigger: 'blur' },
  ],
  nickname: [{ required: true, message: t('请输入用户昵称'), trigger: 'blur' }],
  phone: [{ pattern: /^1\d{10}$/, message: t('请输入正确的 11 位手机号'), trigger: 'blur' }],
  email: [{ type: 'email', message: t('请输入正确的邮箱地址'), trigger: 'blur' }],
  deptId: [{ required: true, message: t('请选择部门'), trigger: 'change' }],
  roleIds: [
    { type: 'array', min: 1, required: true, message: t('请至少选择一个角色'), trigger: 'change' },
  ],
  jobIds: [
    { type: 'array', min: 1, required: true, message: t('请至少选择一个岗位'), trigger: 'change' },
  ],
}))

function emptyUser(): AdminUserRecord {
  return {
    id: 0,
    username: '',
    nickname: '',
    gender: '未设置',
    phone: '',
    email: '',
    deptId: 0,
    jobIds: [],
    roleIds: [],
    status: 'ACTIVE',
    enabled: true,
    avatar: '',
    isSuperAdmin: false,
    mustChangePassword: true,
    manageable: true,
    departmentName: '',
    roleNames: [],
    jobNames: [],
    createdAt: new Date().toISOString(),
  }
}

function buildDepartmentTree(parentId = 0): DepartmentTreeNode[] {
  return rbacStore.state.departments
    .filter((item) => item.parentId === parentId)
    .sort((a, b) => a.sort - b.sort)
    .map((item) => {
      const children = buildDepartmentTree(item.id)
      return children.length ? { ...item, children } : { ...item }
    })
}

const departmentTree = computed(() => buildDepartmentTree())
const departmentOptions = computed(() =>
  rbacStore.state.departments.filter((item) => item.enabled && item.manageable),
)
const currentUserLevel = computed(() => {
  const levels = authStore.user?.roles.map((role) => role.level) ?? []
  return levels.length ? Math.min(...levels) : 99
})
const roleOptions = computed(() =>
  rbacStore.state.roles.filter(
    (item) => item.enabled && item.assignable && item.level >= currentUserLevel.value,
  ),
)
const jobOptions = computed(() => rbacStore.state.jobs.filter((item) => item.enabled))

const filteredUsers = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  const allowedDeptIds = selectedDeptId.value
    ? new Set([
        selectedDeptId.value,
        ...getDescendantIds(rbacStore.state.departments, selectedDeptId.value),
      ])
    : null

  return rbacStore.state.users.filter((user) => {
    const matchesQuery =
      !query ||
      [user.username, user.nickname, user.email, user.phone].some((value) =>
        value.toLowerCase().includes(query),
      )
    return (
      matchesQuery &&
      (status.value === '' || user.status === status.value) &&
      (!allowedDeptIds || allowedDeptIds.has(user.deptId))
    )
  })
})

async function openDialog(row?: unknown) {
  if (row && !(row as AdminUserRecord).manageable) {
    ElMessage.warning(t('该用户超出当前账号可管理范围'))
    return
  }
  editing.value = Boolean(row)
  Object.assign(form, row ? { ...(row as AdminUserRecord) } : emptyUser())
  form.jobIds = [...form.jobIds]
  form.roleIds = [...form.roleIds]
  initialPassword.value = ''
  dialogVisible.value = true
  await nextTick()
  formRef.value?.clearValidate()
}

async function save() {
  if (!(await formRef.value?.validate().catch(() => false))) return
  if (!editing.value) {
    const passwordError = passwordRuleError(initialPassword.value)
    if (passwordError) return ElMessage.warning(passwordError)
  }
  if (!editing.value && rbacStore.state.users.some((item) => item.username === form.username)) {
    ElMessage.warning(t('用户名已经存在'))
    return
  }
  const assignsHigherRole = rbacStore.state.roles.some(
    (role) => form.roleIds.includes(role.id) && role.level < currentUserLevel.value,
  )
  if (assignsHigherRole) {
    ElMessage.warning(t('不能分配权限级别高于当前账号的角色'))
    return
  }
  form.avatar = form.nickname.slice(0, 1)
  form.enabled = form.status === 'ACTIVE'
  try {
    await rbacStore.saveUser(
      { ...form, roleIds: [...form.roleIds], jobIds: [...form.jobIds] },
      initialPassword.value,
    )
    dialogVisible.value = false
    ElMessage.success(editing.value ? t('用户信息保存成功') : t('用户创建成功，首次登录需修改密码'))
  } catch (error) {
    initialPassword.value = ''
    if (error instanceof ApiError) {
      if ([401, 403, 404].includes(error.status)) {
        dialogVisible.value = false
        Object.assign(form, emptyUser())
        rbacStore.clear()
      }
      if (error.status === 409) void rbacStore.loadCoreData(true).catch(() => {})
    }
    ElMessage.error(error instanceof Error ? error.message : t('用户保存失败'))
  }
}

async function changeStatus(row: unknown) {
  const target = row as AdminUserRecord
  if (target.id === authStore.user?.id) {
    await rbacStore.loadCoreData(true)
    ElMessage.warning(t('不能修改当前登录账号的状态'))
    return
  }
  try {
    await ElMessageBox.confirm(
      t('确认将用户“{0}”设为“{1}”吗？', target.username, uiText(statusText[target.status])),
      t('状态确认'),
      { confirmButtonText: t('确认'), cancelButtonText: t('取消'), type: 'warning' },
    )
    const refreshed = await rbacStore.setUserStatus(target.id, target.status, target.editRevision)
    if (refreshed) ElMessage.success(t('状态更新成功'))
    else ElMessage.warning(t('已提交，列表刷新失败，请重新核对'))
  } catch (error) {
    await rbacStore.loadCoreData(true)
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

async function remove(row: unknown) {
  const target = row as AdminUserRecord
  if (target.id === authStore.user?.id) return ElMessage.warning(t('不能删除当前登录账号'))
  try {
    await ElMessageBox.confirm(t('确定删除用户“{0}”吗？', target.username), t('删除确认'), {
      confirmButtonText: t('确认'),
      cancelButtonText: t('取消'),
      type: 'warning',
    })
    await rbacStore.deleteUser(target.id, target.editRevision)
    ElMessage.success(t('删除成功'))
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

async function resetPassword(row: unknown) {
  const target = row as AdminUserRecord
  if (target.id === authStore.user?.id) {
    ElMessage.warning(t('请从个人中心修改当前账号密码'))
    return
  }
  try {
    const { value } = await ElMessageBox.prompt(
      t('请为“{0}”设置新密码', target.username),
      t('重置密码'),
      {
        confirmButtonText: t('确认'),
        cancelButtonText: t('取消'),
        inputType: 'password',
        inputPlaceholder: t('新密码至少需要 {0} 位', passwordMinimum),
        inputValidator: (value) => passwordRuleError(value) ?? true,
        type: 'warning',
      },
    )
    const refreshed = await rbacStore.resetUserPassword(target.id, value, target.editRevision)
    if (refreshed) ElMessage.success(t('密码已重置，该用户的旧会话已失效'))
    else ElMessage.warning(t('已提交，列表刷新失败，请重新核对'))
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

function resetFilters() {
  keyword.value = ''
  status.value = ''
  selectedDeptId.value = 0
}

const statusText: Record<UserStatus, string> = {
  ACTIVE: '正常',
  DISABLED: '停用',
  LOCKED: '锁定',
  LEFT: '离职',
}

onMounted(() => {
  void rbacStore.loadCoreData()
  void genderDictionary.load()
})
</script>

<template>
  <div class="app-container user-page">
    <div class="page-heading">
      <div>
        <h1 class="page-title">{{ t('用户管理') }}</h1>
        <p class="page-description">
          {{ t('员工绑定一个部门、多个岗位和多个角色，权限取启用角色的并集。') }}
        </p>
      </div>
    </div>

    <div class="user-layout">
      <aside
        class="panel-card department-panel"
        data-testid="department-filter"
        :aria-label="t('组织机构')"
      >
        <header>
          <strong>{{ t('组织机构') }}</strong
          ><span>{{ t('{0} 个部门', rbacStore.state.departments.length) }}</span>
        </header>
        <button
          class="all-departments"
          :class="{ active: selectedDeptId === 0 }"
          type="button"
          @click="selectedDeptId = 0"
        >
          {{ t('全部部门') }}
        </button>
        <el-tree
          :data="departmentTree"
          node-key="id"
          default-expand-all
          highlight-current
          :expand-on-click-node="false"
          :props="{
            label: (node: Record<string, unknown>) =>
              departmentName(String(node.code ?? ''), String(node.name ?? '')),
            children: 'children',
          }"
          @node-click="(node: DepartmentTreeNode) => (selectedDeptId = node.id)"
        />
      </aside>

      <section class="panel-card user-list-panel">
        <div class="head-container">
          <el-form inline>
            <el-form-item>
              <el-input
                v-model="keyword"
                :prefix-icon="Search"
                :placeholder="t('名称 / 邮箱 / 手机号')"
                clearable
                style="width: 220px"
              />
            </el-form-item>
            <el-form-item>
              <el-select
                v-model="status"
                :placeholder="t('全部状态')"
                clearable
                style="width: 120px"
              >
                <el-option
                  v-for="(label, value) in statusText"
                  :key="value"
                  :label="uiText(label)"
                  :value="value"
                />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" :icon="Search">{{ t('查询') }}</el-button>
              <el-button :icon="Refresh" @click="resetFilters">{{ t('重置') }}</el-button>
            </el-form-item>
          </el-form>
        </div>
        <div class="crud-toolbar">
          <el-button v-permission="'user:add'" type="primary" :icon="Plus" @click="openDialog()">{{
            t('新增')
          }}</el-button>
          <span class="muted">{{ t('当前结果 {0} 条', filteredUsers.length) }}</span>
        </div>
        <el-table :data="filteredUsers" stripe border>
          <el-table-column :label="t('用户')" min-width="150">
            <template #default="{ row }">
              <div class="user-cell">
                <span>{{ row.avatar }}</span>
                <div>
                  <strong>{{ row.nickname }}</strong
                  ><small>{{ row.username }}</small>
                </div>
              </div>
            </template>
          </el-table-column>
          <el-table-column :label="t('部门')" min-width="120"
            ><template #default="{ row }">{{
              departmentName(row.departmentCode, row.departmentName)
            }}</template></el-table-column
          >
          <el-table-column :label="t('角色')" min-width="170"
            ><template #default="{ row }">{{
              row.roleSummaries ? roleList(row.roleSummaries) : row.roleNames.join('、')
            }}</template></el-table-column
          >
          <el-table-column prop="phone" :label="t('电话')" min-width="120" />
          <el-table-column prop="email" :label="t('邮箱')" min-width="180" />
          <el-table-column :label="t('状态')" width="125" align="center">
            <template #default="{ row }"
              ><el-select
                v-model="row.status"
                size="small"
                :disabled="
                  row.id === authStore.user?.id || !row.manageable || !authStore.can('user:edit')
                "
                style="width: 105px"
                @change="changeStatus(row)"
                ><el-option
                  v-for="(label, value) in statusText"
                  :key="value"
                  :label="uiText(label)"
                  :value="value" /></el-select
            ></template>
          </el-table-column>
          <el-table-column prop="createdAt" :label="t('创建日期')" min-width="150"
            ><template #default="{ row }">{{
              formatDate(row.createdAt)
            }}</template></el-table-column
          >
          <el-table-column :label="t('操作')" width="210" fixed="right" align="center">
            <template #default="{ row }">
              <el-button
                v-permission="'user:edit'"
                link
                type="primary"
                :icon="Edit"
                :disabled="!row.manageable"
                @click="openDialog(row)"
                >{{ t('编辑') }}</el-button
              >
              <el-button
                v-permission="'user:reset'"
                link
                type="warning"
                :icon="Key"
                :disabled="row.id === authStore.user?.id || !row.manageable"
                @click="resetPassword(row)"
                >{{ t('重置') }}</el-button
              >
              <el-button
                v-permission="'user:del'"
                link
                type="danger"
                :icon="Delete"
                :disabled="row.id === authStore.user?.id || !row.manageable"
                @click="remove(row)"
                >{{ t('删除') }}</el-button
              >
            </template>
          </el-table-column>
        </el-table>
      </section>
    </div>

    <el-dialog
      v-model="dialogVisible"
      :title="editing ? t('编辑用户') : t('新增用户')"
      width="650px"
      destroy-on-close
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-width="80px">
        <el-row :gutter="18">
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('用户名')" prop="username"
              ><el-input v-model="form.username" :disabled="editing" /></el-form-item
          ></el-col>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('昵称')" prop="nickname"
              ><el-input v-model="form.nickname" /></el-form-item
          ></el-col>
          <el-col v-if="!editing" :span="24"
            ><el-form-item :label="t('初始密码')" required
              ><el-input
                v-model="initialPassword"
                type="password"
                show-password
                autocomplete="new-password"
                :placeholder="t('新密码至少需要 {0} 位', passwordMinimum)" /></el-form-item
          ></el-col>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('电话')" prop="phone"
              ><el-input v-model="form.phone" /></el-form-item
          ></el-col>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('邮箱')" prop="email"
              ><el-input v-model="form.email" /></el-form-item
          ></el-col>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('部门')" prop="deptId"
              ><el-select v-model="form.deptId" style="width: 100%"
                ><el-option
                  v-for="item in departmentOptions"
                  :key="item.id"
                  :label="departmentName(item.code, item.name)"
                  :value="item.id" /></el-select></el-form-item
          ></el-col>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('性别')"
              ><el-select
                v-model="form.gender"
                :loading="genderDictionary.loading.value"
                style="width: 100%"
                ><el-option
                  v-for="item in genderDictionary.options.value"
                  :key="item.value"
                  :label="item.label"
                  :value="item.value" /></el-select></el-form-item
          ></el-col>
          <el-col :span="24"
            ><el-form-item :label="t('岗位')" prop="jobIds"
              ><el-select v-model="form.jobIds" multiple style="width: 100%"
                ><el-option
                  v-for="item in jobOptions"
                  :key="item.id"
                  :label="jobName(item.code, item.name)"
                  :value="item.id" /></el-select></el-form-item
          ></el-col>
          <el-col :span="24"
            ><el-form-item :label="t('角色')" prop="roleIds"
              ><el-select
                v-model="form.roleIds"
                multiple
                style="width: 100%"
                :disabled="form.id === authStore.user?.id"
                ><el-option
                  v-for="item in roleOptions"
                  :key="item.id"
                  :label="t('{0}（级别 {1}）', roleName(item.code, item.name), item.level)"
                  :value="item.id" /></el-select></el-form-item
          ></el-col>
          <el-col v-if="!editing" :span="24"
            ><el-form-item :label="t('状态')"
              ><el-select
                v-model="form.status"
                :disabled="form.id === authStore.user?.id"
                style="width: 100%"
                ><el-option
                  v-for="(label, value) in statusText"
                  :key="value"
                  :label="uiText(label)"
                  :value="value" /></el-select></el-form-item
          ></el-col>
        </el-row>
      </el-form>
      <template #footer
        ><el-button @click="dialogVisible = false">{{ t('取消') }}</el-button
        ><el-button type="primary" @click="save">{{ t('确认') }}</el-button></template
      >
    </el-dialog>
  </div>
</template>

<style scoped lang="scss">
.user-layout {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: 15px;
}
.department-panel {
  overflow: hidden;
}
.department-panel header {
  display: flex;
  justify-content: space-between;
  padding: 17px 16px;
  border-bottom: 1px solid var(--border-light);
}
.department-panel header strong {
  color: var(--text-primary);
  font-size: 14px;
}
.department-panel header span {
  color: var(--text-secondary);
  font-size: 11px;
}
.all-departments {
  width: calc(100% - 20px);
  height: 34px;
  margin: 10px;
  padding: 0 10px;
  color: var(--text-regular);
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 4px;
}
.all-departments.active,
.all-departments:hover {
  color: var(--accent-text);
  background: var(--accent-soft);
}
.department-panel :deep(.el-tree) {
  padding: 0 10px 14px;
  background: transparent;
}
.user-cell {
  display: flex;
  align-items: center;
  gap: 9px;
}
.user-cell > span {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  color: var(--accent-text);
  background: var(--accent-soft);
  border-radius: 5px;
}
.user-cell > div {
  display: flex;
  flex-direction: column;
}
.user-cell strong {
  color: var(--text-primary);
  font-size: 13px;
  font-weight: 500;
}
.user-cell small {
  color: var(--text-secondary);
  font-size: 11px;
}
@media (max-width: 900px) {
  .user-layout {
    grid-template-columns: 1fr;
  }
}
</style>
