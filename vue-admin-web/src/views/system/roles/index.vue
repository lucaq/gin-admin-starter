<script setup lang="ts">
import { t, roleName, departmentName, nodeTitle, seedDescription, enumText } from '@/i18n'
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import type { ElTree, FormInstance, FormRules } from 'element-plus'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/modules/auth'
import { useRbacStore } from '@/stores/modules/rbac'
import type { DataScope, PermissionTreeNode, RoleRecord } from '@/types/rbac'

type TreeInstance = InstanceType<typeof ElTree>

const dataScopeOptions: Array<{ label: string; value: DataScope }> = [
  { label: '全部数据', value: 'ALL' },
  { label: '本级数据', value: 'DEPT' },
  { label: '本级及子级', value: 'DEPT_AND_CHILDREN' },
  { label: '仅本人数据', value: 'SELF' },
  { label: '自定义部门', value: 'CUSTOM' },
]

const rbacStore = useRbacStore()
const authStore = useAuthStore()
const keyword = ref('')
const currentRoleId = ref<number>()
const selectedPermissionIds = ref<number[]>([])
const treeRef = ref<TreeInstance>()
const dialogVisible = ref(false)
const editing = ref(false)
const formRef = ref<FormInstance>()
const form = reactive<RoleRecord>(emptyRole())

const rules = computed<FormRules<RoleRecord>>(() => ({
  name: [{ required: true, message: t('请输入角色名称'), trigger: 'blur' }],
  code: [{ required: true, message: t('请输入角色标识'), trigger: 'blur' }],
  level: [{ required: true, message: t('请输入角色级别'), trigger: 'blur' }],
}))

const currentUserLevel = computed(() => {
  const levels = authStore.user?.roles.map((role) => role.level) ?? []
  return levels.length ? Math.min(...levels) : 99
})
const filteredRoles = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  return rbacStore.state.roles.filter(
    (role) =>
      role.level >= currentUserLevel.value &&
      (!query ||
        [
          role.name,
          roleName(role.code, role.name),
          role.code,
          role.description,
          seedDescription('roles', role.code, role.description),
        ].some((value) => value.toLowerCase().includes(query))),
  )
})
const permissionTree = computed(() => rbacStore.permissionTree(authStore.user?.superAdmin ?? false))
const availableDataScopeOptions = computed(() => {
  if (authStore.user?.superAdmin) return dataScopeOptions
  const ownRoleIds = new Set(authStore.user?.roles.map((role) => role.id) ?? [])
  const scopes = new Set(
    rbacStore.state.roles
      .filter((role) => ownRoleIds.has(role.id) && role.enabled)
      .map((role) => role.dataScope),
  )
  const allowed = new Set<DataScope>(['SELF'])
  if (scopes.has('ALL')) return dataScopeOptions
  if (scopes.has('DEPT') || scopes.has('DEPT_AND_CHILDREN')) allowed.add('DEPT')
  if (scopes.has('DEPT_AND_CHILDREN')) allowed.add('DEPT_AND_CHILDREN')
  if (scopes.has('CUSTOM') || scopes.has('DEPT') || scopes.has('DEPT_AND_CHILDREN')) {
    allowed.add('CUSTOM')
  }
  return dataScopeOptions.filter((item) => allowed.has(item.value))
})
const currentRole = computed(() =>
  rbacStore.state.roles.find((role) => role.id === currentRoleId.value),
)
const scopeLabel = (scope: DataScope) => enumText('dataScope', scope)
const permissionNodeHint = (node: unknown) => {
  const target = node as PermissionTreeNode
  if (target.type === 'directory') return t('目录')
  if (target.type === 'menu') return t('菜单')
  return target.permission || t('按钮')
}

function emptyRole(): RoleRecord {
  return {
    id: 0,
    name: '',
    code: '',
    level: 3,
    dataScope: 'ALL',
    deptIds: [],
    permissionIds: [],
    enabled: true,
    system: false,
    manageable: true,
    assignable: true,
    description: '',
    createdAt: new Date().toISOString().slice(0, 10),
  }
}

