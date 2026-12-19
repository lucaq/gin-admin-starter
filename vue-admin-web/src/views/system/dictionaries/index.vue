<script setup lang="ts">
import { t, dictionaryName, dictionaryLabel, seedDescription } from '@/i18n'
import { computed, onMounted, reactive, ref } from 'vue'
import { Delete, Edit, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as adminApi from '@/api/admin'
import { invalidateDictionary } from '@/composables/useDictionary'
import type { DictionaryItemRecord, DictionaryTypeRecord } from '@/types/rbac'

const types = ref<DictionaryTypeRecord[]>([])
const items = ref<DictionaryItemRecord[]>([])
const selectedTypeId = ref(0)
const keyword = ref('')
const loading = ref(false)
const typeDialogVisible = ref(false)
const itemDialogVisible = ref(false)
const typeForm = reactive<DictionaryTypeRecord>(emptyType())
const itemForm = reactive<DictionaryItemRecord>(emptyItem())

function emptyType(): DictionaryTypeRecord {
  return {
    id: 0,
    code: '',
    name: '',
    enabled: true,
    system: false,
    description: '',
    createdAt: '',
    updatedAt: '',
  }
}

function emptyItem(): DictionaryItemRecord {
  return {
    id: 0,
    typeId: selectedTypeId.value,
    label: '',
    value: '',
    sort: 999,
    color: '',
    default: false,
    enabled: true,
    description: '',
    createdAt: '',
    updatedAt: '',
  }
}

const selectedType = computed(() => types.value.find((item) => item.id === selectedTypeId.value))
const requiredSystemValues = new Set(['男', '女', '未设置'])
const isRequiredSystemItem = (record: DictionaryItemRecord) =>
  selectedType.value?.code === 'sys_user_gender' && requiredSystemValues.has(record.value)
const filteredTypes = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  return types.value.filter(
    (item) =>
      !query ||
      `${item.name}${dictionaryName(item.code, item.name)}${item.code}${item.description}${seedDescription('dictionaryTypes', item.code, item.description)}`
        .toLowerCase()
        .includes(query),
  )
})

async function loadTypes(keepSelection = true) {
  loading.value = true
  try {
    types.value = await adminApi.listDictionaryTypes()
    if (!keepSelection || !types.value.some((item) => item.id === selectedTypeId.value)) {
      selectedTypeId.value = types.value[0]?.id ?? 0
    }
    await loadItems()
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('字典加载失败'))
  } finally {
    loading.value = false
  }
}

async function loadItems() {
  items.value = selectedTypeId.value ? await adminApi.listDictionaryItems(selectedTypeId.value) : []
}

async function selectType(record: DictionaryTypeRecord) {
  selectedTypeId.value = record.id
  try {
    await loadItems()
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('字典项加载失败'))
  }
}

function openType(record?: DictionaryTypeRecord) {
  Object.assign(typeForm, record ? { ...record } : emptyType())
  typeDialogVisible.value = true
}

