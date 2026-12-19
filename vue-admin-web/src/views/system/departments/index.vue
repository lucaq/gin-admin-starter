<script setup lang="ts">
import { t, formatDate, departmentName } from '@/i18n'
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import type { FormInstance } from 'element-plus'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useRbacStore } from '@/stores/modules/rbac'
import type { DepartmentRecord } from '@/types/rbac'
import { getDescendantIds } from '@/utils/rbac'

type DepartmentNode = DepartmentRecord & { children?: DepartmentNode[] }
const rbacStore = useRbacStore()
const keyword = ref('')
const enabled = ref<boolean | ''>('')
const dialogVisible = ref(false)
const editing = ref(false)
const formRef = ref<FormInstance>()
const form = reactive<DepartmentRecord>(emptyForm())

function emptyForm(): DepartmentRecord {
  return {
    id: 0,
    parentId: 0,
    code: '',
    name: '',
    sort: 999,
    enabled: true,
    manageable: true,
    canCreateChild: true,
    createdAt: new Date().toISOString().slice(0, 10),
  }
}
function buildTree(parentId = 0): DepartmentNode[] {
  return rbacStore.state.departments
    .filter((item) => item.parentId === parentId)
    .sort((a, b) => a.sort - b.sort)
    .map((item) => {
      const children = buildTree(item.id)
      return children.length ? { ...item, children } : { ...item }
    })
}
const tree = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  const filterNode = (node: DepartmentNode): DepartmentNode | null => {
    const children = node.children
      ?.map(filterNode)
      .filter((item): item is DepartmentNode => item !== null)
    if (
      ((!query ||
        [node.name, departmentName(node.code, node.name), node.code].some((value) =>
          value.toLowerCase().includes(query),
        )) &&
        (enabled.value === '' || node.enabled === enabled.value)) ||
      children?.length
    )
      return { ...node, ...(children?.length ? { children } : {}) }
    return null
  }
  return buildTree()
    .map(filterNode)
    .filter((item): item is DepartmentNode => item !== null)
})
const parentOptions = computed(() =>
  rbacStore.state.departments.filter(
    (item) =>
      item.id !== form.id &&
      !getDescendantIds(rbacStore.state.departments, form.id).includes(item.id),
  ),
)

async function openDialog(row?: unknown, parentId = 0) {
  if (row && !(row as DepartmentRecord).manageable) {
    ElMessage.warning(t('该部门仅作为组织路径显示，超出当前账号可管理范围'))
    return
  }
  editing.value = Boolean(row)
  Object.assign(form, row ? { ...(row as DepartmentRecord) } : { ...emptyForm(), parentId })
  dialogVisible.value = true
  await nextTick()
  formRef.value?.clearValidate()
}

