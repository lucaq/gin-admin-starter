<script setup lang="ts">
import { t, nodeTitle, uiText } from '@/i18n'
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useRbacStore } from '@/stores/modules/rbac'
import { useAuthStore } from '@/stores/modules/auth'
import type { PermissionNode, PermissionNodeType, PermissionTreeNode } from '@/types/rbac'
import { getDescendantIds } from '@/utils/rbac'

const rbacStore = useRbacStore()
const authStore = useAuthStore()
const keyword = ref('')
const typeFilter = ref<PermissionNodeType | ''>('')
const dialogVisible = ref(false)
const editing = ref(false)
const formRef = ref<FormInstance>()
const form = reactive<PermissionNode>(emptyNode())

const rules = computed<FormRules<PermissionNode>>(() => ({
  title: [{ required: true, message: t('请输入标题'), trigger: 'blur' }],
  path: [
    {
      validator: (_rule, value, callback) =>
        form.type === 'action' || value ? callback() : callback(new Error(t('请输入路由地址'))),
      trigger: 'blur',
    },
  ],
  permission: [
    {
      validator: (_rule, value, callback) =>
        form.type !== 'action' || value ? callback() : callback(new Error(t('请输入权限标识'))),
      trigger: 'blur',
    },
  ],
}))

const typeText = { directory: '目录', menu: '菜单', action: '按钮' }
const typeTag = { directory: 'info', menu: 'primary', action: 'warning' } as const
const nodeTypeText = (type: unknown) => uiText(typeText[type as PermissionNodeType])
const nodeTypeTag = (type: unknown) => typeTag[type as PermissionNodeType]

function emptyNode(): PermissionNode {
  return {
    id: 0,
    parentId: 0,
    type: 'menu',
    title: '',
    name: '',
    path: '',
    component: '',
    redirect: '',
    icon: '',
    permission: '',
    sort: 999,
    hidden: false,
    cache: false,
    enabled: true,
  }
}

const filteredTree = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  const matches = (node: PermissionTreeNode): PermissionTreeNode | null => {
    const children = node.children
      ?.map(matches)
      .filter((item): item is PermissionTreeNode => item !== null)
    const selfMatches =
      (!query ||
        [node.title, nodeTitle(node), node.path, node.permission].some((value) =>
          value?.toLowerCase().includes(query),
        )) &&
      (!typeFilter.value || node.type === typeFilter.value)
    if (selfMatches || children?.length)
      return { ...node, ...(children?.length ? { children } : {}) }
    return null
  }
  return rbacStore
    .permissionTree(true)
    .map(matches)
    .filter((item): item is PermissionTreeNode => item !== null)
})

const parentOptions = computed(() =>
  rbacStore.state.permissionNodes.filter((node) => node.type !== 'action' && node.id !== form.id),
)

async function openDialog(node?: unknown, parentId?: number) {
  editing.value = Boolean(node)
  Object.assign(
    form,
    node ? { ...(node as PermissionNode) } : { ...emptyNode(), parentId: parentId ?? 0 },
  )
  dialogVisible.value = true
  await nextTick()
  formRef.value?.clearValidate()
}

