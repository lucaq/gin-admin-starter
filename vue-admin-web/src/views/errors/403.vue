<script setup lang="ts">
import { t } from '@/i18n'
import { useRouter } from 'vue-router'
const router = useRouter()
</script>

<template>
  <div class="error-page">
    <strong>403</strong>
    <h1>{{ t('无权访问当前页面') }}</h1>
    <p>{{ t('你的账号缺少所需权限，请联系管理员调整角色。') }}</p>
    <el-button type="primary" @click="router.push('/dashboard')">{{ t('返回首页') }}</el-button>
  </div>
</template>

<style scoped src="./error.css" />
