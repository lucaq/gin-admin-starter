<script setup lang="ts">
import { t, formatDate, enumText } from '@/i18n'
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import * as adminApi from '@/api/admin'
import type { OperationLogRecord } from '@/api/admin'

const keyword = ref('')
const result = ref('')
const rows = ref<OperationLogRecord[]>([])
const loading = ref(false)
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

async function load() {
  loading.value = true
  try {
    const response = await adminApi.operationLogs({
      keyword: keyword.value.trim(),
      result: result.value,
      page: page.value,
      pageSize: pageSize.value,
    })
    rows.value = response.items
    total.value = response.total
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('操作日志加载失败'))
  } finally {
    loading.value = false
  }
}
function search() {
  page.value = 1
  void load()
}
function reset() {
  keyword.value = ''
  result.value = ''
  page.value = 1
  void load()
}
function stringify(value: unknown) {
  return value ? JSON.stringify(value, null, 2) : '-'
}
onMounted(() => void load())
</script>

<template>
  <div class="app-container">
    <div class="page-heading">
      <div>
        <h1 class="page-title">{{ t('操作日志') }}</h1>
        <p class="page-description">{{ t('记录后台写操作的操作人、请求、结果和前后数据。') }}</p>
      </div>
    </div>
    <section class="panel-card">
      <div class="head-container log-filter">
        <el-input
          v-model="keyword"
          :prefix-icon="Search"
          :placeholder="t('操作人 / IP / 动作 / 资源')"
          clearable
          @keyup.enter="search"
        />
        <el-select v-model="result" :placeholder="t('全部结果')" clearable
          ><el-option :label="t('成功')" value="SUCCESS" /><el-option
            :label="t('失败')"
            value="FAILED"
        /></el-select>
        <el-button type="primary" :icon="Search" @click="search">{{ t('查询') }}</el-button>
        <el-button :icon="Refresh" @click="reset">{{ t('重置') }}</el-button>
      </div>
      <div class="crud-toolbar">
        <span class="muted">{{ t('审计日志只读，不提供前端清空接口') }}</span>
      </div>
      <el-table v-loading="loading" :data="rows" border stripe>
        <el-table-column type="expand">
          <template #default="{ row }"
            ><div class="log-detail">
              <strong>{{ t('请求 ID') }}</strong
              ><code>{{ row.requestId }}</code> <strong>{{ t('资源') }}</strong
              ><code
                >{{ enumText('auditResources', row.resourceType) }} /
                {{ row.resourceId || '-' }}</code
              >
              <strong>{{ t('变更前') }}</strong>
              <pre>{{ stringify(row.before) }}</pre>
              <strong>{{ t('变更后') }}</strong>
              <pre>{{ stringify(row.after) }}</pre>
              <strong>{{ t('失败原因') }}</strong
              ><span>{{ row.reason || '-' }}</span>
            </div></template
          >
        </el-table-column>
        <el-table-column prop="operatorName" :label="t('操作人')" min-width="110" />
        <el-table-column prop="ipAddress" label="IP" min-width="125" />
        <el-table-column prop="action" :label="t('动作')" min-width="150"
          ><template #default="{ row }">{{
            enumText('auditActions', row.action)
          }}</template></el-table-column
        >
        <el-table-column :label="t('请求')" min-width="220"
          ><template #default="{ row }"
            ><code>{{ row.method }} {{ row.route }}</code></template
          ></el-table-column
        >
        <el-table-column :label="t('结果')" width="90"
          ><template #default="{ row }"
            ><el-tag :type="row.result === 'SUCCESS' ? 'success' : 'danger'">{{
              row.result === 'SUCCESS' ? t('成功') : t('失败')
            }}</el-tag></template
          ></el-table-column
        >
        <el-table-column prop="createdAt" :label="t('创建日期')" min-width="170"
          ><template #default="{ row }">{{ formatDate(row.createdAt) }}</template></el-table-column
        >
      </el-table>
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        class="pager"
        background
        layout="total, sizes, prev, pager, next"
        :total="total"
        :page-sizes="[20, 50, 100]"
        @change="load"
      />
    </section>
  </div>
</template>

<style scoped>
.log-filter {
  display: flex;
  gap: 8px;
}
.log-filter .el-input {
  width: 260px;
}
.log-filter .el-select {
  width: 130px;
}
.log-detail {
  display: grid;
  grid-template-columns: 90px 1fr;
  align-items: start;
  padding: 8px 24px;
  gap: 10px;
}
.log-detail pre {
  margin: 0;
  white-space: pre-wrap;
}
.pager {
  justify-content: flex-end;
  padding: 16px;
}
</style>
