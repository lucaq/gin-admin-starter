import { storageKey } from "@/config/app";
import { t, menuTitle } from "@/i18n";
import type { MessageKey } from "@/i18n/messages";
import { joinMenuPath, isRegisteredMenuPage } from "@/router/menu";
import type { MenuItem } from "@/types/menu";

export const tabsStorageKey = storageKey("tabs", 1);
export type VisitedTab = { path: string; location: string };
export type TabRoute = { path: string; title: string; affixed: boolean };

function storage(): Storage | undefined {
  try {
    return typeof window === "undefined" ? undefined : window.localStorage;
  } catch {
    return undefined;
  }
}
export function readTabsEnabled(store = storage()) {
  try {
    return store?.getItem(tabsStorageKey) === "true";
  } catch {
    return false;
  }
}
export function saveTabsEnabled(enabled: boolean, store = storage()) {
  try {
    store?.setItem(tabsStorageKey, String(enabled));
  } catch {
    /* session preference still works */
  }
}

const accountPages: Record<string, MessageKey> = {
  "/account/profile": "个人资料",
  "/account/password": "修改密码",
  "/account/security": "安全设置",
  "/account/sessions": "登录设备",
  "/account/logs": "登录日志",
};
export function authorizedTabRoutes(
  menus: MenuItem[],
  mustChangePassword: boolean,
) {
  const result: TabRoute[] = [];
  if (mustChangePassword) return result;
  const walk = (items: MenuItem[], parent = "") => {
    for (const item of items) {
      if (item.meta.hidden) continue;
      const path = joinMenuPath(parent, item.path);
      if (isRegisteredMenuPage(item.component))
        result.push({
          path,
          title: menuTitle(item),
          affixed: path === "/dashboard",
        });
      if (item.children?.length) walk(item.children, path);
    }
  };
  walk(menus);
  for (const [path, key] of Object.entries(accountPages))
    result.push({ path, title: t(key), affixed: false });
  return result;
}
export function reconcileVisitedTabs(
  previous: VisitedTab[],
  routes: TabRoute[],
  currentPath: string,
  search: string,
) {
  const known = new Set(routes.map((route) => route.path));
  const next: VisitedTab[] = [];
  for (const route of routes)
    if (route.affixed) next.push({ path: route.path, location: route.path });
  for (const tab of previous) {
    if (known.has(tab.path) && !next.some((item) => item.path === tab.path))
      next.push(tab);
  }
  if (known.has(currentPath)) {
    const index = next.findIndex((tab) => tab.path === currentPath);
    const active = { path: currentPath, location: currentPath + search };
    if (index >= 0) next[index] = active;
    else next.push(active);
  }
  return next;
}
export function closeVisitedTab(
  tabs: VisitedTab[],
  path: string,
  currentPath: string,
  routes: TabRoute[],
) {
  if (routes.some((route) => route.path === path && route.affixed))
    return { tabs };
  const allowed = new Set(routes.map((route) => route.path));
  const next = tabs.filter((tab) => tab.path !== path && allowed.has(tab.path));
  if (path !== currentPath) return { tabs: next };
  if (!next.length) return { tabs };
  const index = tabs.findIndex((tab) => tab.path === path);
  return {
    tabs: next,
    navigate: next[Math.min(Math.max(index - 1, 0), next.length - 1)].location,
  };
}
export function sameVisitedTabs(a: VisitedTab[], b: VisitedTab[]) {
  return (
    a.length === b.length &&
    a.every(
      (tab, i) => tab.path === b[i].path && tab.location === b[i].location,
    )
  );
}
