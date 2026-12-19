<script setup lang="ts">
import { t, formatDate, departmentName } from '@/i18n'
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Refresh, Search } from '@element-plus/icons-vue'
import * as adminApi from '@/api/admin'
import type { OnlineSessionRecord } from '@/api/admin'

const keyword = ref('')
const selected = ref<OnlineSessionRecord[]>([])
const rows = ref<OnlineSessionRecord[]>([])
const loading = ref(false)
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

async function load() {
  loading.value = true
  try {
    const result = await adminApi.onlineSessions({
      keyword: keyword.value.trim(),
      page: page.value,
      pageSize: pageSize.value,
    })
    rows.value = result.items
    total.value = result.total
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('会话加载失败'))
  } finally {
    loading.value = false
  }
}

async function kick(targets: OnlineSessionRecord[]) {
  const kickable = targets.filter((row) => !row.currentSession)
  if (!kickable.length) return ElMessage.warning(t('不能在线强退当前会话'))
  try {
    await ElMessageBox.confirm(
      t('确认强制退出选中的 {0} 个会话吗？', kickable.length),
      t('强退确认'),
      {
        confirmButtonText: t('确认'),
        cancelButtonText: t('取消'),
        type: 'warning',
      },
    )
    await Promise.all(kickable.map((row) => adminApi.forceLogout(row.id)))
    selected.value = []
    await load()
    ElMessage.success(t('强退成功'))
  } catch (error) {
    if (error instanceof Error) ElMessage.error(error.message)
  }
}

function kickRow(row: unknown) {
  void kick([row as OnlineSessionRecord])
}

function search() {
  page.value = 1
  void load()
}
function reset() {
  keyword.value = ''
  page.value = 1
  void load()
}
onMounted(() => void load())
</script>

<template>
  <div class="app-container">
    <div class="page-heading">
      <div>
        <h1 class="page-title">{{ t('在线用户') }}</h1>
        <p class="page-description">{{ t('查看后台活动会话并强制退出异常账号。') }}</p>
      </div>
      <el-tag type="success">{{ t('在线 {0} 个会话', total) }}</el-tag>
    </div>
    <section class="panel-card">
      <div class="head-container online-filter">
        <el-input
          v-model="keyword"
          :prefix-icon="Search"
          :placeholder="t('用户名 / 昵称 / IP')"
          clearable
          @keyup.enter="search"
        />
        <el-button type="primary" :icon="Search" @click="search">{{ t('查询') }}</el-button>
        <el-button :icon="Refresh" @click="reset">{{ t('重置') }}</el-button>
      </div>
      <div class="crud-toolbar">
        <el-button
          v-permission="'online:kick'"
          type="danger"
          :icon="Delete"
          :disabled="selected.length === 0"
          @click="kick(selected)"
          >{{ t('批量强退') }}</el-button
        >
        <span class="muted">{{ t('数据来自服务端会话库') }}</span>
      </div>
      <el-table
        v-loading="loading"
        :data="rows"
        border
        stripe
        @selection-change="selected = $event"
      >
        <el-table-column type="selection" width="48" />
        <el-table-column prop="key" :label="t('会话编号')" min-width="180" show-overflow-tooltip />
        <el-table-column prop="username" :label="t('用户名')" min-width="100" />
        <el-table-column prop="nickname" :label="t('用户昵称')" min-width="110" />
        <el-table-column prop="department" :label="t('部门')" min-width="120"
          ><template #default="{ row }">{{
            departmentName(row.department_code, row.department)
          }}</template></el-table-column
        >
        <el-table-column prop="ip" :label="t('登录 IP')" min-width="125" />
        <el-table-column prop="device" :label="t('设备')" min-width="120" />
        <el-table-column prop="browser" label="User-Agent" min-width="180" show-overflow-tooltip />
        <el-table-column prop="loginAt" :label="t('登录时间')" min-width="170"
          ><template #default="{ row }">{{ formatDate(row.loginAt) }}</template></el-table-column
        >
        <el-table-column :label="t('操作')" width="80" fixed="right">
          <template #default="{ row }">
            <el-button
              v-permission="'online:kick'"
              link
              type="danger"
              :disabled="row.currentSession"
              @click="kickRow(row)"
              >{{ t('强退') }}</el-button
            >
          </template>
        </el-table-column>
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
.online-filter {
  display: flex;
  gap: 8px;
}
.online-filter .el-input {
  width: 240px;
}
.pager {
  justify-content: flex-end;
  padding: 16px;
}
</style>
