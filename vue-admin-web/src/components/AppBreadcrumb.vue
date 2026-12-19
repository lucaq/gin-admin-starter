<script setup lang="ts">
import { t, routeTitle } from '@/i18n'
import { computed } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()
const breadcrumbs = computed(() =>
  route.matched.filter(
    (record) => record.meta.title && record.meta.breadcrumb !== false && record.name !== 'Root',
  ),
)
</script>

<template>
  <el-breadcrumb separator="/">
    <el-breadcrumb-item v-if="route.path !== '/dashboard'" :to="{ path: '/dashboard' }">
      {{ t('首页') }}
    </el-breadcrumb-item>
    <el-breadcrumb-item v-for="record in breadcrumbs" :key="record.path">
      {{ routeTitle(record.name, record.meta.title) }}
    </el-breadcrumb-item>
  </el-breadcrumb>
</template>

<style scoped>
.el-breadcrumb {
  font-size: 13px;
}

@media (max-width: 680px) {
  .el-breadcrumb {
    display: none;
  }
}
</style>
