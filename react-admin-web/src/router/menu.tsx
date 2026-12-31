import { t, menuTitle } from "@/i18n";
import {
  AppstoreOutlined,
  ApartmentOutlined,
  AuditOutlined,
  BarsOutlined,
  DashboardOutlined,
  DatabaseOutlined,
  IdcardOutlined,
  LaptopOutlined,
  MenuOutlined,
  MonitorOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  TeamOutlined,
  UserOutlined,
} from "@ant-design/icons";
import type { MenuProps } from "antd";
import { Spin } from "antd";
import {
  lazy,
  Suspense,
  type ComponentType,
  type LazyExoticComponent,
  type ReactNode,
} from "react";
import { Navigate, Outlet, type RouteObject } from "react-router-dom";

import type { MenuItem } from "@/types/menu";
import NotFoundPage from "@/pages/errors/NotFoundPage";

const componentRegistry: Record<string, LazyExoticComponent<ComponentType>> = {
  DashboardView: lazy(() => import("@/pages/DashboardPage")),
  RoleView: lazy(() => import("@/pages/system/RolesPage")),
  UserView: lazy(() => import("@/pages/system/UsersPage")),
  MenuView: lazy(() => import("@/pages/system/MenusPage")),
  DepartmentView: lazy(() => import("@/pages/system/DepartmentsPage")),
  TaskCenterView: lazy(() => import("@/tasks/TaskCenter")),
  JobView: lazy(() => import("@/pages/system/JobsPage")),
  DictionaryView: lazy(() => import("@/pages/system/DictionariesPage")),
  OnlineView: lazy(() => import("@/pages/monitor/OnlinePage")),
  OperationLogView: lazy(() => import("@/pages/monitor/OperationLogsPage")),
};

export function isRegisteredMenuPage(component: string) {
  return Object.hasOwn(componentRegistry, component);
}

function routeElement(component: string): ReactNode {
  if (component === "ParentView") return <Outlet />;
  const View = componentRegistry[component];
  if (!View) return <NotFoundPage />;
  return (
    <Suspense
      fallback={
        <div className="route-loading">
          <Spin />
          <span>{t("正在加载页面…")}</span>
        </div>
      }
    >
      <View />
    </Suspense>
  );
}

const iconRegistry: Record<string, ReactNode> = {
  DataBoard: <DashboardOutlined />,
  Setting: <SettingOutlined />,
  User: <UserOutlined />,
  UserFilled: <TeamOutlined />,
  Menu: <MenuOutlined />,
  OfficeBuilding: <ApartmentOutlined />,
  Postcard: <IdcardOutlined />,
  Collection: <DatabaseOutlined />,
  Monitor: <MonitorOutlined />,
  Connection: <LaptopOutlined />,
  Tickets: <AuditOutlined />,
};

export function menuIcon(name?: string) {
  return iconRegistry[name || ""] || <AppstoreOutlined />;
}

export function joinMenuPath(parentPath: string, path: string) {
  if (path.startsWith("/")) return path;
  return `${parentPath.replace(/\/$/, "")}/${path}`.replace(/\/+/g, "/");
}

export interface FlatMenuEntry {
  item: MenuItem;
  fullPath: string;
  parents: string[];
}

export function flattenMenus(
  menus: MenuItem[],
  parentPath = "",
  parents: string[] = [],
): FlatMenuEntry[] {
  return menus.flatMap((item) => {
    const fullPath = joinMenuPath(parentPath, item.path);
    const current = { item, fullPath, parents };
    return [
      current,
      ...flattenMenus(item.children || [], fullPath, [
        ...parents,
        menuTitle(item),
      ]),
    ];
  });
}

export function buildMenuRoutes(
  menus: MenuItem[],
  parentPath = "",
): RouteObject[] {
  return menus
    .filter((item) => !item.meta.hidden)
    .map((item) => {
      const fullPath = joinMenuPath(parentPath, item.path);
      const children = buildMenuRoutes(item.children || [], fullPath);
      const route: RouteObject = {
        path: item.path,
        element: routeElement(item.component),
        children,
      };
      if (item.redirect && children.length) {
        route.children = [
          { index: true, element: <Navigate to={item.redirect} replace /> },
          ...children,
        ];
      }
      return route;
    });
}

export function menuItems(
  menus: MenuItem[],
  parentPath = "",
): NonNullable<MenuProps["items"]> {
  return menus
    .filter((item) => !item.meta.hidden)
    .map((item) => {
      const fullPath = joinMenuPath(parentPath, item.path);
      return {
        key: fullPath,
        icon: menuIcon(item.meta.icon),
        label: menuTitle(item),
        title: menuTitle(item),
        children: item.children?.length
          ? menuItems(item.children, fullPath)
          : undefined,
      };
    });
}

export const fallbackNav = () => [
  { key: "/dashboard", icon: <DashboardOutlined />, label: t("工作台") },
  {
    key: "/system",
    icon: <BarsOutlined />,
    label: t("系统管理"),
    disabled: true,
  },
  {
    key: "/monitor",
    icon: <SafetyCertificateOutlined />,
    label: t("系统监控"),
    disabled: true,
  },
];
