import { App as AntApp, ConfigProvider, theme } from "antd";
import zhCN from "antd/locale/zh_CN";
import enUS from "antd/locale/en_US";
import { useEffect } from "react";
import { useLanguage } from "@/i18n";
import { appConfig, localizedAppDescription } from "@/config/app";
import { useThemedBrandAsset } from "@/styles/brandAssets";
import { paletteColors, usePalette } from "@/styles/palette";
import { BrowserRouter } from "react-router-dom";

import AppRouter from "@/router/AppRouter";

export default function App() {
  const language = useLanguage();
  const colors = paletteColors(usePalette());
  const favicon = useThemedBrandAsset("favicon", appConfig.favicon);
  useEffect(() => {
    const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
    if (link) link.href = favicon;
  }, [favicon]);
  useEffect(() => {
    document.documentElement.lang = language;
    const description = document.querySelector<HTMLMetaElement>(
      'meta[name="description"]',
    );
    if (description) description.content = localizedAppDescription();
  }, [language]);
  return (
    <ConfigProvider
      locale={language === "zh-CN" ? zhCN : enUS}
      theme={{
        algorithm: theme.defaultAlgorithm,
        token: {
          colorPrimary: colors.action,
          colorPrimaryHover: colors.actionHover,
          colorPrimaryActive: colors.actionActive,
          colorInfo: "#1677ff",
          colorSuccess: "#079447",
          colorText: colors.ink,
          colorTextSecondary: colors.muted,
          colorBorder: colors.line,
          colorBgLayout: colors.canvas,
          borderRadius: 9,
          borderRadiusLG: 10,
          controlHeight: 36,
          fontFamily:
            "Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif",
        },
        components: {
          Button: { primaryShadow: "none", fontWeight: 600 },
          Card: { headerFontSize: 15 },
          Menu: {
            darkItemBg: colors.sidebar,
            darkSubMenuItemBg: colors.sidebarSubmenu,
            darkItemHoverBg: colors.sidebarHover,
            darkItemSelectedBg: colors.action,
          },
          Table: {
            headerBg: colors.header,
            headerColor: colors.muted,
            cellPaddingBlock: 12,
          },
        },
      }}
    >
      <AntApp>
        <BrowserRouter>
          <AppRouter />
        </BrowserRouter>
      </AntApp>
    </ConfigProvider>
  );
}
