<script setup lang="ts">
import { elementLocale } from '@/i18n'
import { initializeBrand } from '@/composables/useBrand'

initializeBrand()
</script>

<template>
  <el-config-provider :locale="elementLocale()">
    <router-view />
  </el-config-provider>
</template>