function selectRole(role: RoleRecord | null) {
  if (!role) return
  currentRoleId.value = role.id
  selectedPermissionIds.value = [...role.permissionIds]
  nextTick(() => treeRef.value?.setCheckedKeys(selectedPermissionIds.value))
}

function handlePermissionCheck(
  node: PermissionTreeNode,
  checked: { checkedKeys: Array<string | number> },
) {
  const isChecked = checked.checkedKeys.includes(node.id)
  selectedPermissionIds.value = rbacStore.toggleRolePermission(
    selectedPermissionIds.value,
    node.id,
    isChecked,
  )
  treeRef.value?.setCheckedKeys(selectedPermissionIds.value)
}

async function savePermissions() {
  if (!currentRoleId.value) return ElMessage.warning(t('请先选择一个角色'))
  if (currentRole.value?.system) return ElMessage.warning(t('系统角色受保护，不允许修改授权'))
  if (!currentRole.value?.manageable) return ElMessage.warning(t('该角色超出当前账号可管理范围'))
  try {
    const saved = await rbacStore.updateRolePermissions(
      currentRoleId.value,
      selectedPermissionIds.value,
    )
    selectedPermissionIds.value = [...saved.permissionIds]
    treeRef.value?.setCheckedKeys(selectedPermissionIds.value)
    ElMessage.success(t('角色菜单与按钮权限保存成功'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('角色授权保存失败'))
  }
}

async function openDialog(role?: unknown) {
  if (role && !(role as RoleRecord).manageable) {
    ElMessage.warning(t('该角色超出当前账号可管理范围'))
    return
  }
  editing.value = Boolean(role)
  const initial = role ? { ...(role as RoleRecord) } : emptyRole()
  if (!role) initial.dataScope = availableDataScopeOptions.value[0]?.value ?? 'SELF'
  Object.assign(form, initial)
  form.deptIds = [...form.deptIds]
  form.permissionIds = [...form.permissionIds]
  dialogVisible.value = true
  await nextTick()
  formRef.value?.clearValidate()
}

async function saveRole() {
  if (!(await formRef.value?.validate().catch(() => false))) return
  if (form.level < currentUserLevel.value) {
    ElMessage.warning(t('不能创建或修改权限级别高于当前账号的角色'))
    return
  }
  if (form.dataScope === 'CUSTOM' && form.deptIds.length === 0) {
    ElMessage.warning(t('自定义数据权限不能为空'))
    return
  }
  if (form.dataScope !== 'CUSTOM') form.deptIds = []
  if (!editing.value && rbacStore.state.roles.some((role) => role.code === form.code)) {
    ElMessage.warning(t('角色标识已存在'))
    return
  }
  try {
    await rbacStore.saveRole({
      ...form,
      deptIds: [...form.deptIds],
      permissionIds: [...form.permissionIds],
    })
    dialogVisible.value = false
    ElMessage.success(t('角色保存成功'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('角色保存失败'))
  }
}

async function removeRole(role: unknown) {
  const target = role as RoleRecord
  if (target.system) return ElMessage.warning(t('系统角色不能删除'))
  if (!target.manageable) return ElMessage.warning(t('该角色超出当前账号可管理范围'))
  if (rbacStore.state.users.some((user) => user.roleIds.includes(target.id))) {
    return ElMessage.warning(t('该角色仍被用户使用，请先解除用户绑定'))
  }
  try {
    await ElMessageBox.confirm(t('确定删除角色“{0}”吗？', target.name), t('删除确认'), {
      confirmButtonText: t('确认'),
      cancelButtonText: t('取消'),
      type: 'warning',
    })
    await rbacStore.deleteRole(target.id)
    if (currentRoleId.value === target.id) currentRoleId.value = undefined
    ElMessage.success(t('删除成功'))
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

onMounted(() => void rbacStore.loadCoreData())
</script>

<template>
  <div class="app-container">
    <div class="page-heading">
      <div>
        <h1 class="page-title">{{ t('角色管理') }}</h1>
        <p class="page-description">
          {{ t('角色控制权限层级、数据范围，并从同一棵树获得目录、菜单和按钮权限。') }}
        </p>
      </div>
      <el-tag type="warning" effect="plain">{{ t('级别数值越小，权限层级越高') }}</el-tag>
    </div>

    <div class="head-container panel-card role-search">
      <el-input
        v-model="keyword"
        :prefix-icon="Search"
        :placeholder="t('角色名称 / 标识 / 描述')"
        clearable
      />
      <el-button type="primary" :icon="Search">{{ t('查询') }}</el-button>
      <el-button :icon="Refresh" @click="keyword = ''">{{ t('重置') }}</el-button>
      <el-button v-permission="'roles:add'" type="primary" :icon="Plus" @click="openDialog()">{{
        t('新增角色')
      }}</el-button>
    </div>

    <div class="role-layout">
      <section class="panel-card">
        <header class="section-header">
          <div>
            <strong>{{ t('角色列表') }}</strong
            ><span>{{ t('点击一行分配权限') }}</span>
          </div>
        </header>
        <el-table :data="filteredRoles" highlight-current-row border @current-change="selectRole">
          <el-table-column prop="name" :label="t('名称')" min-width="130"
            ><template #default="{ row }">{{
              roleName(row.code, row.name)
            }}</template></el-table-column
          >
          <el-table-column prop="code" :label="t('标识')" min-width="110"
            ><template #default="{ row }"
              ><code>{{ row.code }}</code></template
            ></el-table-column
          >
          <el-table-column :label="t('数据范围')" min-width="120"
            ><template #default="{ row }">{{
              scopeLabel(row.dataScope)
            }}</template></el-table-column
          >
          <el-table-column prop="level" :label="t('级别')" width="75" align="center" />
          <el-table-column
            prop="description"
            :label="t('描述')"
            min-width="160"
            show-overflow-tooltip
            ><template #default="{ row }">{{
              seedDescription('roles', row.code, row.description)
            }}</template></el-table-column
          >
          <el-table-column :label="t('状态')" width="80" align="center"
            ><template #default="{ row }"
              ><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{
                row.enabled ? t('启用') : t('停用')
              }}</el-tag></template
            ></el-table-column
          >
          <el-table-column :label="t('操作')" width="130" fixed="right" align="center">
            <template #default="{ row }">
              <el-button
                v-permission="'roles:edit'"
                link
                type="primary"
                :icon="Edit"
                :disabled="row.system || !row.manageable"
                @click.stop="openDialog(row)"
                >{{ t('编辑') }}</el-button
              >
              <el-button
                v-permission="'roles:del'"
                link
                type="danger"
                :icon="Delete"
                :disabled="row.system || !row.manageable"
                @click.stop="removeRole(row)"
                >{{ t('删除') }}</el-button
              >
            </template>
          </el-table-column>
        </el-table>
      </section>

      <section class="panel-card permission-panel">
        <header class="section-header">
          <div>
            <strong>{{ t('权限分配') }}</strong
            ><span>{{
              currentRole ? roleName(currentRole.code, currentRole.name) : t('请选择角色')
            }}</span>
          </div>
          <el-button
            v-permission="'roles:edit'"
            type="primary"
            size="small"
            :disabled="!currentRole || currentRole.system || !currentRole.manageable"
            @click="savePermissions"
            >{{ t('保存授权') }}</el-button
          >
        </header>
        <div v-if="currentRole" class="tree-toolbar">
          <el-tag size="small" effect="plain">{{
            t('已选 {0} 个节点', selectedPermissionIds.length)
          }}</el-tag>
          <span>{{ t('勾选父节点会选择所有后代；取消父节点会清空分支。') }}</span>
        </div>
        <el-tree
          v-if="currentRole"
          ref="treeRef"
          :data="permissionTree"
          node-key="id"
          show-checkbox
          :disabled="!currentRole.manageable"
          check-strictly
          default-expand-all
          :default-checked-keys="selectedPermissionIds"
          :props="{ label: 'title', children: 'children' }"
          @check="handlePermissionCheck"
        >
          <template #default="{ data }">
            <span class="permission-node"
              ><span>{{ nodeTitle(data) }}</span
              ><small>{{ permissionNodeHint(data) }}</small></span
            >
          </template>
        </el-tree>
        <el-empty v-else :description="t('从左侧选择一个角色后进行授权')" :image-size="72" />
      </section>
    </div>

    <el-dialog
      v-model="dialogVisible"
      :title="editing ? t('编辑角色') : t('新增角色')"
      width="560px"
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-width="90px">
        <el-form-item :label="t('角色名称')" prop="name"
          ><el-input v-model="form.name"
        /></el-form-item>
        <el-form-item :label="t('角色标识')" prop="code"
          ><el-input v-model="form.code" :disabled="editing" :placeholder="t('例如 operator')"
        /></el-form-item>
        <el-row :gutter="14">
          <el-col :span="12"
            ><el-form-item :label="t('角色级别')" prop="level"
              ><el-input-number
                v-model="form.level"
                :min="currentUserLevel"
                :max="99"
                controls-position="right"
                style="width: 100%" /></el-form-item
          ></el-col>
          <el-col :span="12"
            ><el-form-item :label="t('数据范围')"
              ><el-select v-model="form.dataScope" style="width: 100%"
                ><el-option
                  v-for="item in availableDataScopeOptions"
                  :key="item.value"
                  :label="enumText('dataScope', item.value)"
                  :value="item.value" /></el-select></el-form-item
          ></el-col>
        </el-row>
        <el-form-item v-if="form.dataScope === 'CUSTOM'" :label="t('数据权限')"
          ><el-select
            v-model="form.deptIds"
            multiple
            style="width: 100%"
            :placeholder="t('选择可访问部门')"
            ><el-option
              v-for="dept in rbacStore.state.departments.filter(
                (item) => item.enabled && item.manageable,
              )"
              :key="dept.id"
              :label="departmentName(dept.code, dept.name)"
              :value="dept.id" /></el-select
        ></el-form-item>
        <el-form-item :label="t('状态')"
          ><el-radio-group v-model="form.enabled"
            ><el-radio :value="true">{{ t('启用') }}</el-radio
            ><el-radio :value="false">{{ t('停用') }}</el-radio></el-radio-group
          ></el-form-item
        >
        <el-form-item :label="t('描述')"
          ><el-input v-model="form.description" type="textarea" :rows="4"
        /></el-form-item>
      </el-form>
      <template #footer
        ><el-button @click="dialogVisible = false">{{ t('取消') }}</el-button
        ><el-button type="primary" @click="saveRole">{{ t('确认') }}</el-button></template
      >
    </el-dialog>
  </div>
</template>

<style scoped lang="scss">
.role-search {
  display: flex;
  align-items: center;
  margin-bottom: 15px;
  padding: 12px 15px;
  gap: 8px;
}
.role-search .el-input {
  width: 250px;
}
.role-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(330px, 0.75fr);
  gap: 15px;
}
.section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 58px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--border-light);
}
.section-header > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.section-header strong {
  color: var(--text-primary);
  font-size: 14px;
}
.section-header span {
  color: var(--text-secondary);
  font-size: 11px;
}
.permission-panel :deep(.el-tree) {
  max-height: 580px;
  padding: 6px 12px 18px;
  overflow: auto;
}
.tree-toolbar {
  display: flex;
  align-items: center;
  padding: 10px 14px;
  color: var(--text-secondary);
  font-size: 11px;
  background: var(--surface-muted);
  gap: 8px;
}
.permission-node {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: space-between;
  min-width: 0;
  gap: 12px;
}
.permission-node small {
  color: #a8abb2;
  font-size: 10px;
}
code {
  padding: 3px 6px;
  color: var(--accent-text);
  background: var(--accent-soft);
  border-radius: 3px;
}
@media (max-width: 1100px) {
  .role-layout {
    grid-template-columns: 1fr;
  }
}
</style>
