import { t, useLanguage } from "@/i18n";
import { Spin } from "antd";

export function LoadingScreen() {
  useLanguage();
  return (
    <div className="loading-screen">
      <div className="brand-mark">G</div>
      <Spin size="large" />
      <span>{t("正在进入管理系统…")}</span>
    </div>
  );
}
