<script setup lang="ts">
import { t, routeTitle } from '@/i18n'
import { watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowDown, RefreshRight } from '@element-plus/icons-vue'
import { useTagsStore } from '@/stores/modules/tags'
import { useUiStore } from '@/stores/modules/ui'

const route = useRoute()
const router = useRouter()
const tagsStore = useTagsStore()
const uiStore = useUiStore()

watch(
  () => route.fullPath,
  () => tagsStore.add(route),
  { immediate: true },
)

async function closeTag(path: string) {
  const nextPath = tagsStore.closeTag(path, route.path)
  if (nextPath) await router.push(nextPath)
}

function command(command: string) {
  if (command === 'refresh') uiStore.refreshPage()
  if (command === 'others') tagsStore.closeOthers(route.path)
  if (command === 'all') {
    tagsStore.closeAll()
    void router.push('/dashboard')
  }
}
</script>

<template>
  <div class="tags-view" data-testid="visited-tabs" :aria-label="t('标签页操作')">
    <el-scrollbar class="tags-scrollbar">
      <div class="tags-list">
        <router-link
          v-for="tag in tagsStore.visited"
          :key="tag.path"
          :to="tag.fullPath"
          class="tag-item"
          :class="{ active: tag.path === route.path }"
        >
          <span>{{ routeTitle(tag.name, tag.title) }}</span>
          <button
            v-if="!tag.affix"
            class="tag-close"
            type="button"
            :aria-label="t('关闭标签')"
            @click.prevent.stop="closeTag(tag.path)"
          >
            ×
          </button>
        </router-link>
      </div>
    </el-scrollbar>
    <el-dropdown trigger="click" @command="command">
      <button class="tag-actions" type="button" :aria-label="t('标签页操作')">
        <el-icon><RefreshRight /></el-icon>
        <el-icon :size="12"><ArrowDown /></el-icon>
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item command="refresh">{{ t('刷新当前') }}</el-dropdown-item>
          <el-dropdown-item command="others">{{ t('关闭其他') }}</el-dropdown-item>
          <el-dropdown-item command="all">{{ t('关闭全部') }}</el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>
  </div>
</template>

<style scoped lang="scss">
.tags-view {
  display: flex;
  height: var(--tags-height);
  background: var(--surface-bg);
  border-top: 1px solid var(--border-lighter);
  border-bottom: 1px solid var(--border-color);
  box-shadow: 0 1px 3px var(--card-shadow);
}

.tags-scrollbar {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
}

.tags-list {
  display: inline-flex;
  align-items: center;
  height: 100%;
  padding: 0 8px;
  gap: 6px;
}

.tag-item {
  display: inline-flex;
  align-items: center;
  height: 26px;
  padding: 0 8px;
  color: var(--tag-text);
  font-size: 12px;
  line-height: 26px;
  text-decoration: none;
  background: var(--surface-bg);
  border: 1px solid var(--border-color);
  border-radius: 2px;

  &.active {
    color: #fff;
    background: var(--palette-action);
    border-color: var(--palette-action);

    &::before {
      width: 8px;
      height: 8px;
      margin-right: 5px;
      content: '';
      background: #fff;
      border-radius: 50%;
    }
  }
}

.tag-close {
  width: 16px;
  height: 16px;
  margin: 0 -3px 0 5px;
  padding: 0;
  color: inherit;
  font-size: 14px;
  line-height: 13px;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: 50%;

  &:hover {
    color: #fff;
    background: #b4bccc;
  }
}

.tag-actions {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 56px;
  height: 100%;
  color: var(--text-regular);
  cursor: pointer;
  background: var(--surface-bg);
  border: 0;
  border-left: 1px solid var(--border-color);
  gap: 2px;
}
</style>
