<script setup lang="ts">
import { ref, watch } from 'vue'
import { useBrand } from '@/composables/useBrand'
import { appConfig } from '@/config/app'

defineProps<{ collapsed: boolean }>()
const logoAvailable = ref(true)
const { logoUrl } = useBrand()
watch(logoUrl, () => {
  logoAvailable.value = true
})
</script>

<template>
  <div class="sidebar-logo" :class="{ collapsed }">
    <img
      v-if="logoAvailable"
      class="logo-image"
      :src="logoUrl"
      :alt="appConfig.name"
      @error="logoAvailable = false"
    />
    <span v-else class="logo-mark">{{ appConfig.mark }}</span>
    <transition name="logo-title">
      <span v-if="!collapsed" class="logo-title">{{ appConfig.shortName }}</span>
    </transition>
  </div>
</template>

<style scoped>
.sidebar-logo {
  display: flex;
  align-items: center;
  height: var(--header-height);
  padding: 0 14px;
  overflow: hidden;
  color: white;
  background: var(--sidebar-bg);
  white-space: nowrap;
}

.sidebar-logo.collapsed {
  justify-content: center;
  padding: 0;
}

.logo-image,
.logo-mark {
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  border-radius: 8px;
  box-shadow: 0 5px 12px color-mix(in srgb, var(--primary-color) 28%, transparent);
}

.logo-image {
  object-fit: contain;
}

.logo-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: white;
  font-size: 11px;
  font-weight: 800;
  background: linear-gradient(135deg, var(--palette-gradient-start), var(--palette-gradient-end));
}

.logo-title {
  margin-left: 11px;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: 0.8px;
}

.logo-title-enter-active,
.logo-title-leave-active {
  transition: opacity 0.15s;
}

.logo-title-enter-from,
.logo-title-leave-to {
  opacity: 0;
}
</style>
