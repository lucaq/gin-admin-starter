<script setup lang="ts">
import { t } from '@/i18n'
import { useRouter } from 'vue-router'
const router = useRouter()
</script>

<template>
  <div class="error-page">
    <strong>404</strong>
    <h1>{{ t('页面没有找到') }}</h1>
    <p>{{ t('地址可能已失效，或者页面还没有加入动态菜单。') }}</p>
    <el-button type="primary" @click="router.push('/dashboard')">{{ t('返回首页') }}</el-button>
  </div>
</template>

<style scoped src="./error.css" />
