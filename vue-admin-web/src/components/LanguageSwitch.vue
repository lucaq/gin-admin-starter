<script setup lang="ts">
import { locale, setLocale, t, type Locale } from '@/i18n'
</script>
<template>
  <select
    class="language-switch"
    data-testid="locale-switch"
    :aria-label="t('语言')"
    :title="t('语言')"
    :value="locale"
    @change="setLocale(($event.target as HTMLSelectElement).value as Locale)"
  >
    <option value="en">English</option>
    <option value="zh-CN">简体中文</option>
  </select>
</template>
<style scoped>
.language-switch {
  color: var(--text-primary, #334155);
  background: var(--surface-bg, #fff);
  border: 1px solid var(--border-color, #d1d5db);
  padding: 5px 8px;
  border-radius: 5px;
  cursor: pointer;
  max-width: 100%;
}
</style>
