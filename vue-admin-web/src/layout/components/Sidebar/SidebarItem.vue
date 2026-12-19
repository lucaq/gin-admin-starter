<script setup lang="ts">
import { menuTitle } from '@/i18n'
import { computed, type Component } from 'vue'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'
import type { MenuItem } from '@/types/menu'

const props = defineProps<{
  item: MenuItem
  basePath: string
}>()

const icons = ElementPlusIconsVue as Record<string, Component>

function resolvePath(path: string, basePath: string) {
  if (path.startsWith('/')) return path
  return [basePath.replace(/\/$/, ''), path].filter(Boolean).join('/') || '/'
}

const currentPath = computed(() => resolvePath(props.item.path, props.basePath))
</script>

<template>
  <el-sub-menu v-if="item.children?.length" :index="currentPath">
    <template #title>
      <el-icon v-if="item.meta.icon">
        <component :is="icons[item.meta.icon]" />
      </el-icon>
      <span>{{ menuTitle(item.name, item.meta.title) }}</span>
    </template>
    <SidebarItem
      v-for="child in item.children"
      :key="child.path"
      :item="child"
      :base-path="currentPath"
    />
  </el-sub-menu>

  <el-menu-item v-else :index="currentPath">
    <el-icon v-if="item.meta.icon">
      <component :is="icons[item.meta.icon]" />
    </el-icon>
    <template #title>{{ menuTitle(item.name, item.meta.title) }}</template>
  </el-menu-item>
</template>
