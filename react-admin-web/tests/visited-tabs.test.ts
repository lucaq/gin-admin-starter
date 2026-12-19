import { describe, expect, it } from "vitest";
import {
  authorizedTabRoutes,
  closeVisitedTab,
  readTabsEnabled,
  reconcileVisitedTabs,
  saveTabsEnabled,
  tabsStorageKey,
} from "@/utils/visitedTabs";
import type { MenuItem } from "@/types/menu";
import { storageKey } from "@/config/app";
const menus: MenuItem[] = [
  {
    name: "Dashboard",
    path: "/dashboard",
    component: "DashboardView",
    meta: { title: "工作台" },
  },
  {
    name: "System",
    path: "/system",
    component: "ParentView",
    meta: { title: "系统管理" },
    children: [
      {
        name: "SystemUsers",
        path: "users",
        component: "UserView",
        meta: { title: "用户管理" },
      },
      {
        name: "SystemRoles",
        path: "roles",
        component: "RoleView",
        meta: { title: "角色管理", hidden: true },
      },
      {
        name: "Unknown",
        path: "unknown",
        component: "NotRegistered",
        meta: { title: "Unknown" },
      },
    ],
  },
];
describe("optional authorized visited tabs", () => {
  it("defaults disabled and persists preference only in a separate scoped key", () => {
    const store = new Map<string, string>();
    const storage = {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => {
        store.set(key, value);
      },
    } as Storage;
    expect(tabsStorageKey).toBe(storageKey("tabs", 1));
    expect(readTabsEnabled(storage)).toBe(false);
    saveTabsEnabled(true, storage);
    expect(readTabsEnabled(storage)).toBe(true);
    expect([...store.keys()]).toEqual([tabsStorageKey]);
  });
  it("does not create tabs for hidden, unregistered or password-gated routes", () => {
    const routes = authorizedTabRoutes(menus, false);
    expect(routes.some((route) => route.path === "/system/roles")).toBe(false);
    expect(routes.some((route) => route.path === "/system/unknown")).toBe(
      false,
    );
    expect(authorizedTabRoutes(menus, true)).toEqual([]);
    const tabs = reconcileVisitedTabs(
      [{ path: "/system/roles", location: "/system/roles" }],
      routes,
      "/system/users",
      "?dept=2",
    );
    expect(tabs).toEqual([
      { path: "/dashboard", location: "/dashboard" },
      { path: "/system/users", location: "/system/users?dept=2" },
    ]);
    expect(
      closeVisitedTab(tabs, "/dashboard", "/system/users", routes).tabs,
    ).toEqual(tabs);
    expect(
      closeVisitedTab(tabs, "/system/users", "/system/users", routes),
    ).toEqual({ tabs: [tabs[0]], navigate: "/dashboard" });
  });
});
