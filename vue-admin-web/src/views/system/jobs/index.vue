<script setup lang="ts">
import { t, formatDate, jobName } from '@/i18n'
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useRbacStore } from '@/stores/modules/rbac'
import { useAuthStore } from '@/stores/modules/auth'
import type { JobRecord } from '@/types/rbac'

const rbacStore = useRbacStore()
const authStore = useAuthStore()
const keyword = ref('')
const status = ref<boolean | ''>('')
const dialogVisible = ref(false)
const editing = ref(false)
const form = reactive<JobRecord>(emptyForm())
function emptyForm(): JobRecord {
  return {
    id: 0,
    name: '',
    code: '',
    sort: 999,
    enabled: true,
    description: '',
    createdAt: new Date().toISOString().slice(0, 10),
  }
}
const rows = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  return rbacStore.state.jobs.filter(
    (row) =>
      (!query ||
        [row.name, jobName(row.code, row.name), row.code].some((value) =>
          value.toLowerCase().includes(query),
        )) &&
      (status.value === '' || row.enabled === status.value),
  )
})
async function openDialog(row?: unknown) {
  editing.value = Boolean(row)
  Object.assign(form, row ? { ...(row as JobRecord) } : emptyForm())
  dialogVisible.value = true
  await nextTick()
}
async function save() {
  if (!form.name || !form.code) return ElMessage.warning(t('名称和岗位标识不能为空'))
  if (!editing.value && rbacStore.state.jobs.some((row) => row.code === form.code))
    return ElMessage.warning(t('岗位标识已存在'))
  try {
    await rbacStore.saveJob({ ...form })
    dialogVisible.value = false
    ElMessage.success(t('岗位保存成功'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('岗位保存失败'))
  }
}
async function persistStatus(row: unknown) {
  const job = row as JobRecord
  try {
    await rbacStore.setJobStatus(job.id, job.enabled)
  } catch (error) {
    job.enabled = !job.enabled
    ElMessage.error(error instanceof Error ? error.message : t('岗位状态保存失败'))
  }
}
function resetFilters() {
  keyword.value = ''
  status.value = ''
}
async function remove(row: unknown) {
  const target = row as JobRecord
  if (rbacStore.state.users.some((user) => user.jobIds.includes(target.id)))
    return ElMessage.warning(t('岗位仍有关联用户'))
  try {
    await ElMessageBox.confirm(t('确定删除岗位“{0}”吗？', target.name), t('删除确认'), {
      confirmButtonText: t('确认'),
      cancelButtonText: t('取消'),
      type: 'warning',
    })
    await rbacStore.deleteJob(target.id)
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
        <h1 class="page-title">{{ t('岗位管理') }}</h1>
        <p class="page-description">{{ t('岗位描述员工职责，用户可以同时绑定多个岗位。') }}</p>
      </div>
    </div>
    <section class="panel-card">
      <div class="head-container job-filter">
        <el-input
          v-model="keyword"
          :prefix-icon="Search"
          :placeholder="t('岗位名称 / 标识')"
          clearable
        /><el-select v-model="status" :placeholder="t('全部状态')" clearable
          ><el-option :label="t('启用')" :value="true" /><el-option
            :label="t('停用')"
            :value="false" /></el-select
        ><el-button type="primary" :icon="Search">{{ t('查询') }}</el-button
        ><el-button :icon="Refresh" @click="resetFilters">{{ t('重置') }}</el-button>
      </div>
      <div class="crud-toolbar">
        <el-button v-permission="'job:add'" type="primary" :icon="Plus" @click="openDialog()">{{
          t('新增岗位')
        }}</el-button
        ><span class="muted">{{ t('共 {0} 条', rows.length) }}</span>
      </div>
      <el-table :data="rows" border stripe
        ><el-table-column prop="name" :label="t('名称')" min-width="150"
          ><template #default="{ row }">{{
            jobName(row.code, row.name)
          }}</template></el-table-column
        ><el-table-column prop="code" :label="t('岗位标识')" min-width="130"
          ><template #default="{ row }"
            ><code>{{ row.code }}</code></template
          ></el-table-column
        ><el-table-column prop="sort" :label="t('排序')" width="90" /><el-table-column
          :label="t('状态')"
          width="100"
          ><template #default="{ row }"
            ><el-switch
              v-model="row.enabled"
              :disabled="!authStore.can('job:edit')"
              @change="persistStatus(row)" /></template></el-table-column
        ><el-table-column prop="createdAt" :label="t('创建日期')" min-width="130"
          ><template #default="{ row }">{{ formatDate(row.createdAt) }}</template></el-table-column
        ><el-table-column :label="t('操作')" width="140"
          ><template #default="{ row }"
            ><el-button
              v-permission="'job:edit'"
              link
              type="primary"
              :icon="Edit"
              @click="openDialog(row)"
              >{{ t('编辑') }}</el-button
            ><el-button
              v-permission="'job:del'"
              link
              type="danger"
              :icon="Delete"
              @click="remove(row)"
              >{{ t('删除') }}</el-button
            ></template
          ></el-table-column
        ></el-table
      >
    </section>
    <el-dialog
      v-model="dialogVisible"
      :title="editing ? t('编辑岗位') : t('新增岗位')"
      width="480px"
      ><el-form :model="form" label-width="88px"
        ><el-form-item :label="t('岗位名称')" required
          ><el-input v-model="form.name" /></el-form-item
        ><el-form-item :label="t('岗位标识')" required
          ><el-input v-model="form.code" :disabled="editing" /></el-form-item
        ><el-form-item :label="t('岗位排序')"
          ><el-input-number
            v-model="form.sort"
            :min="0"
            controls-position="right"
            style="width: 100%" /></el-form-item
        ><el-form-item :label="t('岗位描述')"
          ><el-input v-model="form.description" type="textarea" :rows="3" /></el-form-item
        ><el-form-item :label="t('状态')"
          ><el-radio-group v-model="form.enabled"
            ><el-radio :value="true">{{ t('启用') }}</el-radio
            ><el-radio :value="false">{{ t('停用') }}</el-radio></el-radio-group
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
.job-filter {
  display: flex;
  align-items: center;
  gap: 8px;
}
.job-filter .el-input {
  width: 230px;
}
.job-filter .el-select {
  width: 120px;
}
code {
  padding: 3px 7px;
  color: var(--accent-text);
  background: var(--accent-soft);
  border-radius: 3px;
}
</style>
