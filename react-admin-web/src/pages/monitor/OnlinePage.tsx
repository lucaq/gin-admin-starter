import { t, useLanguage, seedLabel } from "@/i18n";
import {
  DeleteOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import {
  Button,
  Card,
  Input,
  message,
  Popconfirm,
  Space,
  Table,
  Tag,
} from "antd";
import type { ColumnsType, TablePaginationConfig } from "antd/es/table";
import { useCallback, useEffect, useState } from "react";

import * as adminApi from "@/api/admin";
import { PageHeader } from "@/components/PageHeader";
import { useAuthStore } from "@/stores/auth";
import { formatDateTime } from "@/utils/account";
import { apiMessage } from "@/utils/request";

export default function OnlinePage() {
  useLanguage();
  const can = useAuthStore((state) => state.can);
  const [keyword, setKeyword] = useState("");
  const [query, setQuery] = useState("");
  const [rows, setRows] = useState<adminApi.OnlineSessionRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [pagination, setPagination] = useState({
    current: 1,
    pageSize: 20,
    total: 0,
  });

  const load = useCallback(
    async (page = 1, pageSize = 20) => {
      setLoading(true);
      try {
        const result = await adminApi.onlineSessions({
          keyword: query,
          page,
          pageSize,
        });
        setRows(result.items);
        setPagination({
          current: result.page,
          pageSize: result.pageSize,
          total: result.total,
        });
      } catch (error) {
        message.error(apiMessage(error));
      } finally {
        setLoading(false);
      }
    },
    [query],
  );

  useEffect(() => {
    const task = window.setTimeout(() => void load(1), 0);
    return () => window.clearTimeout(task);
  }, [load]);

  const columns: ColumnsType<adminApi.OnlineSessionRecord> = [
    {
      title: t("用户"),
      width: 170,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>{row.nickname || row.username}</strong>
          <small>@{row.username}</small>
        </span>
      ),
    },
    {
      title: t("部门"),
      dataIndex: "department",
      width: 150,
      render: (value, row) =>
        seedLabel("departments", row.department_code, value) || "—",
    },
    {
      title: t("IP / 地址"),
      width: 210,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>{row.ipAddress || row.ip}</strong>
          <small>{row.address || "—"}</small>
        </span>
      ),
    },
    {
      title: t("设备"),
      width: 200,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>{row.browser || t("未知浏览器")}</strong>
          <small>{row.device || row.userAgent || t("未知设备")}</small>
        </span>
      ),
    },
    {
      title: t("登录时间"),
      dataIndex: "loginAt",
      width: 160,
      render: formatDateTime,
    },
    {
      title: t("最后活跃"),
      dataIndex: "lastActiveAt",
      width: 160,
      render: formatDateTime,
    },
    {
      title: t("状态"),
      width: 100,
      render: (_, row) =>
        row.currentSession ? (
          <Tag color="green">{t("当前会话")}</Tag>
        ) : (
          <Tag>{t("在线")}</Tag>
        ),
    },
    {
      title: t("操作"),
      width: 82,
      fixed: "right",
      render: (_, row) =>
        can("online:kick") && !row.currentSession ? (
          <Popconfirm
            title={t("强制退出该用户？")}
            onConfirm={async () => {
              try {
                await adminApi.forceLogout(row.id || row.key);
                message.success(t("会话已强制退出"));
                void load();
              } catch (error) {
                message.error(apiMessage(error));
              }
            }}
          >
            <Button type="text" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        ) : (
          "—"
        ),
    },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("监控 / 在线")}
        title={t("在线用户")}
        description={t("查看当前活跃会话，并可强制退出异常登录。")}
      />
      <Card>
        <div className="table-toolbar">
          <Space>
            <Input
              allowClear
              prefix={<SearchOutlined />}
              placeholder={t("搜索用户名、IP 或设备")}
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
              onPressEnter={() => setQuery(keyword.trim())}
              style={{ width: 300 }}
            />
            <Button type="primary" onClick={() => setQuery(keyword.trim())}>
              {t("查询")}
            </Button>
          </Space>
          <Button icon={<ReloadOutlined />} onClick={() => void load()}>
            {t("刷新")}
          </Button>
        </div>
        <Table
          rowKey={(row) => row.id || row.key}
          columns={columns}
          dataSource={rows}
          loading={loading}
          scroll={{ x: 1250 }}
          pagination={{
            ...pagination,
            showSizeChanger: true,
            showTotal: (total) => t("共 {0} 条", total),
          }}
          onChange={(page: TablePaginationConfig) =>
            void load(page.current, page.pageSize)
          }
        />
      </Card>
    </div>
  );
}
