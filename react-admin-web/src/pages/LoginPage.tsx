import { t, useLanguage } from "@/i18n";
import {
  LockOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  UserOutlined,
} from "@ant-design/icons";
import { Alert, Button, Checkbox, Form, Input, message } from "antd";
import { useCallback, useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";

import * as adminApi from "@/api/admin";
import type { CaptchaChallenge } from "@/api/admin";
import { BrandLogo } from "@/components/BrandLogo";
import { useAuthStore } from "@/stores/auth";
import { appConfig, localizedAppDescription } from "@/config/app";
import { LanguageSwitch } from "@/components/LanguageSwitch";
import { PaletteSwitch } from "@/components/PaletteSwitch";
import { apiMessage } from "@/utils/request";

interface LoginValues {
  username: string;
  password: string;
  captchaAnswer: string;
  remember: boolean;
}

export default function LoginPage() {
  const language = useLanguage();
  useEffect(() => {
    document.title = t("登录管理后台") + " - " + appConfig.name;
  }, [language]);
  const navigate = useNavigate();
  const location = useLocation();
  const { login, restore, token, restored } = useAuthStore();
  const [submitting, setSubmitting] = useState(false);
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const [challenge, setChallenge] = useState<CaptchaChallenge | null>(null);
  const [form] = Form.useForm<LoginValues>();

  const loadCaptcha = useCallback(
    async (showError = true) => {
      setCaptchaLoading(true);
      setChallenge(null);
      form.setFieldValue("captchaAnswer", "");
      try {
        const next = await adminApi.captcha();
        setChallenge(next);
        return next;
      } catch (error) {
        if (showError)
          message.error(apiMessage(error, t("验证码加载失败，请重试")));
        return null;
      } finally {
        setCaptchaLoading(false);
      }
    },
    [form],
  );

  useEffect(() => {
    void restore();
  }, [restore]);

  useEffect(() => {
    const timer = window.setTimeout(() => void loadCaptcha(), 0);
    return () => window.clearTimeout(timer);
  }, [loadCaptcha]);

  useEffect(() => {
    if (!restored || !token) return;
    const from = (location.state as { from?: { pathname?: string } } | null)
      ?.from?.pathname;
    navigate(from || "/dashboard", { replace: true });
  }, [location.state, navigate, restored, token]);

  const submit = async (values: LoginValues) => {
    if (!challenge) {
      message.error(t("请先加载验证码"));
      void loadCaptcha();
      return;
    }
    setSubmitting(true);
    try {
      await login(
        values.username.trim(),
        values.password,
        values.remember,
        challenge.captchaId,
        values.captchaAnswer,
      );
      const mustChange = useAuthStore.getState().user?.mustChangePassword;
      navigate(mustChange ? "/account/password" : "/dashboard", {
        replace: true,
      });
      message.success(t("欢迎回来"));
    } catch (error) {
      await loadCaptcha(false);
      message.error(apiMessage(error, t("用户名、密码或验证码不正确")));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <main className="login-page">
      <section className="login-story">
        <div className="login-story-inner">
          <div className="login-brand">
            <BrandLogo large />
            <span>
              <strong>{appConfig.shortName}</strong>
              <small>{t("React 管理控制台")}</small>
            </span>
          </div>
          <div className="login-pitch">
            <span className="login-kicker">{t("真实 API · 权限 · 审计")}</span>
            <h1>
              {t("把管理工作，")}
              <br />
              {t("做得更清楚一点。")}
            </h1>
            <p>{localizedAppDescription()}</p>
          </div>
          <div className="login-proof">
            <span>
              <SafetyCertificateOutlined />
              {t("动态权限")}
            </span>
            <span>
              <SafetyCertificateOutlined />
              {t("安全续签")}
            </span>
            <span>
              <SafetyCertificateOutlined />
              {t("操作审计")}
            </span>
          </div>
        </div>
      </section>

      <section className="login-panel">
        <div className="login-card">
          <div
            style={{
              display: "flex",
              justifyContent: "flex-end",
              gap: 8,
              marginBottom: 16,
            }}
          >
            <PaletteSwitch />
            <LanguageSwitch />
          </div>
          <div className="login-mobile-brand">
            <BrandLogo large />
            <strong>{appConfig.shortName}</strong>
          </div>
          <div className="login-card-heading">
            <span>{t("管理后台")}</span>
            <h2>{t("登录管理后台")}</h2>
            <p>{t("请输入由管理员分配的账号和密码")}</p>
          </div>
          <Alert
            className="login-alert"
            type="info"
            showIcon
            title={t("当前版本仅连接真实后端服务")}
          />
          <Form<LoginValues>
            form={form}
            layout="vertical"
            initialValues={{ remember: true }}
            onFinish={(values) => void submit(values)}
            requiredMark={false}
          >
            <Form.Item
              label={t("用户名")}
              name="username"
              rules={[{ required: true, message: t("请输入用户名") }]}
            >
              <Input
                prefix={<UserOutlined />}
                placeholder={t("请输入用户名")}
                autoComplete="username"
                size="large"
              />
            </Form.Item>
            <Form.Item
              label={t("密码")}
              name="password"
              rules={[{ required: true, message: t("请输入密码") }]}
            >
              <Input.Password
                prefix={<LockOutlined />}
                placeholder={t("请输入密码")}
                autoComplete="current-password"
                size="large"
              />
            </Form.Item>
            <Form.Item label={t("验证码")} required>
              <div className="captcha-control">
                <Form.Item
                  name="captchaAnswer"
                  noStyle
                  rules={[
                    { required: true, message: t("请输入计算结果") },
                    {
                      pattern: /^\d{1,3}$/,
                      message: t("请输入 0–81 的数字结果"),
                    },
                  ]}
                >
                  <Input
                    prefix={<SafetyCertificateOutlined />}
                    placeholder={t("计算结果")}
                    autoComplete="off"
                    inputMode="numeric"
                    maxLength={3}
                    size="large"
                  />
                </Form.Item>
                <button
                  type="button"
                  className="captcha-image-button"
                  disabled={captchaLoading}
                  onClick={() => void loadCaptcha()}
                  title={t("点击刷新验证码")}
                >
                  {challenge ? (
                    <img
                      src={challenge.image}
                      alt={t("算术验证码，点击刷新")}
                    />
                  ) : (
                    <span>
                      <ReloadOutlined spin={captchaLoading} />
                      {captchaLoading ? t("加载中") : t("重新加载")}
                    </span>
                  )}
                </button>
              </div>
            </Form.Item>
            <Form.Item
              name="remember"
              valuePropName="checked"
              className="login-remember"
            >
              <Checkbox>{t("保持登录状态")}</Checkbox>
            </Form.Item>
            <Button
              type="primary"
              htmlType="submit"
              size="large"
              block
              loading={submitting}
              disabled={!challenge || captchaLoading}
            >
              {t("登录系统")}
            </Button>
          </Form>
          <p className="login-footnote">{appConfig.copyright}</p>
        </div>
      </section>
    </main>
  );
}
