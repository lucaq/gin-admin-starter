<script setup lang="ts">
import PaletteSwitch from '@/components/PaletteSwitch.vue'
import LanguageSwitch from '@/components/LanguageSwitch.vue'
import { t, roleList } from '@/i18n'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  ArrowDown,
  Fold,
  FullScreen,
  Key,
  Menu,
  Moon,
  Sunny,
  User,
  Tickets,
} from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import AppBreadcrumb from '@/components/AppBreadcrumb.vue'
import { resetDynamicRoutes } from '@/router'
import { useAuthStore } from '@/stores/modules/auth'
import { useTagsStore } from '@/stores/modules/tags'
import { useUiStore } from '@/stores/modules/ui'

const router = useRouter()
const authStore = useAuthStore()
const tagsStore = useTagsStore()
const uiStore = useUiStore()
const isFullscreen = ref(false)

const sidebarIcon = computed(() => (uiStore.sidebarCollapsed ? Menu : Fold))

async function toggleFullscreen() {
  if (!document.fullscreenElement) await document.documentElement.requestFullscreen()
  else await document.exitFullscreen()
  isFullscreen.value = Boolean(document.fullscreenElement)
}

function navigate(path: string) {
  void router.push(path)
}

function switchTheme() {
  uiStore.toggleTheme()
  ElMessage.success(uiStore.isDark ? t('已切换到深色模式') : t('已切换到亮色模式'))
}

async function logout() {
  try {
    await authStore.logout()
  } catch (error) {
    if (error instanceof Error) ElMessage.warning(error.message)
  } finally {
    tagsStore.reset()
    resetDynamicRoutes()
    await router.replace('/login')
  }
}
</script>

<template>
  <div class="navbar">
    <button
      class="nav-action hamburger"
      type="button"
      :aria-label="t('展开或收起菜单')"
      @click="uiStore.toggleSidebar"
    >
      <el-icon :size="20"><component :is="sidebarIcon" /></el-icon>
    </button>
    <AppBreadcrumb />

    <div class="right-menu">
      <PaletteSwitch />
      <LanguageSwitch />
      <button
        class="nav-action"
        type="button"
        :aria-label="uiStore.isDark ? t('切换到亮色模式') : t('切换到深色模式')"
        :title="uiStore.isDark ? t('切换到亮色模式') : t('切换到深色模式')"
        @click="switchTheme"
      >
        <el-icon :size="18"><Moon v-if="uiStore.isDark" /><Sunny v-else /></el-icon>
      </button>
      <button
        class="nav-action desktop-action"
        type="button"
        :aria-label="t('全屏')"
        @click="toggleFullscreen"
      >
        <el-icon :size="18"><FullScreen /></el-icon>
      </button>

      <el-dropdown trigger="click">
        <button class="user-panel" type="button" :aria-label="t('个人中心')">
          <span class="avatar">{{ authStore.user?.avatar }}</span>
          <span class="user-copy">
            <strong>{{ authStore.user?.nickname }}</strong>
            <small>{{ authStore.user ? roleList(authStore.user.roles) : '' }}</small>
          </span>
          <el-icon><ArrowDown /></el-icon>
        </button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item :icon="User" @click="navigate('/account/profile')">{{
              t('个人中心')
            }}</el-dropdown-item>
            <el-dropdown-item :icon="Key" @click="navigate('/account/password')">{{
              t('修改密码')
            }}</el-dropdown-item>
            <el-dropdown-item
              :icon="Tickets"
              data-testid="visited-tabs-toggle"
              :aria-label="uiStore.tabsVisible ? t('隐藏标签页') : t('显示标签页')"
              @click="uiStore.toggleTabs"
              >{{ uiStore.tabsVisible ? t('隐藏标签页') : t('显示标签页') }}</el-dropdown-item
            >
            <el-dropdown-item divided @click="logout">{{ t('退出登录') }}</el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </div>
  </div>
</template>

<style scoped lang="scss">
.navbar {
  display: flex;
  align-items: center;
  height: var(--header-height);
  background: var(--surface-bg);
  min-width: 0;
  box-shadow: 0 1px 4px var(--header-shadow);
}

.nav-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 100%;
  color: var(--nav-text);
  cursor: pointer;
  background: transparent;
  border: 0;
  transition: background var(--transition-duration);

  &:hover {
    background: var(--surface-muted);
  }
}

.hamburger {
  width: 50px;
  margin-right: 8px;
}

.right-menu {
  display: flex;
  align-items: center;
  align-self: stretch;
  margin-left: auto;
  padding-right: 12px;
  min-width: 0;
}

.user-panel {
  display: flex;
  align-items: center;
  height: 100%;
  padding: 0 6px 0 10px;
  cursor: pointer;
  background: transparent;
  border: 0;
}

.avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  color: white;
  font-size: 14px;
  font-weight: 600;
  background: linear-gradient(135deg, var(--palette-gradient-end), var(--palette-gradient-start));
  border-radius: 7px;
}

.user-copy {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  min-width: 0;
  max-width: 124px;
  margin: 0 8px;
  line-height: 1.35;

  strong {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-primary);
    font-size: 13px;
    font-weight: 500;
  }

  small {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-secondary);
    font-size: 11px;
  }
}

@media (max-width: 680px) {
  .desktop-action,
  .user-copy {
    display: none;
  }
  .right-menu {
    padding-right: 4px;
  }
  .nav-action {
    width: 34px;
    flex-shrink: 0;
  }
  .hamburger {
    width: 40px;
    margin-right: 2px;
  }
  .user-panel {
    padding: 0 2px;
  }
}
</style>
