import { t, useLanguage, seedLabel, summaryRoleLabel } from "@/i18n";
import {
  ApartmentOutlined,
  ArrowRightOutlined,
  KeyOutlined,
  TeamOutlined,
  UserOutlined,
} from "@ant-design/icons";
import { Button, Card, Col, Progress, Row, Space } from "antd";
import { useNavigate } from "react-router-dom";

import { PageHeader } from "@/components/PageHeader";
import { paletteColors, usePalette } from "@/styles/palette";
import { useAuthStore } from "@/stores/auth";
import { useRbacStore } from "@/stores/rbac";

export default function DashboardPage() {
  useLanguage();
  const colors = paletteColors(usePalette());
  const navigate = useNavigate();
  const user = useAuthStore((state) => state.user);
  const data = useRbacStore((state) => state.data);
  const activeUsers = data.users.filter((item) => item.enabled).length;
  const enabledRoles = data.roles.filter((item) => item.enabled).length;

  const stats = [
    {
      label: t("系统用户"),
      value: data.users.length,
      hint: t("{0} 位状态正常", activeUsers),
      icon: <UserOutlined />,
    },
    {
      label: t("角色数量"),
      value: data.roles.length,
      hint: t("{0} 个角色启用", enabledRoles),
      icon: <TeamOutlined />,
    },
    {
      label: t("部门数量"),
      value: data.departments.length,
      hint: t("组织架构节点"),
      icon: <ApartmentOutlined />,
    },
    {
      label: t("权限节点"),
      value: data.permissionNodes.length,
      hint: t("菜单与操作权限"),
      icon: <KeyOutlined />,
    },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("概览")}
        title={t("上午好，{0}", user?.nickname || t("管理员"))}
        description={t("这里汇总了当前系统的组织、角色与权限状态。")}
        actions={
          <Button type="primary" onClick={() => navigate("/system/users")}>
            {t("管理用户")}
          </Button>
        }
      />

      <Row gutter={[14, 14]}>
        {stats.map((stat) => (
          <Col xs={24} sm={12} xl={6} key={stat.label}>
            <Card className="stat-card">
              <div className="stat-icon">{stat.icon}</div>
              <div className="stat-copy">
                <span>{stat.label}</span>
                <strong>{stat.value}</strong>
                <small>{stat.hint}</small>
              </div>
            </Card>
          </Col>
        ))}
      </Row>

      <Row gutter={[14, 14]}>
        <Col xs={24} xl={16}>
          <Card
            title={t("系统状态")}
            extra={<span className="live-dot">{t("服务端实时数据")}</span>}
          >
            <div className="health-list">
              <div>
                <span>{t("用户启用率")}</span>
                <Progress
                  percent={
                    data.users.length
                      ? Math.round((activeUsers / data.users.length) * 100)
                      : 0
                  }
                  strokeColor={colors.primary}
                />
              </div>
              <div>
                <span>{t("角色启用率")}</span>
                <Progress
                  percent={
                    data.roles.length
                      ? Math.round((enabledRoles / data.roles.length) * 100)
                      : 0
                  }
                  strokeColor={colors.deep}
                />
              </div>
              <div className="health-summary">
                <span>{t("当前身份")}</span>
                <strong>{summaryRoleLabel(user) || t("管理员")}</strong>
                <small>
                  {(user?.department &&
                    seedLabel(
                      "departments",
                      user.department.code,
                      user.department.name,
                    )) ||
                    t("未分配部门")}
                </small>
              </div>
            </div>
          </Card>
        </Col>
        <Col xs={24} xl={8}>
          <Card title={t("快捷入口")}>
            <Space direction="vertical" size={8} className="quick-links">
              {[
                [t("用户管理"), "/system/users"],
                [t("角色与权限"), "/system/roles"],
                [t("在线用户"), "/monitor/online"],
                [t("个人安全"), "/account/security"],
              ].map(([label, path]) => (
                <button key={path} onClick={() => navigate(path)}>
                  <span>{label}</span>
                  <ArrowRightOutlined />
                </button>
              ))}
            </Space>
          </Card>
        </Col>
      </Row>
    </div>
  );
}