async function save() {
  if (!(await formRef.value?.validate().catch(() => false))) return
  if (form.type !== 'action' && !form.name?.trim()) {
    ElMessage.warning(t('目录和菜单必须填写唯一的路由名称'))
    return
  }
  if (form.type === 'menu' && !form.component?.trim()) {
    ElMessage.warning(t('菜单必须填写已登记的组件键'))
    return
  }
  if (
    form.type !== 'action' &&
    rbacStore.state.permissionNodes.some(
      (node) => node.id !== form.id && node.type !== 'action' && node.name === form.name,
    )
  ) {
    ElMessage.warning(t('路由名称已存在'))
    return
  }
  if (
    form.type === 'action' &&
    rbacStore.state.permissionNodes.some(
      (node) => node.id !== form.id && node.permission === form.permission,
    )
  ) {
    ElMessage.warning(t('权限标识已存在'))
    return
  }
  if (
    form.parentId === form.id ||
    getDescendantIds(rbacStore.state.permissionNodes, form.id).includes(form.parentId)
  ) {
    ElMessage.warning(t('上级节点不能是自身或其后代'))
    return
  }
  if (form.type === 'action') {
    form.path = ''
    form.component = ''
    form.redirect = ''
    form.icon = ''
    form.hidden = true
    form.cache = false
  } else {
    form.permission = ''
    if (form.type === 'directory') form.component = 'ParentView'
  }
  try {
    await rbacStore.savePermissionNode({ ...form })
    dialogVisible.value = false
    ElMessage.success(t('权限节点保存成功'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('权限节点保存失败'))
  }
}

function resetFilters() {
  keyword.value = ''
  typeFilter.value = ''
}

async function remove(node: unknown) {
  const target = node as PermissionNode
  try {
    await ElMessageBox.confirm(
      t('确定删除权限节点“{0}”吗？有子节点或角色引用时服务端会拒绝。', target.title),
      t('删除确认'),
      { confirmButtonText: t('确认'), cancelButtonText: t('取消'), type: 'warning' },
    )
    await rbacStore.deletePermissionNode(target.id)
    ElMessage.success(t('删除成功'))
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

const protectedNames = new Set([
  'Dashboard',
  'System',
  'SystemUsers',
  'SystemRoles',
  'SystemMenus',
  'SystemDepartments',
  'SystemJobs',
  'SystemDictionaries',
  'Monitor',
  'OnlineUsers',
  'OperationLogs',
  'Tasks',
  'TasksOverview',
  'TasksAsync',
  'TasksSchedules',
  'TasksExecutions',
  'TasksEvents',
  'TasksWorkers',
  'TasksSettings',
])
const protectedPermissions = new Set([
  'user:list',
  'user:add',
  'user:edit',
  'user:del',
  'user:reset',
  'roles:list',
  'roles:add',
  'roles:edit',
  'roles:del',
  'menu:list',
  'menu:add',
  'menu:edit',
  'menu:del',
  'dept:list',
  'dept:add',
  'dept:edit',
  'dept:del',
  'job:list',
  'job:add',
  'job:edit',
  'job:del',
  'dict:list',
  'dict:add',
  'dict:edit',
  'dict:del',
  'online:kick',
  'log:list',
  'task:overview',
  'task:list',
  'task:detail',
  'task:retry',
  'task:cancel',
  'task:reconcile',
  'task:action:list',
  'task:schedule:list',
  'task:schedule:status',
  'task:schedule:trigger',
  'task:execution:list',
  'task:event:list',
  'task:event:redeliver',
  'task:worker:list',
  'task:limit:list',
  'task:limit:edit',
])
const isProtected = (node: Partial<PermissionNode>) =>
  protectedNames.has(node.name ?? '') || protectedPermissions.has(node.permission ?? '')
onMounted(() => void rbacStore.loadCoreData())
</script>

<template>
  <div class="app-container">
    <div class="page-heading">
      <div>
        <h1 class="page-title">{{ t('菜单管理') }}</h1>
        <p class="page-description">
          {{ t('目录、页面和按钮维护在同一棵树中，角色授权也使用这棵树。') }}
        </p>
      </div>
      <el-tag type="success" effect="plain">{{ t('动态组件采用白名单加载') }}</el-tag>
    </div>
    <section class="panel-card">
      <div class="head-container menu-filter">
        <el-input
          v-model="keyword"
          :prefix-icon="Search"
          :placeholder="t('标题 / 路由 / 权限标识')"
          clearable
        />
        <el-select v-model="typeFilter" :placeholder="t('全部类型')" clearable
          ><el-option :label="t('目录')" value="directory" /><el-option
            :label="t('菜单')"
            value="menu" /><el-option :label="t('按钮')" value="action"
        /></el-select>
        <el-button type="primary" :icon="Search">{{ t('查询') }}</el-button
        ><el-button :icon="Refresh" @click="resetFilters">{{ t('重置') }}</el-button>
      </div>
      <div class="crud-toolbar">
        <el-button
          v-if="authStore.user?.superAdmin"
          v-permission="'menu:add'"
          type="primary"
          :icon="Plus"
          @click="openDialog()"
          >{{ t('新增顶级节点') }}</el-button
        ><span class="muted">{{
          t('共 {0} 个权限节点', rbacStore.state.permissionNodes.length)
        }}</span>
      </div>
      <el-table
        :data="filteredTree"
        row-key="id"
        border
        default-expand-all
        :tree-props="{ children: 'children' }"
      >
        <el-table-column prop="title" :label="t('标题')" min-width="190">
          <template #default="{ row }"
            ><div class="title-cell">
              <el-tag :type="nodeTypeTag(row.type)" size="small" effect="plain">{{
                nodeTypeText(row.type)
              }}</el-tag
              ><span>{{
                nodeTitle({
                  type: row.type,
                  permission: row.permission,
                  name: row.name,
                  title: row.title,
                })
              }}</span>
            </div></template
          >
        </el-table-column>
        <el-table-column prop="sort" :label="t('排序')" width="70" align="center" />
        <el-table-column prop="permission" :label="t('权限标识')" min-width="150"
          ><template #default="{ row }"
            ><code v-if="row.permission">{{ row.permission }}</code
            ><span v-else>-</span></template
          ></el-table-column
        >
        <el-table-column prop="path" :label="t('路由地址')" min-width="150" show-overflow-tooltip />
        <el-table-column
          prop="component"
          :label="t('组件键')"
          min-width="150"
          show-overflow-tooltip
        />
        <el-table-column :label="t('缓存')" width="70" align="center"
          ><template #default="{ row }">{{
            row.cache ? t('是') : t('否')
          }}</template></el-table-column
        >
        <el-table-column :label="t('可见')" width="70" align="center"
          ><template #default="{ row }">{{
            row.hidden ? t('否') : t('是')
          }}</template></el-table-column
        >
        <el-table-column :label="t('状态')" width="80" align="center"
          ><template #default="{ row }"
            ><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{
              row.enabled ? t('启用') : t('停用')
            }}</el-tag></template
          ></el-table-column
        >
        <el-table-column :label="t('操作')" width="190" fixed="right" align="center">
          <template #default="{ row }"
            ><el-button
              v-if="row.type !== 'action' && authStore.user?.superAdmin"
              v-permission="'menu:add'"
              link
              type="success"
              :icon="Plus"
              @click="openDialog(undefined, row.id)"
              >{{ t('新增') }}</el-button
            ><el-button
              v-if="authStore.user?.superAdmin"
              v-permission="'menu:edit'"
              link
              type="primary"
              :icon="Edit"
              :disabled="isProtected(row)"
              @click="openDialog(row)"
              >{{ t('编辑') }}</el-button
            ><el-button
              v-if="authStore.user?.superAdmin"
              v-permission="'menu:del'"
              link
              type="danger"
              :icon="Delete"
              :disabled="isProtected(row)"
              @click="remove(row)"
              >{{ t('删除') }}</el-button
            ></template
          >
        </el-table-column>
      </el-table>
    </section>

    <el-dialog
      v-model="dialogVisible"
      :title="editing ? t('编辑权限节点') : t('新增权限节点')"
      width="640px"
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-width="86px">
        <el-form-item :label="t('节点类型')"
          ><el-radio-group v-model="form.type" :disabled="editing"
            ><el-radio-button value="directory">{{ t('目录') }}</el-radio-button
            ><el-radio-button value="menu">{{ t('菜单') }}</el-radio-button
            ><el-radio-button value="action">{{ t('按钮') }}</el-radio-button></el-radio-group
          ></el-form-item
        >
        <el-row :gutter="16">
          <el-col :xs="24" :sm="12"
            ><el-form-item
              :label="form.type === 'action' ? t('按钮名称') : t('菜单标题')"
              prop="title"
              ><el-input v-model="form.title" /></el-form-item
          ></el-col>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('上级节点')"
              ><el-select v-model="form.parentId" style="width: 100%"
                ><el-option :label="t('顶级节点')" :value="0" /><el-option
                  v-for="item in parentOptions"
                  :key="item.id"
                  :label="nodeTitle(item)"
                  :value="item.id" /></el-select></el-form-item
          ></el-col>
          <el-col v-if="form.type === 'action'" :span="24"
            ><el-form-item :label="t('权限标识')" prop="permission"
              ><el-input
                v-model="form.permission"
                :placeholder="t('例如 user:add')" /></el-form-item
          ></el-col>
          <template v-else>
            <el-col :xs="24" :sm="12"
              ><el-form-item :label="t('路由名称')"
                ><el-input v-model="form.name" :placeholder="t('唯一名称')" /></el-form-item
            ></el-col>
            <el-col :xs="24" :sm="12"
              ><el-form-item :label="t('路由地址')" prop="path"
                ><el-input
                  v-model="form.path"
                  :placeholder="t('顶级以 / 开头，子级使用相对路径')" /></el-form-item
            ></el-col>
            <el-col :xs="24" :sm="12"
              ><el-form-item :label="t('组件键')"
                ><el-input
                  v-model="form.component"
                  :disabled="form.type === 'directory'"
                  :placeholder="t('必须在前端白名单登记')" /></el-form-item
            ></el-col>
            <el-col :xs="24" :sm="12"
              ><el-form-item :label="t('菜单图标')"
                ><el-input
                  v-model="form.icon"
                  :placeholder="t('Element Plus 图标名')" /></el-form-item
            ></el-col>
            <el-col :span="24"
              ><el-form-item :label="t('重定向')"
                ><el-input
                  v-model="form.redirect"
                  :placeholder="t('目录可设置默认子页面')" /></el-form-item
            ></el-col>
          </template>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('排序')"
              ><el-input-number
                v-model="form.sort"
                :min="0"
                :max="999"
                controls-position="right"
                style="width: 100%" /></el-form-item
          ></el-col>
          <el-col :xs="24" :sm="12"
            ><el-form-item :label="t('状态')"
              ><el-radio-group v-model="form.enabled"
                ><el-radio :value="true">{{ t('启用') }}</el-radio
                ><el-radio :value="false">{{ t('停用') }}</el-radio></el-radio-group
              ></el-form-item
            ></el-col
          >
          <el-col v-if="form.type !== 'action'" :xs="24" :sm="12"
            ><el-form-item :label="t('菜单缓存')"><el-switch v-model="form.cache" /></el-form-item
          ></el-col>
          <el-col v-if="form.type !== 'action'" :xs="24" :sm="12"
            ><el-form-item :label="t('菜单可见')"
              ><el-switch
                v-model="form.hidden"
                :active-value="false"
                :inactive-value="true" /></el-form-item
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
.menu-filter {
  display: flex;
  align-items: center;
  gap: 8px;
}
.menu-filter .el-input {
  width: 240px;
}
.menu-filter .el-select {
  width: 130px;
}
.title-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}
code {
  padding: 2px 6px;
  color: #b88230;
  font-size: 11px;
  background: #fdf6ec;
  border-radius: 3px;
}
</style>
