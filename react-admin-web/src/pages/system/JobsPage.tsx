import { t, useLanguage, seedLabel, seedDescription } from "@/i18n";
import {
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import {
  Button,
  Card,
  Drawer,
  Form,
  Input,
  InputNumber,
  message,
  Popconfirm,
  Space,
  Switch,
  Table,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { useMemo, useState } from "react";

import { PageHeader } from "@/components/PageHeader";
import { Permission } from "@/components/Permission";
import { StatusPill } from "@/components/StatusPill";
import { useAuthStore } from "@/stores/auth";
import { useRbacStore } from "@/stores/rbac";
import type { JobRecord } from "@/types/rbac";
import { formatDateTime } from "@/utils/account";
import { apiMessage } from "@/utils/request";

export default function JobsPage() {
  const language = useLanguage();
  const { data, loading, loadCoreData, saveJob, setJobStatus, deleteJob } =
    useRbacStore();
  const can = useAuthStore((state) => state.can);
  const [keyword, setKeyword] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<JobRecord | null>(null);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<JobRecord>();

  const rows = useMemo(
    () =>
      data.jobs.filter(
        (item) =>
          !keyword.trim() ||
          `${item.name}${seedLabel("jobs", item.code, item.name, language)}${item.code}${item.description}${seedDescription("jobs", item.code, item.description, language)}`
            .toLowerCase()
            .includes(keyword.trim().toLowerCase()),
      ),
    [data.jobs, keyword, language],
  );
  const openEditor = (record?: JobRecord) => {
    setEditing(record || null);
    form.setFieldsValue(
      record || {
        id: 0,
        name: "",
        code: "",
        sort: 0,
        enabled: true,
        description: "",
        createdAt: "",
      },
    );
    setDrawerOpen(true);
  };
  const submit = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      await saveJob({
        ...(editing || values),
        ...values,
        id: editing?.id || 0,
        createdAt: editing?.createdAt || "",
      });
      message.success(editing ? t("岗位已更新") : t("岗位已创建"));
      setDrawerOpen(false);
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setSaving(false);
    }
  };

  const columns: ColumnsType<JobRecord> = [
    {
      title: t("岗位名称"),
      dataIndex: "name",
      width: 190,
      render: (value, row) => (
        <span className="cell-stack">
          <strong>{seedLabel("jobs", row.code, value)}</strong>
          <small>{row.code}</small>
        </span>
      ),
    },
    { title: t("排序"), dataIndex: "sort", width: 85 },
    {
      title: t("状态"),
      dataIndex: "enabled",
      width: 100,
      render: (value: boolean, row) =>
        can("job:edit") ? (
          <Switch
            size="small"
            checked={value}
            onChange={async (checked) => {
              try {
                await setJobStatus(row.id, checked);
                message.success(t("岗位状态已更新"));
              } catch (error) {
                message.error(apiMessage(error));
              }
            }}
          />
        ) : (
          <StatusPill active={value} />
        ),
    },
    {
      title: t("岗位说明"),
      dataIndex: "description",
      ellipsis: true,
      render: (value, row) => seedDescription("jobs", row.code, value),
    },
    {
      title: t("创建时间"),
      dataIndex: "createdAt",
      width: 170,
      render: formatDateTime,
    },
    {
      title: t("操作"),
      width: 112,
      fixed: "right",
      render: (_, row) => (
        <Space size={2}>
          {can("job:edit") && (
            <Button
              type="text"
              icon={<EditOutlined />}
              onClick={() => openEditor(row)}
            />
          )}
          {can("job:del") && (
            <Popconfirm
              title={t("确定删除该岗位？")}
              onConfirm={async () => {
                try {
                  await deleteJob(row.id);
                  message.success(t("岗位已删除"));
                } catch (error) {
                  message.error(apiMessage(error));
                }
              }}
            >
              <Button type="text" danger icon={<DeleteOutlined />} />
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("系统 / 岗位")}
        title={t("岗位管理")}
        description={t("维护岗位字典与用户任职信息。")}
        actions={
          <Permission code="job:add">
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => openEditor()}
            >
              {t("新增岗位")}
            </Button>
          </Permission>
        }
      />
      <Card>
        <div className="table-toolbar">
          <Input
            allowClear
            prefix={<SearchOutlined />}
            placeholder={t("搜索岗位名称或编码")}
            value={keyword}
            onChange={(event) => setKeyword(event.target.value)}
            style={{ width: 280 }}
          />
          <Button
            icon={<ReloadOutlined />}
            onClick={() => void loadCoreData(true)}
          >
            {t("刷新")}
          </Button>
        </div>
        <Table
          rowKey="id"
          columns={columns}
          dataSource={rows}
          loading={loading}
          scroll={{ x: 850 }}
          pagination={{
            pageSize: 12,
            showTotal: (total) => t("共 {0} 条", total),
          }}
        />
      </Card>
      <Drawer
        title={editing ? t("编辑岗位") : t("新增岗位")}
        width={500}
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        extra={
          <Space>
            <Button onClick={() => setDrawerOpen(false)}>{t("取消")}</Button>
            <Button
              type="primary"
              loading={saving}
              onClick={() => void submit()}
            >
              {t("保存")}
            </Button>
          </Space>
        }
      >
        <Form form={form} layout="vertical">
          <Form.Item
            label={t("岗位名称")}
            name="name"
            rules={[{ required: true }]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            label={t("岗位编码")}
            name="code"
            rules={[{ required: true }]}
          >
            <Input disabled={Boolean(editing)} />
          </Form.Item>
          <Form.Item label={t("排序")} name="sort">
            <InputNumber min={0} precision={0} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label={t("启用岗位")}
            name="enabled"
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>
          <Form.Item label={t("岗位说明")} name="description">
            <Input.TextArea rows={4} />
          </Form.Item>
        </Form>
      </Drawer>
    </div>
  );
}
