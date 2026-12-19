import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import {
  applyPalette,
  normalizePalette,
  readPalette,
  savePalette,
  type Palette,
} from '@/utils/palette'
import { readTabsPreference, saveTabsPreference } from '@/utils/tabsPreference'
import { applyTheme, readTheme, saveTheme, type ThemeMode } from '@/utils/theme'

export const useUiStore = defineStore('ui', () => {
  const sidebarCollapsed = ref(false)
  const mobileSidebarOpen = ref(false)
  const viewportWidth = ref(window.innerWidth)
  const refreshNonce = ref(0)
  const theme = ref<ThemeMode>(readTheme())
  const palette = ref<Palette>(readPalette())
  const tabsVisible = ref(readTabsPreference())

  const isMobile = computed(() => viewportWidth.value < 992)
  const isDark = computed(() => theme.value === 'dark')

  applyTheme(theme.value)
  applyPalette(palette.value)

  function toggleSidebar() {
    if (isMobile.value) mobileSidebarOpen.value = !mobileSidebarOpen.value
    else sidebarCollapsed.value = !sidebarCollapsed.value
  }

  function closeMobileSidebar() {
    mobileSidebarOpen.value = false
  }

  function updateViewport(width: number) {
    viewportWidth.value = width
    if (!isMobile.value) mobileSidebarOpen.value = false
  }

  function refreshPage() {
    refreshNonce.value += 1
  }

  function setTheme(nextTheme: ThemeMode) {
    theme.value = nextTheme
    applyTheme(nextTheme)
    saveTheme(nextTheme)
  }

  function setPalette(value: unknown) {
    const selected = normalizePalette(value)
    palette.value = selected
    applyPalette(selected)
    savePalette(selected)
  }

  function toggleTabs() {
    tabsVisible.value = !tabsVisible.value
    saveTabsPreference(tabsVisible.value)
  }

  function toggleTheme() {
    setTheme(isDark.value ? 'light' : 'dark')
  }

  return {
    sidebarCollapsed,
    mobileSidebarOpen,
    viewportWidth,
    refreshNonce,
    theme,
    palette,
    tabsVisible,
    toggleTabs,
    setPalette,
    isMobile,
    isDark,
    toggleSidebar,
    closeMobileSidebar,
    updateViewport,
    refreshPage,
    setTheme,
    toggleTheme,
  }
})
