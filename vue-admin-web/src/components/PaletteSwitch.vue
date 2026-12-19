<script setup lang="ts">
import { t } from '@/i18n'
import { useUiStore } from '@/stores/modules/ui'

const uiStore = useUiStore()
</script>

<template>
  <select
    class="palette-switch"
    data-testid="palette-switch"
    :aria-label="t('配色')"
    :title="t('配色')"
    :value="uiStore.palette"
    @change="uiStore.setPalette(($event.target as HTMLSelectElement).value)"
  >
    <option value="blue">{{ t('蓝色') }}</option>
    <option value="green">{{ t('绿色') }}</option>
  </select>
</template>

<style scoped>
.palette-switch {
  color: var(--text-primary);
  background: var(--surface-bg);
  border: 1px solid var(--border-color);
  padding: 5px 8px;
  border-radius: 5px;
  cursor: pointer;
  max-width: 100%;
  margin-right: 6px;
}
.palette-switch:focus-visible {
  outline: 2px solid var(--primary-color);
  outline-offset: 2px;
}
</style>
