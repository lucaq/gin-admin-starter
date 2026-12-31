import { avatarSource } from "@/utils/account";
import { t, useLanguage, menuTitle, summaryRoleLabel } from "@/i18n";
import { LanguageSwitch } from "@/components/LanguageSwitch";
import { PaletteSwitch } from "@/components/PaletteSwitch";
import {
  FullscreenExitOutlined,
  FullscreenOutlined,
  KeyOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  UserOutlined,
} from "@ant-design/icons";
import { Avatar, Button, Dropdown, Layout, Menu, Space, Tooltip } from "antd";
import type { ReactNode } from "react";
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";

import { BrandLogo } from "@/components/BrandLogo";
import { fallbackNav, flattenMenus, menuItems } from "@/router/menu";
import { appConfig, buildPageTitle } from "@/config/app";
import { useAuthStore } from "@/stores/auth";
import { getInitials } from "@/utils/account";
import {
  authorizedTabRoutes,
  closeVisitedTab,
  readTabsEnabled,
  reconcileVisitedTabs,
  sameVisitedTabs,
  saveTabsEnabled,
  type VisitedTab,
} from "@/utils/visitedTabs";

const { Header, Sider, Content } = Layout;

export default function AdminLayout({ children }: { children: ReactNode }) {
  const language = useLanguage();
  const navigate = useNavigate();
  const location = useLocation();
  const { user, menus, logout } = useAuthStore();
  const [narrow, setNarrow] = useState(
    () => window.matchMedia("(max-width: 820px)").matches,
  );
  const [collapsed, setCollapsed] = useState(narrow);
  const [tabsEnabled, setTabsEnabled] = useState(readTabsEnabled);
  const [tabHistory, setTabHistory] = useState<{
    owner: number | undefined;
    tabs: VisitedTab[];
  }>({ owner: user?.id, tabs: [] });
  useEffect(() => {
    const media = window.matchMedia("(max-width: 820px)");
    const handle = (event: MediaQueryListEvent) => {
      setNarrow(event.matches);
      setCollapsed(event.matches);
    };
    media.addEventListener("change", handle);
    return () => media.removeEventListener("change", handle);
  }, []);
  const goTo = (path: string) => {
    navigate(path);
    if (narrow) setCollapsed(true);
  };
  const toggleTabs = () => {
    const next = !tabsEnabled;
    setTabsEnabled(next);
    saveTabsEnabled(next);
    if (!next) setTabHistory({ owner: user?.id, tabs: [] });
  };
  const [fullscreen, setFullscreen] = useState(
    Boolean(document.fullscreenElement),
  );

  useEffect(() => {
    const handler = () => setFullscreen(Boolean(document.fullscreenElement));
    document.addEventListener("fullscreenchange", handler);
    return () => document.removeEventListener("fullscreenchange", handler);
  }, []);

  const entries = flattenMenus(menus);
  const tabRoutes = authorizedTabRoutes(
    menus,
    Boolean(user?.mustChangePassword),
  );
  const visitedTabs = tabsEnabled
    ? reconcileVisitedTabs(
        tabHistory.owner === user?.id ? tabHistory.tabs : [],
        tabRoutes,
        location.pathname,
        location.search,
      )
    : [];
  // Reconcile only authorized paths; the visible list is derived synchronously above.
  useEffect(() => {
    let active = true;
    queueMicrotask(() => {
      if (!active) return;
      setTabHistory((previous) => {
        const routes = authorizedTabRoutes(
          menus,
          Boolean(user?.mustChangePassword),
        );
        const next = tabsEnabled
          ? reconcileVisitedTabs(
              previous.owner === user?.id ? previous.tabs : [],
              routes,
              location.pathname,
              location.search,
            )
          : [];
        return previous.owner === user?.id &&
          sameVisitedTabs(previous.tabs, next)
          ? previous
          : { owner: user?.id, tabs: next };
      });
    });
    return () => {
      active = false;
    };
  }, [
    menus,
    user?.id,
    user?.mustChangePassword,
    location.pathname,
    location.search,
    tabsEnabled,
  ]);
  const closeTab = (path: string) => {
    const result = closeVisitedTab(
      visitedTabs,
      path,
      location.pathname,
      tabRoutes,
    );
    setTabHistory({ owner: user?.id, tabs: result.tabs });
    if (result.navigate) goTo(result.navigate);
  };
  const current = entries
    .filter(
      (entry) =>
        location.pathname === entry.fullPath ||
        location.pathname.startsWith(`${entry.fullPath}/`),
    )
    .sort((a, b) => b.fullPath.length - a.fullPath.length)[0];
  const openKeys = entries
    .filter((entry) => current?.fullPath.startsWith(`${entry.fullPath}/`))
    .map((entry) => entry.fullPath);

  const toggleFullscreen = async () => {
    if (document.fullscreenElement) await document.exitFullscreen();
    else await document.documentElement.requestFullscreen();
  };

  const documentTitle = buildPageTitle(
    current
      ? menuTitle(current.item)
      : location.pathname.startsWith("/account")
        ? t("个人中心")
        : undefined,
  );
  useEffect(() => {
    document.title = documentTitle;
  }, [documentTitle]);

  return (
    <Layout className="admin-shell">
      <Sider
        className={`admin-sider${narrow ? " admin-sider--mobile" : ""}${narrow && collapsed ? " admin-sider--closed" : ""}`}
        width={language === "en" ? 248 : 216}
        collapsedWidth={narrow ? 0 : 64}
        collapsed={collapsed}
        trigger={null}
      >
        <button
          className="brand"
          onClick={() => goTo("/dashboard")}
          aria-label={t("返回工作台")}
        >
          <BrandLogo />
          {!collapsed && (
            <span className="brand-copy">
              <strong>{appConfig.shortName}</strong>
              <small>{t("管理控制台")}</small>
            </span>
          )}
        </button>
        <div className="admin-menu-scroll">
          <Menu
            className="admin-menu"
            mode="inline"
            inlineIndent={16}
            theme="dark"
            items={menus.length ? menuItems(menus) : fallbackNav()}
            selectedKeys={[current?.fullPath || location.pathname]}
            defaultOpenKeys={openKeys}
            onClick={({ key }) => goTo(key)}
          />
        </div>
        {!collapsed && <div className="sider-foot">{appConfig.copyright}</div>}
      </Sider>

      {narrow && !collapsed && (
        <button
          type="button"
          className="mobile-sidebar-backdrop"
          aria-label={t("关闭菜单")}
          onClick={() => setCollapsed(true)}
        />
      )}
      <Layout className="admin-main-layout">
        <Header className="admin-topbar">
          <div className="topbar-left">
            <Button
              type="text"
              data-testid="sidebar-toggle"
              aria-label={collapsed ? t("展开菜单") : t("收起菜单")}
              icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              onClick={() => setCollapsed((value) => !value)}
            />
            <div className="breadcrumb-copy">
              <span>{current?.parents.join(" / ") || t("管理控制台")}</span>
              <strong>
                {(current ? menuTitle(current.item) : undefined) ||
                  (location.pathname.startsWith("/account")
                    ? t("个人中心")
                    : t("页面"))}
              </strong>
            </div>
          </div>
          <Space size={6} className="topbar-controls">
            <PaletteSwitch />
            <LanguageSwitch />
            <Tooltip title={fullscreen ? t("退出全屏") : t("全屏")}>
              <Button
                type="text"
                className="fullscreen-control"
                icon={
                  fullscreen ? (
                    <FullscreenExitOutlined />
                  ) : (
                    <FullscreenOutlined />
                  )
                }
                onClick={() => void toggleFullscreen()}
              />
            </Tooltip>
            <Dropdown
              trigger={["click"]}
              menu={{
                items: [
                  {
                    key: "profile",
                    icon: <UserOutlined />,
                    label: t("个人资料"),
                  },
                  {
                    key: "password",
                    icon: <KeyOutlined />,
                    label: t("修改密码"),
                  },
                  {
                    key: "toggle-tabs",
                    label: (
                      <span data-testid="visited-tabs-toggle">
                        {tabsEnabled ? t("关闭标签栏") : t("开启标签栏")}
                      </span>
                    ),
                  },
                  { type: "divider" },
                  {
                    key: "logout",
                    icon: <LogoutOutlined />,
                    label: t("退出登录"),
                    danger: true,
                  },
                ],
                onClick: ({ key }) => {
                  if (key === "logout")
                    void logout().finally(() => navigate("/login"));
                  else if (key === "toggle-tabs") toggleTabs();
                  else goTo(`/account/${key}`);
                },
              }}
            >
              <button
                className="user-chip"
                type="button"
                data-testid="account-menu"
                aria-label={t("个人中心")}
              >
                <Avatar src={avatarSource(user?.avatar)}>
                  {getInitials(user?.nickname)}
                </Avatar>
                <span>
                  <strong>{user?.nickname}</strong>
                  <small>{summaryRoleLabel(user) || t("管理员")}</small>
                </span>
              </button>
            </Dropdown>
          </Space>
        </Header>
        {tabsEnabled && visitedTabs.length > 0 && !user?.mustChangePassword && (
          <nav
            className="visited-tabs"
            data-testid="visited-tabs"
            aria-label={t("已访问标签")}
          >
            {visitedTabs.map((tab) => {
              const route = tabRoutes.find((item) => item.path === tab.path);
              if (!route) return null;
              const active = tab.path === location.pathname;
              return (
                <div
                  className={`visited-tab${active ? " visited-tab--active" : ""}`}
                  key={tab.path}
                >
                  <button
                    type="button"
                    className="visited-tab-link"
                    title={route.title}
                    aria-current={active ? "page" : undefined}
                    onClick={() => goTo(tab.location)}
                  >
                    {route.title}
                  </button>
                  {!route.affixed && visitedTabs.length > 1 && (
                    <button
                      className="visited-tab-close"
                      type="button"
                      aria-label={t("关闭标签：{0}", route.title)}
                      onClick={() => closeTab(tab.path)}
                    >
                      ×
                    </button>
                  )}
                </div>
              );
            })}
          </nav>
        )}
        <Content className="admin-content">{children}</Content>
      </Layout>
    </Layout>
  );
}