function openRootChildDialog() {
  const parent =
    rbacStore.state.departments.find((item) => item.parentId === 0 && item.canCreateChild) ??
    rbacStore.state.departments.find((item) => item.canCreateChild)
  if (!parent) {
    ElMessage.warning(t('当前账号没有可新增下级部门的范围'))
    return
  }
  void openDialog(undefined, parent.id)
}
async function save() {
  if (!form.name.trim()) return ElMessage.warning(t('请输入部门名称'))
  try {
    await rbacStore.saveDepartment({ ...form })
    dialogVisible.value = false
    ElMessage.success(t('部门保存成功'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('部门保存失败'))
  }
}
function resetFilters() {
  keyword.value = ''
  enabled.value = ''
}
async function remove(row: unknown) {
  const target = row as DepartmentRecord
  if (target.parentId === 0) return ElMessage.warning(t('根部门不能删除'))
  if (getDescendantIds(rbacStore.state.departments, target.id).length)
    return ElMessage.warning(t('请先删除下级部门'))
  if (rbacStore.state.users.some((user) => user.deptId === target.id))
    return ElMessage.warning(t('部门仍有关联用户'))
  try {
    await ElMessageBox.confirm(t('确定删除部门“{0}”吗？', target.name), t('删除确认'), {
      confirmButtonText: t('确认'),
      cancelButtonText: t('取消'),
      type: 'warning',
    })
    await rbacStore.deleteDepartment(target.id)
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
        <h1 class="page-title">{{ t('部门管理') }}</h1>
        <p class="page-description">{{ t('组织结构同时用于用户归属和角色自定义数据范围。') }}</p>
      </div>
    </div>
    <section class="panel-card">
      <div class="head-container dept-filter">
        <el-input
          v-model="keyword"
          :prefix-icon="Search"
          :placeholder="t('部门名称')"
          clearable
        /><el-select v-model="enabled" :placeholder="t('全部状态')" clearable
          ><el-option :label="t('正常')" :value="true" /><el-option
            :label="t('禁用')"
            :value="false" /></el-select
        ><el-button type="primary" :icon="Search">{{ t('查询') }}</el-button
        ><el-button :icon="Refresh" @click="resetFilters">{{ t('重置') }}</el-button>
      </div>
      <div class="crud-toolbar">
        <el-button
          v-permission="'dept:add'"
          type="primary"
          :icon="Plus"
          :disabled="!rbacStore.state.departments.some((item) => item.canCreateChild)"
          @click="openRootChildDialog"
          >{{ t('新增部门') }}</el-button
        ><span class="muted">{{ t('树形组织机构') }}</span>
      </div>
      <el-table
        :data="tree"
        row-key="id"
        border
        default-expand-all
        :tree-props="{ children: 'children' }"
        ><el-table-column prop="name" :label="t('名称')" min-width="220"
          ><template #default="{ row }">{{
            departmentName(row.code, row.name)
          }}</template></el-table-column
        ><el-table-column prop="sort" :label="t('排序')" width="100" /><el-table-column
          :label="t('状态')"
          width="100"
          ><template #default="{ row }"
            ><el-tag :type="row.enabled ? 'success' : 'info'">{{
              row.enabled ? t('正常') : t('禁用')
            }}</el-tag></template
          ></el-table-column
        ><el-table-column prop="createdAt" :label="t('创建日期')" min-width="130"
          ><template #default="{ row }">{{ formatDate(row.createdAt) }}</template></el-table-column
        ><el-table-column :label="t('操作')" width="200" fixed="right"
          ><template #default="{ row }"
            ><el-button
              v-permission="'dept:add'"
              link
              type="success"
              :icon="Plus"
              :disabled="!row.canCreateChild"
              @click="openDialog(undefined, row.id)"
              >{{ t('新增') }}</el-button
            ><el-button
              v-permission="'dept:edit'"
              link
              type="primary"
              :icon="Edit"
              :disabled="!row.manageable"
              @click="openDialog(row)"
              >{{ t('编辑') }}</el-button
            ><el-button
              v-permission="'dept:del'"
              link
              type="danger"
              :icon="Delete"
              :disabled="row.parentId === 0 || !row.manageable"
              @click="remove(row)"
              >{{ t('删除') }}</el-button
            ></template
          ></el-table-column
        ></el-table
      >
    </section>
    <el-dialog
      v-model="dialogVisible"
      :title="editing ? t('编辑部门') : t('新增部门')"
      width="500px"
      ><el-form ref="formRef" :model="form" label-width="86px"
        ><el-form-item :label="t('部门名称')" required
          ><el-input v-model="form.name" /></el-form-item
        ><el-form-item :label="t('部门编码')"
          ><el-input v-model="form.code" :placeholder="t('留空由服务端生成')" /></el-form-item
        ><el-form-item :label="t('上级部门')"
          ><el-select v-model="form.parentId" style="width: 100%"
            ><el-option
              v-if="!rbacStore.state.departments.length"
              :label="t('顶级部门')"
              :value="0" /><el-option
              v-for="item in parentOptions.filter((option) => option.canCreateChild)"
              :key="item.id"
              :label="departmentName(item.code, item.name)"
              :value="item.id" /></el-select></el-form-item
        ><el-form-item :label="t('部门排序')"
          ><el-input-number
            v-model="form.sort"
            :min="0"
            :max="999"
            controls-position="right"
            style="width: 100%" /></el-form-item
        ><el-form-item :label="t('状态')"
          ><el-radio-group v-model="form.enabled"
            ><el-radio :value="true">{{ t('正常') }}</el-radio
            ><el-radio :value="false">{{ t('禁用') }}</el-radio></el-radio-group
          ></el-form-item
        ></el-form
      ><template #footer
        ><el-button @click="dialogVisible = false">{{ t('取消') }}</el-button
        ><el-button type="primary" @click="save">{{ t('确认') }}</el-button></template
      ></el-dialog
    >
  </div>
</template>

<style scoped>
.dept-filter {
  display: flex;
  align-items: center;
  gap: 8px;
}
.dept-filter .el-input {
  width: 220px;
}
.dept-filter .el-select {
  width: 120px;
}
</style>
