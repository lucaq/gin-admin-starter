import { t, useLanguage } from "@/i18n";
import { Button, Result } from "antd";
import { useNavigate } from "react-router-dom";

export default function ForbiddenPage() {
  useLanguage();
  const navigate = useNavigate();
  return (
    <Result
      status="403"
      title="403"
      subTitle={t("当前账号没有访问该页面的权限。")}
      extra={
        <Button type="primary" onClick={() => navigate("/dashboard")}>
          {t("返回工作台")}
        </Button>
      }
    />
  );
}
