import type { Component } from 'vue'
import type { RouteRecordRaw } from 'vue-router'
import type { MenuItem } from '@/types/menu'

export const viewRegistry: Record<string, Component> = {
  ParentView: () => import('@/views/parent/index.vue'),
  DashboardView: () => import('@/views/dashboard/index.vue'),
  RoleView: () => import('@/views/system/roles/index.vue'),
  UserView: () => import('@/views/system/users/index.vue'),
  MenuView: () => import('@/views/system/menus/index.vue'),
  DepartmentView: () => import('@/views/system/departments/index.vue'),
  TaskCenterView: () => import('@/tasks/TaskCenter.vue'),
  JobView: () => import('@/views/system/jobs/index.vue'),
  DictionaryView: () => import('@/views/system/dictionaries/index.vue'),
  OnlineView: () => import('@/views/monitor/online/index.vue'),
  OperationLogView: () => import('@/views/monitor/operation-logs/index.vue'),
}

export function menuToRoute(menu: MenuItem): RouteRecordRaw | null {
  const component = viewRegistry[menu.component]
  if (!component) return null

  const children = menu.children
    ?.map(menuToRoute)
    .filter((route): route is RouteRecordRaw => route !== null)

  return {
    path: menu.path,
    name: menu.name,
    component,
    redirect: menu.redirect,
    meta: { ...menu.meta },
    ...(children?.length ? { children } : {}),
  } as RouteRecordRaw
}

export function buildDynamicRoutes(menus: MenuItem[]): RouteRecordRaw[] {
  return menus.map(menuToRoute).filter((route): route is RouteRecordRaw => route !== null)
}
