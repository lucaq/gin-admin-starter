import {
  t,
  useLanguage,
  seedLabel,
  summaryRoleLabel,
  enumLabel,
  getLanguage,
} from "@/i18n";
import {
  HistoryOutlined,
  KeyOutlined,
  LogoutOutlined,
  SafetyCertificateOutlined,
  UserOutlined,
} from "@ant-design/icons";
import {
  Alert,
  Avatar,
  Button,
  Card,
  Col,
  Form,
  Input,
  List,
  message,
  Modal,
  Row,
  Segmented,
  Select,
  Space,
  Statistic,
  Tag,
} from "antd";
import { useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";

import * as adminApi from "@/api/admin";
import { PageHeader } from "@/components/PageHeader";
import { useDictionary } from "@/hooks/useDictionary";
import { useAuthStore } from "@/stores/auth";
import type {
  AccountSessionRecord,
  LoginLogRecord,
  SecuritySummary,
  UserProfileInput,
} from "@/types/account";
import { formatDateTime, getInitials } from "@/utils/account";
import { apiMessage } from "@/utils/request";

export default function AccountPage() {
  useLanguage();
  const sections = [
    { value: "profile", label: t("个人资料"), icon: <UserOutlined /> },
    { value: "password", label: t("修改密码"), icon: <KeyOutlined /> },
    {
      value: "security",
      label: t("安全设置"),
      icon: <SafetyCertificateOutlined />,
    },
    { value: "sessions", label: t("登录设备"), icon: <LogoutOutlined /> },
    { value: "logs", label: t("登录日志"), icon: <HistoryOutlined /> },
  ];

  const { section = "profile" } = useParams();
  const navigate = useNavigate();
  const { user, updateOwnProfile, changeOwnPassword } = useAuthStore();
  const [profileForm] = Form.useForm<UserProfileInput>();
  const [passwordForm] = Form.useForm<{
    currentPassword: string;
    newPassword: string;
    confirm: string;
  }>();
  const [summary, setSummary] = useState<SecuritySummary | null>(null);
  const [sessions, setSessions] = useState<AccountSessionRecord[]>([]);
  const [logs, setLogs] = useState<LoginLogRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const genderDictionary = useDictionary(
    "sys_user_gender",
    section === "profile" && !user?.mustChangePassword,
  );

  useEffect(() => {
    profileForm.setFieldsValue({
      nickname: user?.nickname || "",
      gender: user?.gender || "未设置",
      phone: user?.phone || "",
      email: user?.email || "",
      avatar: user?.avatar || "",
    });
  }, [profileForm, user]);

  useEffect(() => {
    if (section === "security") {
      void adminApi
        .securitySummary()
        .then(setSummary)
        .catch((error) => message.error(apiMessage(error)));
    }
    if (section === "sessions") {
      void adminApi
        .ownSessions()
        .then(setSessions)
        .catch((error) => message.error(apiMessage(error)));
    }
    if (section === "logs") {
      void adminApi
        .ownLoginLogs()
        .then(setLogs)
        .catch((error) => message.error(apiMessage(error)));
    }
  }, [section]);

  const saveProfile = async (values: UserProfileInput) => {
    setLoading(true);
    try {
      await updateOwnProfile(values);
      message.success(t("个人资料已更新"));
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setLoading(false);
    }
  };

  const savePassword = async (values: {
    currentPassword: string;
    newPassword: string;
  }) => {
    setLoading(true);
    try {
      await changeOwnPassword(values.currentPassword, values.newPassword);
      message.success(t("密码已修改，请重新登录"));
      navigate("/login", { replace: true });
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setLoading(false);
    }
  };

  const revoke = (session: AccountSessionRecord) => {
    Modal.confirm({
      title: t("退出该登录设备？"),
      content: `${session.device} · ${session.ip}`,
      okText: t("确认退出"),
      okButtonProps: { danger: true },
      onOk: async () => {
        await adminApi.revokeOwnSession(session.id);
        setSessions((items) => items.filter((item) => item.id !== session.id));
        message.success(t("设备会话已退出"));
      },
    });
  };

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("账号")}
        title={t("个人中心")}
        description={t("维护资料、密码与当前账号的安全会话。")}
      />
      <Segmented
        className="account-tabs"
        block
        value={section}
        options={sections}
        onChange={(value) => navigate(`/account/${value}`)}
      />

      {section === "profile" && (
        <Row gutter={[14, 14]}>
          <Col xs={24} lg={8}>
            <Card className="profile-card">
              <Avatar size={82} src={user?.avatar || undefined}>
                {getInitials(user?.nickname)}
              </Avatar>
              <h2>{user?.nickname}</h2>
              <p>@{user?.username}</p>
              <Tag color="green">{summaryRoleLabel(user) || t("管理员")}</Tag>
              <div className="profile-meta">
                <span>{t("所属部门")}</span>
                <strong>
                  {(user?.department &&
                    seedLabel(
                      "departments",
                      user.department.code,
                      user.department.name,
                    )) ||
                    "—"}
                </strong>
              </div>
              <div className="profile-meta">
                <span>{t("岗位")}</span>
                <strong>
                  {user?.jobs
                    .map((item) => seedLabel("jobs", item.code, item.name))
                    .join(getLanguage() === "en" ? ", " : "、") || "—"}
                </strong>
              </div>
            </Card>
          </Col>
          <Col xs={24} lg={16}>
            <Card title={t("基本资料")}>
              <Form<UserProfileInput>
                form={profileForm}
                layout="vertical"
                onFinish={(values) => void saveProfile(values)}
              >
                <Row gutter={14}>
                  <Col xs={24} sm={12}>
                    <Form.Item
                      label={t("显示名称")}
                      name="nickname"
                      rules={[{ required: true }]}
                    >
                      <Input />
                    </Form.Item>
                  </Col>
                  <Col xs={24} sm={12}>
                    <Form.Item label={t("性别")} name="gender">
                      <Select
                        loading={genderDictionary.loading}
                        options={genderDictionary.options}
                      />
                    </Form.Item>
                  </Col>
                  <Col xs={24} sm={12}>
                    <Form.Item label={t("手机号码")} name="phone">
                      <Input />
                    </Form.Item>
                  </Col>
                  <Col xs={24} sm={12}>
                    <Form.Item
                      label={t("邮箱地址")}
                      name="email"
                      rules={[{ type: "email" }]}
                    >
                      <Input />
                    </Form.Item>
                  </Col>
                  <Col span={24}>
                    <Form.Item label={t("头像地址")} name="avatar">
                      <Input placeholder="https://..." />
                    </Form.Item>
                  </Col>
                </Row>
                <Button type="primary" htmlType="submit" loading={loading}>
                  {t("保存资料")}
                </Button>
              </Form>
            </Card>
          </Col>
        </Row>
      )}

      {section === "password" && (
        <Card title={t("修改登录密码")} className="narrow-card">
          {user?.mustChangePassword && (
            <Alert
              type="warning"
              showIcon
              title={t("首次登录必须修改密码后才能继续使用系统")}
              className="form-alert"
            />
          )}
          <Form
            form={passwordForm}
            layout="vertical"
            onFinish={(values) => void savePassword(values)}
          >
            <Form.Item
              label={t("当前密码")}
              name="currentPassword"
              rules={[{ required: true }]}
            >
              <Input.Password />
            </Form.Item>
            <Form.Item
              label={t("新密码")}
              name="newPassword"
              rules={[
                { required: true },
                {
                  min: Number(
                    import.meta.env.VITE_AUTH_PASSWORD_MIN_LENGTH ?? 10,
                  ),
                  message: t("密码长度不足"),
                },
                {
                  validator: (_, value: string | undefined) =>
                    !value || new TextEncoder().encode(value).length <= 72
                      ? Promise.resolve()
                      : Promise.reject(
                          new Error(t("新密码不能超过 72 个 UTF-8 字节")),
                        ),
                },
              ]}
            >
              <Input.Password />
            </Form.Item>
            <Form.Item
              label={t("确认新密码")}
              name="confirm"
              dependencies={["newPassword"]}
              rules={[
                { required: true },
                ({ getFieldValue }) => ({
                  validator(_, value) {
                    return !value || getFieldValue("newPassword") === value
                      ? Promise.resolve()
                      : Promise.reject(new Error(t("两次输入的密码不一致")));
                  },
                }),
              ]}
            >
              <Input.Password />
            </Form.Item>
            <Button type="primary" htmlType="submit" loading={loading}>
              {t("确认修改")}
            </Button>
          </Form>
        </Card>
      )}

      {section === "security" && (
        <Row gutter={[14, 14]}>
          <Col xs={24} md={8}>
            <Card>
              <Statistic
                title={t("活跃会话")}
                value={summary?.activeSessions ?? 0}
                suffix={t("个")}
              />
            </Card>
          </Col>
          <Col xs={24} md={16}>
            <Card title={t("密码安全")}>
              <p>
                {t("上次修改：")}
                {formatDateTime(summary?.passwordChangedAt || undefined)}
              </p>
              <p>
                {t("强制修改：")}
                {summary?.mustChangePassword ? t("是") : t("否")}
              </p>
              <Button onClick={() => navigate("/account/password")}>
                {t("修改密码")}
              </Button>
            </Card>
          </Col>
        </Row>
      )}

      {section === "sessions" && (
        <Card title={t("登录设备")}>
          <List
            dataSource={sessions}
            locale={{ emptyText: t("暂无活跃会话") }}
            renderItem={(item) => (
              <List.Item
                actions={
                  item.current
                    ? [
                        <Tag color="green" key="current">
                          {t("当前设备")}
                        </Tag>,
                      ]
                    : [
                        <Button
                          danger
                          type="link"
                          key="revoke"
                          onClick={() => revoke(item)}
                        >
                          {t("退出设备")}
                        </Button>,
                      ]
                }
              >
                <List.Item.Meta
                  title={item.device || t("未知设备")}
                  description={t(
                    "{0} · {1} · 最后活跃 {2}",
                    item.ip,
                    item.location || t("未知位置"),
                    formatDateTime(item.lastActiveAt),
                  )}
                />
              </List.Item>
            )}
          />
        </Card>
      )}

      {section === "logs" && (
        <Card title={t("登录日志")}>
          <List
            dataSource={logs}
            locale={{ emptyText: t("暂无登录日志") }}
            renderItem={(item) => (
              <List.Item
                extra={
                  <Tag color={item.status === "success" ? "green" : "red"}>
                    {item.status === "success" ? t("成功") : t("失败")}
                  </Tag>
                }
              >
                <List.Item.Meta
                  title={t("{0} · {1}", item.ip, item.device || t("未知设备"))}
                  description={t(
                    "{0} · {1}{2}",
                    item.location || t("未知位置"),
                    formatDateTime(item.loginAt),
                    item.message
                      ? ` · ${enumLabel("loginMessages", item.message)}`
                      : "",
                  )}
                />
              </List.Item>
            )}
          />
        </Card>
      )}

      {!sections.some((item) => item.value === section) && (
        <Card>
          <Space>
            {t("未知的个人中心页面。")}
            <Button onClick={() => navigate("/account/profile")}>
              {t("返回个人资料")}
            </Button>
          </Space>
        </Card>
      )}
    </div>
  );
}
