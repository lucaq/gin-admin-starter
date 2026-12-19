import { ref } from 'vue'
import { defineStore } from 'pinia'
import type { RouteLocationNormalizedLoaded } from 'vue-router'

export interface VisitedTag {
  path: string
  fullPath: string
  name?: string
  title: string
  affix?: boolean
}

const dashboardTag: VisitedTag = {
  path: '/dashboard',
  fullPath: '/dashboard',
  name: 'Dashboard',
  title: '工作台',
  affix: true,
}

export const useTagsStore = defineStore('tags', () => {
  const visited = ref<VisitedTag[]>([dashboardTag])

  function add(route: RouteLocationNormalizedLoaded) {
    if (!route.name || route.meta.hidden) return
    const index = visited.value.findIndex((tag) => tag.path === route.path)
    const current: VisitedTag = {
      path: route.path,
      fullPath: route.fullPath,
      name: String(route.name),
      title: route.meta.title ?? '未命名页面',
      affix:
        route.path === '/dashboard' ||
        Boolean(route.meta.affix) ||
        Boolean(visited.value[index]?.affix),
    }
    if (index >= 0) visited.value[index] = current
    else visited.value.push(current)
  }

  function remove(path: string) {
    visited.value = visited.value.filter((tag) => tag.path !== path || tag.affix)
  }

  function closeTag(path: string, activePath: string): string | undefined {
    const index = visited.value.findIndex((tag) => tag.path === path)
    if (index < 0 || visited.value[index]?.affix) return
    remove(path)
    if (activePath === path) {
      return visited.value[Math.max(0, index - 1)]?.fullPath ?? '/dashboard'
    }
  }

  function closeOthers(path: string) {
    visited.value = visited.value.filter((tag) => tag.affix || tag.path === path)
  }

  function closeAll() {
    visited.value = visited.value.filter((tag) => tag.affix)
  }

  function reset() {
    visited.value = [dashboardTag]
  }

  return { visited, add, remove, closeTag, closeOthers, closeAll, reset }
})
