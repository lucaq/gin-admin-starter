import { t, useLanguage } from "@/i18n";
import { Button, Result } from "antd";
import { useNavigate } from "react-router-dom";

export default function NotFoundPage() {
  useLanguage();
  const navigate = useNavigate();
  return (
    <Result
      status="404"
      title="404"
      subTitle={t("页面不存在，或未由服务端菜单开放。")}
      extra={
        <Button type="primary" onClick={() => navigate("/dashboard")}>
          {t("返回工作台")}
        </Button>
      }
    />
  );
}
