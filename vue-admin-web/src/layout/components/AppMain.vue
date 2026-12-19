<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { useUiStore } from '@/stores/modules/ui'

const { refreshNonce } = storeToRefs(useUiStore())
</script>

<template>
  <main class="app-main">
    <router-view v-slot="{ Component, route }">
      <transition name="fade-transform" mode="out-in">
        <component :is="Component" :key="`${route.fullPath}:${refreshNonce}`" />
      </transition>
    </router-view>
  </main>
</template>

<style scoped>
.app-main {
  position: relative;
  min-height: calc(100vh - var(--header-height) - var(--visible-tags-height, 0px));
  padding-top: calc(var(--header-height) + var(--visible-tags-height, 0px));
  min-width: 0;
  overflow-x: auto;
}
</style>