async function saveType() {
  if (!typeForm.name.trim() || !/^[a-z][a-z0-9_]{1,63}$/.test(typeForm.code)) {
    return ElMessage.warning(t('请输入名称，编码需使用小写字母、数字和下划线'))
  }
  try {
    const saved = typeForm.id
      ? await adminApi.updateDictionaryType({ ...typeForm })
      : await adminApi.createDictionaryType({ ...typeForm })
    invalidateDictionary(saved.code)
    typeDialogVisible.value = false
    selectedTypeId.value = saved.id
    await loadTypes()
    ElMessage.success(t('字典类型保存成功'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('字典类型保存失败'))
  }
}

async function removeType(record: DictionaryTypeRecord) {
  try {
    await ElMessageBox.confirm(
      t('确定删除字典“{0}”吗？请先删除其全部字典项。', record.name),
      t('删除确认'),
      {
        confirmButtonText: t('确认'),
        cancelButtonText: t('取消'),
        type: 'warning',
      },
    )
    await adminApi.deleteDictionaryType(record.id)
    invalidateDictionary(record.code)
    await loadTypes(false)
    ElMessage.success(t('字典类型已删除'))
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

function openItem(record?: DictionaryItemRecord) {
  Object.assign(itemForm, record ? { ...record } : emptyItem())
  itemDialogVisible.value = true
}

async function saveItem() {
  if (!itemForm.label.trim() || !itemForm.value.trim()) {
    return ElMessage.warning(t('显示名称和字典值不能为空'))
  }
  if (itemForm.color && !/^#[0-9a-fA-F]{6}$/.test(itemForm.color)) {
    return ElMessage.warning(t('标签颜色需要使用 #409EFF 格式'))
  }
  try {
    itemForm.id
      ? await adminApi.updateDictionaryItem({ ...itemForm })
      : await adminApi.createDictionaryItem({ ...itemForm, typeId: selectedTypeId.value })
    if (selectedType.value) invalidateDictionary(selectedType.value.code)
    itemDialogVisible.value = false
    await loadItems()
    ElMessage.success(t('字典项保存成功'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('字典项保存失败'))
  }
}

async function removeItem(record: DictionaryItemRecord) {
  try {
    await ElMessageBox.confirm(t('确定删除字典项“{0}”吗？', record.label), t('删除确认'), {
      confirmButtonText: t('确认'),
      cancelButtonText: t('取消'),
      type: 'warning',
    })
    await adminApi.deleteDictionaryItem(record.id)
    if (selectedType.value) invalidateDictionary(selectedType.value.code)
    await loadItems()
    ElMessage.success(t('字典项已删除'))
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

onMounted(() => void loadTypes(false))
</script>

<template>
  <div class="app-container">
    <div class="page-heading">
      <div>
        <h1 class="page-title">{{ t('字典管理') }}</h1>
        <p class="page-description">
          {{ t('集中维护业务下拉选项；保存后使用该字典的页面会读取最新启用数据。') }}
        </p>
      </div>
    </div>

    <div class="dictionary-layout">
      <section class="panel-card type-panel">
        <div class="head-container type-filter">
          <el-input
            v-model="keyword"
            :prefix-icon="Search"
            clearable
            :placeholder="t('名称 / 编码')"
          />
          <el-button :icon="Refresh" circle @click="loadTypes()" />
        </div>
        <div class="crud-toolbar">
          <el-button v-permission="'dict:add'" type="primary" :icon="Plus" @click="openType()">{{
            t('新增字典')
          }}</el-button>
          <span class="muted">{{ t('{0} 个', filteredTypes.length) }}</span>
        </div>
        <div v-loading="loading" class="type-list">
          <button
            v-for="record in filteredTypes"
            :key="record.id"
            type="button"
            :class="{ active: record.id === selectedTypeId }"
            @click="selectType(record)"
          >
            <span
              ><strong>{{ dictionaryName(record.code, record.name) }}</strong
              ><small>{{ record.code }}</small></span
            >
            <el-tag size="small" :type="record.enabled ? 'success' : 'info'">{{
              record.enabled ? t('启用') : t('停用')
            }}</el-tag>
          </button>
        </div>
      </section>

      <section class="panel-card item-panel">
        <header class="section-header">
          <div>
            <strong>{{
              selectedType ? dictionaryName(selectedType.code, selectedType.name) : t('请选择字典')
            }}</strong>
            <span v-if="selectedType"
              >{{ selectedType.code }} ·
              {{
                seedDescription('dictionaryTypes', selectedType.code, selectedType.description) ||
                t('暂无说明')
              }}</span
            >
          </div>
          <div v-if="selectedType" class="header-actions">
            <el-button v-permission="'dict:edit'" :icon="Edit" @click="openType(selectedType)">{{
              t('编辑字典')
            }}</el-button>
            <el-button
              v-if="!selectedType.system"
              v-permission="'dict:del'"
              type="danger"
              plain
              :icon="Delete"
              @click="removeType(selectedType)"
              >{{ t('删除字典') }}</el-button
            >
            <el-button v-permission="'dict:add'" type="primary" :icon="Plus" @click="openItem()">{{
              t('新增字典项')
            }}</el-button>
          </div>
        </header>
        <el-table v-if="selectedType" :data="items" border stripe>
          <el-table-column :label="t('显示名称')" min-width="130">
            <template #default="{ row }">
              <el-tag
                :color="row.color || undefined"
                :style="row.color ? { color: '#fff', borderColor: row.color } : undefined"
                >{{ dictionaryLabel(selectedType?.code, row.value, row.label) }}</el-tag
              >
            </template>
          </el-table-column>
          <el-table-column prop="value" :label="t('字典值')" min-width="130"
            ><template #default="{ row }"
              ><code>{{ row.value }}</code></template
            ></el-table-column
          >
          <el-table-column prop="sort" :label="t('排序')" width="80" />
          <el-table-column :label="t('默认')" width="80"
            ><template #default="{ row }">{{
              row.default ? t('是') : '—'
            }}</template></el-table-column
          >
          <el-table-column :label="t('状态')" width="90"
            ><template #default="{ row }"
              ><el-tag size="small" :type="row.enabled ? 'success' : 'info'">{{
                row.enabled ? t('启用') : t('停用')
              }}</el-tag></template
            ></el-table-column
          >
          <el-table-column
            prop="description"
            :label="t('说明')"
            min-width="160"
            show-overflow-tooltip
          />
          <el-table-column :label="t('操作')" width="140" fixed="right">
            <template #default="{ row }">
              <el-button
                v-permission="'dict:edit'"
                link
                type="primary"
                :icon="Edit"
                @click="openItem(row as DictionaryItemRecord)"
                >{{ t('编辑') }}</el-button
              >
              <el-button
                v-permission="'dict:del'"
                link
                type="danger"
                :icon="Delete"
                :disabled="isRequiredSystemItem(row as DictionaryItemRecord)"
                @click="removeItem(row as DictionaryItemRecord)"
                >{{ t('删除') }}</el-button
              >
            </template>
          </el-table-column>
        </el-table>
        <el-empty v-else :description="t('请从左侧选择一个字典')" />
      </section>
    </div>

    <el-dialog
      v-model="typeDialogVisible"
      :title="typeForm.id ? t('编辑字典') : t('新增字典')"
      width="520px"
    >
      <el-form :model="typeForm" label-width="88px">
        <el-form-item :label="t('字典名称')" required
          ><el-input v-model="typeForm.name" maxlength="100"
        /></el-form-item>
        <el-form-item :label="t('字典编码')" required
          ><el-input
            v-model="typeForm.code"
            :disabled="Boolean(typeForm.id)"
            :placeholder="t('例如 order_source')"
        /></el-form-item>
        <el-form-item :label="t('说明')"
          ><el-input
            v-model="typeForm.description"
            type="textarea"
            :rows="3"
            maxlength="500"
            show-word-limit
        /></el-form-item>
        <el-form-item :label="t('状态')"
          ><el-switch v-model="typeForm.enabled" :disabled="typeForm.system"
        /></el-form-item>
      </el-form>
      <template #footer
        ><el-button @click="typeDialogVisible = false">{{ t('取消') }}</el-button
        ><el-button type="primary" @click="saveType">{{ t('保存') }}</el-button></template
      >
    </el-dialog>

    <el-dialog
      v-model="itemDialogVisible"
      :title="itemForm.id ? t('编辑字典项') : t('新增字典项')"
      width="540px"
    >
      <el-form :model="itemForm" label-width="88px">
        <el-form-item :label="t('显示名称')" required
          ><el-input v-model="itemForm.label" maxlength="100"
        /></el-form-item>
        <el-form-item :label="t('字典值')" required
          ><el-input
            v-model="itemForm.value"
            maxlength="100"
            :disabled="itemForm.id > 0 && isRequiredSystemItem(itemForm)"
        /></el-form-item>
        <el-form-item :label="t('排序')"
          ><el-input-number v-model="itemForm.sort" :min="0" :max="999999" style="width: 100%"
        /></el-form-item>
        <el-form-item :label="t('标签颜色')"
          ><el-input v-model="itemForm.color" placeholder="#409EFF"
            ><template #prepend
              ><span
                class="color-preview"
                :style="{ background: itemForm.color || '#ddd' }" /></template></el-input
        ></el-form-item>
        <el-form-item :label="t('说明')"
          ><el-input v-model="itemForm.description" type="textarea" :rows="2" maxlength="500"
        /></el-form-item>
        <el-form-item :label="t('选项')"
          ><el-checkbox v-model="itemForm.default">{{ t('默认选项') }}</el-checkbox
          ><el-checkbox
            v-model="itemForm.enabled"
            :disabled="itemForm.id > 0 && isRequiredSystemItem(itemForm)"
            >{{ t('启用') }}</el-checkbox
          ></el-form-item
        >
      </el-form>
      <template #footer
        ><el-button @click="itemDialogVisible = false">{{ t('取消') }}</el-button
        ><el-button type="primary" @click="saveItem">{{ t('保存') }}</el-button></template
      >
    </el-dialog>
  </div>
</template>

<style scoped>
.dictionary-layout {
  display: grid;
  grid-template-columns: 290px minmax(0, 1fr);
  gap: 15px;
}
.type-panel {
  overflow: hidden;
}
.type-filter {
  display: flex;
  gap: 8px;
}
.type-list {
  min-height: 300px;
  padding: 0 10px 14px;
}
.type-list button {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  padding: 11px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  text-align: left;
}
.type-list button:hover,
.type-list button.active {
  background: var(--accent-soft);
  color: var(--accent-text);
}
.type-list span {
  display: flex;
  min-width: 0;
  flex-direction: column;
}
.type-list small {
  margin-top: 3px;
  color: var(--text-secondary);
}
.section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px;
  border-bottom: 1px solid var(--border-light);
}
.section-header > div:first-child {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.section-header span {
  color: var(--text-secondary);
  font-size: 12px;
}
.header-actions {
  display: flex;
  gap: 8px;
}
.item-panel :deep(.el-table) {
  border-right: 0;
  border-left: 0;
}
code {
  color: var(--accent-text);
}
.color-preview {
  display: inline-block;
  width: 16px;
  height: 16px;
  border-radius: 4px;
  vertical-align: middle;
}
@media (max-width: 900px) {
  .dictionary-layout {
    grid-template-columns: 1fr;
  }
  .section-header {
    align-items: flex-start;
    flex-direction: column;
    gap: 12px;
  }
}
</style>
