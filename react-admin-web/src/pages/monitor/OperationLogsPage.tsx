import { t, useLanguage, enumLabel } from "@/i18n";
import { EyeOutlined, ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import {
  Button,
  Card,
  DatePicker,
  Descriptions,
  Drawer,
  Input,
  message,
  Select,
  Space,
  Table,
  Tag,
} from "antd";
import type { ColumnsType, TablePaginationConfig } from "antd/es/table";
import { type Dayjs } from "dayjs";
import { useCallback, useEffect, useState } from "react";

import * as adminApi from "@/api/admin";
import { PageHeader } from "@/components/PageHeader";
import { formatDateTime } from "@/utils/account";
import { apiMessage } from "@/utils/request";

export default function OperationLogsPage() {
  useLanguage();
  const [keyword, setKeyword] = useState("");
  const [result, setResult] = useState<string>();
  const [dates, setDates] = useState<[Dayjs | null, Dayjs | null] | null>(null);
  const [filters, setFilters] = useState<{
    keyword: string;
    result?: string;
    dates: [Dayjs | null, Dayjs | null] | null;
  }>({ keyword: "", dates: null });
  const [rows, setRows] = useState<adminApi.OperationLogRecord[]>([]);
  const [selected, setSelected] = useState<adminApi.OperationLogRecord | null>(
    null,
  );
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
        const data = await adminApi.operationLogs({
          keyword: filters.keyword,
          result: filters.result,
          from: filters.dates?.[0]?.startOf("day").toISOString(),
          to: filters.dates?.[1]?.endOf("day").toISOString(),
          page,
          pageSize,
        });
        setRows(data.items);
        setPagination({
          current: data.page,
          pageSize: data.pageSize,
          total: data.total,
        });
      } catch (error) {
        message.error(apiMessage(error));
      } finally {
        setLoading(false);
      }
    },
    [filters],
  );

  useEffect(() => {
    const task = window.setTimeout(() => void load(1), 0);
    return () => window.clearTimeout(task);
  }, [load]);

  const columns: ColumnsType<adminApi.OperationLogRecord> = [
    {
      title: t("时间"),
      dataIndex: "createdAt",
      width: 160,
      render: formatDateTime,
    },
    {
      title: t("操作人"),
      dataIndex: "operatorName",
      width: 130,
      render: (value) => value || t("系统"),
    },
    {
      title: t("动作"),
      dataIndex: "action",
      width: 140,
      render: (value) => enumLabel("auditActions", value),
    },
    {
      title: t("资源"),
      width: 170,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>
            {enumLabel("auditResources", row.resourceType) || "—"}
          </strong>
          <small>{row.resourceId || "—"}</small>
        </span>
      ),
    },
    {
      title: t("请求"),
      width: 245,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>
            <Tag>{row.method}</Tag>
            {row.route}
          </strong>
          <small>{row.ipAddress}</small>
        </span>
      ),
    },
    {
      title: t("结果"),
      dataIndex: "result",
      width: 100,
      render: (value) => (
        <Tag color={value === "SUCCESS" ? "green" : "red"}>
          {value === "SUCCESS" ? t("成功") : t("失败")}
        </Tag>
      ),
    },
    { title: t("原因"), dataIndex: "reason", ellipsis: true },
    {
      title: t("详情"),
      width: 75,
      fixed: "right",
      render: (_, row) => (
        <Button
          type="text"
          icon={<EyeOutlined />}
          onClick={() => setSelected(row)}
        />
      ),
    },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("监控 / 审计")}
        title={t("操作日志")}
        description={t("查看后台关键变更记录、请求结果与前后数据快照。")}
      />
      <Card>
        <div className="table-toolbar">
          <Space wrap>
            <Input
              allowClear
              prefix={<SearchOutlined />}
              placeholder={t("操作人、动作、资源或路由")}
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
              onPressEnter={() =>
                setFilters({ keyword: keyword.trim(), result, dates })
              }
              style={{ width: 280 }}
            />
            <Select
              allowClear
              placeholder={t("全部结果")}
              value={result}
              onChange={setResult}
              style={{ width: 120 }}
              options={[
                { value: "SUCCESS", label: t("成功") },
                { value: "FAILED", label: t("失败") },
              ]}
            />
            <DatePicker.RangePicker
              value={dates}
              onChange={(value) => setDates(value)}
            />
            <Button
              type="primary"
              onClick={() =>
                setFilters({ keyword: keyword.trim(), result, dates })
              }
            >
              {t("查询")}
            </Button>
          </Space>
          <Button
            icon={<ReloadOutlined />}
            onClick={() => void load(pagination.current)}
          >
            {t("刷新")}
          </Button>
        </div>
        <Table
          rowKey="id"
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
      <Drawer
        title={t("操作日志详情")}
        width={680}
        open={Boolean(selected)}
        onClose={() => setSelected(null)}
      >
        <Descriptions
          column={1}
          bordered
          size="small"
          items={
            selected
              ? [
                  {
                    key: "request",
                    label: t("请求 ID"),
                    children: selected.requestId,
                  },
                  {
                    key: "operator",
                    label: t("操作人"),
                    children: selected.operatorName || t("系统"),
                  },
                  {
                    key: "action",
                    label: t("动作"),
                    children: enumLabel("auditActions", selected.action),
                  },
                  {
                    key: "route",
                    label: t("请求"),
                    children: `${selected.method} ${selected.route}`,
                  },
                  {
                    key: "resource",
                    label: t("资源"),
                    children: `${enumLabel("auditResources", selected.resourceType)} / ${selected.resourceId}`,
                  },
                  { key: "ip", label: "IP", children: selected.ipAddress },
                  {
                    key: "result",
                    label: t("结果"),
                    children: enumLabel("auditResult", selected.result),
                  },
                  {
                    key: "reason",
                    label: t("原因"),
                    children: selected.reason || "—",
                  },
                  {
                    key: "before",
                    label: t("变更前"),
                    children: (
                      <pre className="json-view">
                        {JSON.stringify(selected.before ?? null, null, 2)}
                      </pre>
                    ),
                  },
                  {
                    key: "after",
                    label: t("变更后"),
                    children: (
                      <pre className="json-view">
                        {JSON.stringify(selected.after ?? null, null, 2)}
                      </pre>
                    ),
                  },
                ]
              : []
          }
        />
      </Drawer>
    </div>
  );
}
