<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import { storeToRefs } from 'pinia'
import AppMain from './components/AppMain.vue'
import Navbar from './components/Navbar.vue'
import Sidebar from './components/Sidebar/index.vue'
import TagsView from './components/TagsView.vue'
import { useUiStore } from '@/stores/modules/ui'

const uiStore = useUiStore()
const { sidebarCollapsed, mobileSidebarOpen, isMobile, tabsVisible } = storeToRefs(uiStore)

const onResize = () => uiStore.updateViewport(window.innerWidth)

onMounted(() => {
  onResize()
  window.addEventListener('resize', onResize)
})

onBeforeUnmount(() => window.removeEventListener('resize', onResize))
</script>

<template>
  <div
    class="app-layout"
    :class="{
      'is-collapsed': sidebarCollapsed && !isMobile,
      'is-mobile': isMobile,
      'mobile-open': mobileSidebarOpen,
      'with-tabs': tabsVisible,
    }"
  >
    <div
      v-if="isMobile && mobileSidebarOpen"
      class="mobile-mask"
      @click="uiStore.closeMobileSidebar"
    />
    <Sidebar />
    <div class="main-container">
      <header class="fixed-header">
        <Navbar />
        <TagsView v-show="tabsVisible" />
      </header>
      <AppMain />
    </div>
  </div>
</template>

<style scoped lang="scss">
.app-layout {
  min-height: 100%;
  --visible-tags-height: 0px;

  &.with-tabs {
    --visible-tags-height: var(--tags-height);
  }

  .main-container {
    min-height: 100%;
    min-width: 0;
    margin-left: var(--sidebar-width);
    background: var(--page-bg);
    transition: margin-left var(--transition-duration);
  }

  .fixed-header {
    position: fixed;
    top: 0;
    right: 0;
    left: var(--sidebar-width);
    z-index: 90;
    transition: left var(--transition-duration);
  }

  &.is-collapsed {
    .main-container {
      margin-left: var(--sidebar-collapsed-width);
    }

    .fixed-header {
      left: var(--sidebar-collapsed-width);
    }
  }

  &.is-mobile {
    .main-container {
      margin-left: 0;
    }

    .fixed-header {
      left: 0;
    }
  }
}

.mobile-mask {
  position: fixed;
  z-index: 998;
  inset: 0;
  background: rgb(0 0 0 / 45%);
}
</style>
