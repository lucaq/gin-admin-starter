<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import SidebarItem from './SidebarItem.vue'
import SidebarLogo from './SidebarLogo.vue'
import { useAuthStore } from '@/stores/modules/auth'
import { palettes } from '@/utils/palette'
import { useUiStore } from '@/stores/modules/ui'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const uiStore = useUiStore()
const { menus } = storeToRefs(authStore)
const { sidebarCollapsed, mobileSidebarOpen, isMobile } = storeToRefs(uiStore)

const menuCollapsed = computed(() => !isMobile.value && sidebarCollapsed.value)
const activeMenu = computed(() => route.path)
const sidebarBackground = computed(() => palettes[uiStore.palette].sidebar)

function handleSelect(path: string) {
  void router.push(path)
  if (isMobile.value) uiStore.closeMobileSidebar()
}
</script>

<template>
  <aside
    class="sidebar-container"
    :class="{
      collapsed: menuCollapsed,
      'mobile-visible': isMobile && mobileSidebarOpen,
    }"
  >
    <SidebarLogo :collapsed="menuCollapsed" />
    <el-scrollbar class="sidebar-scrollbar">
      <el-menu
        :default-active="activeMenu"
        :collapse="menuCollapsed"
        :collapse-transition="false"
        :background-color="sidebarBackground"
        text-color="#bfcbd9"
        active-text-color="#fff"
        unique-opened
        @select="handleSelect"
      >
        <SidebarItem v-for="item in menus" :key="item.path" :item="item" base-path="" />
      </el-menu>
    </el-scrollbar>
    <div v-if="!menuCollapsed" class="sidebar-version">Vue 3 · TypeScript</div>
  </aside>
</template>

<style scoped lang="scss">
.sidebar-container {
  position: fixed;
  top: 0;
  bottom: 0;
  left: 0;
  z-index: 1000;
  width: var(--sidebar-width);
  overflow: hidden;
  color: #bfcbd9;
  background: var(--sidebar-bg);
  box-shadow: 2px 0 6px rgb(0 21 41 / 35%);
  transition:
    width var(--transition-duration),
    transform var(--transition-duration);

  &.collapsed {
    width: var(--sidebar-collapsed-width);
    :deep(.el-menu-item),
    :deep(.el-sub-menu__title) {
      margin: 3px 4px;
      justify-content: center;
    }
    :deep(.el-menu--collapse) {
      width: 100%;
    }
  }

  :deep(.el-menu) {
    border-right: 0;
  }

  :deep(.el-menu-item),
  :deep(.el-sub-menu__title) {
    height: 44px;
    line-height: 44px;
    margin: 3px 8px;
    border-radius: 8px;
  }

  :deep(.el-menu-item:hover),
  :deep(.el-sub-menu__title:hover) {
    background-color: var(--sidebar-hover) !important;
  }

  :deep(.el-menu-item),
  :deep(.el-sub-menu__title) {
    padding-right: 12px;
  }

  :deep(.el-sub-menu .el-menu-item) {
    padding-left: 40px !important;
  }

  :deep(.el-sub-menu .el-menu) {
    background-color: var(--sidebar-submenu-bg) !important;
  }

  :deep(.el-sub-menu .el-menu-item:hover) {
    background-color: var(--sidebar-submenu-hover) !important;
  }

  :deep(.el-menu-item.is-active) {
    color: #fff;
    background: var(--palette-action) !important;
  }
}

.sidebar-scrollbar {
  height: calc(100% - var(--header-height) - 34px);
}

.sidebar-version {
  position: absolute;
  bottom: 0;
  left: 0;
  width: 100%;
  height: 34px;
  padding-left: 20px;
  font-size: 11px;
  line-height: 34px;
  color: rgb(191 203 217 / 45%);
  background: rgb(0 0 0 / 8%);
}

.is-mobile .sidebar-container {
  z-index: 999;
  width: var(--sidebar-width);
  transform: translate3d(calc(0px - var(--sidebar-width) - 8px), 0, 0);

  &.mobile-visible {
    transform: translate3d(0, 0, 0);
  }
}
</style>
