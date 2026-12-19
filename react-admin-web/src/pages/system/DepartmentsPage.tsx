import { t, useLanguage, seedLabel } from "@/i18n";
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
  Select,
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
import type { DepartmentRecord } from "@/types/rbac";
import { formatDateTime } from "@/utils/account";
import { buildTree, flattenTree } from "@/utils/rbac";
import { apiMessage } from "@/utils/request";

export default function DepartmentsPage() {
  const language = useLanguage();
  const { data, loading, loadCoreData, saveDepartment, deleteDepartment } =
    useRbacStore();
  const can = useAuthStore((state) => state.can);
  const [keyword, setKeyword] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<DepartmentRecord | null>(null);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<DepartmentRecord>();

  const rows = useMemo(() => {
    const query = keyword.trim().toLowerCase();
    if (!query) return buildTree(data.departments);
    const matched = data.departments.filter((item) =>
      `${item.name}${seedLabel("departments", item.code, item.name, language)}${item.code}`
        .toLowerCase()
        .includes(query),
    );
    const ids = new Set(matched.map((item) => item.id));
    matched.forEach((item) => {
      let parentId = item.parentId;
      while (parentId) {
        ids.add(parentId);
        parentId =
          data.departments.find((node) => node.id === parentId)?.parentId || 0;
      }
    });
    return buildTree(data.departments.filter((item) => ids.has(item.id)));
  }, [data.departments, keyword, language]);

  const openEditor = (record?: DepartmentRecord, parentId = 0) => {
    setEditing(record || null);
    form.setFieldsValue(
      record || {
        id: 0,
        parentId,
        code: "",
        name: "",
        sort: 0,
        enabled: true,
        manageable: true,
        canCreateChild: true,
        createdAt: "",
      },
    );
    setDrawerOpen(true);
  };
  const submit = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      await saveDepartment({
        ...(editing || values),
        ...values,
        id: editing?.id || 0,
        manageable: editing?.manageable ?? true,
        canCreateChild: editing?.canCreateChild ?? true,
        createdAt: editing?.createdAt || "",
      });
      message.success(editing ? t("部门已更新") : t("部门已创建"));
      setDrawerOpen(false);
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setSaving(false);
    }
  };

  const columns: ColumnsType<DepartmentRecord> = [
    {
      title: t("部门名称"),
      dataIndex: "name",
      width: 260,
      fixed: "left",
      render: (value, row) => (
        <span className="cell-stack">
          <strong>{seedLabel("departments", row.code, value)}</strong>
          <small>{row.code}</small>
        </span>
      ),
    },
    { title: t("排序"), dataIndex: "sort", width: 90 },
    {
      title: t("状态"),
      dataIndex: "enabled",
      width: 100,
      render: (value: boolean) => <StatusPill active={value} />,
    },
    {
      title: t("创建时间"),
      dataIndex: "createdAt",
      width: 180,
      render: formatDateTime,
    },
    {
      title: t("操作"),
      width: 150,
      fixed: "right",
      render: (_, row) => (
        <Space size={2}>
          {can("dept:add") && row.canCreateChild && (
            <Button
              type="text"
              icon={<PlusOutlined />}
              onClick={() => openEditor(undefined, row.id)}
            />
          )}
          {can("dept:edit") && row.manageable && (
            <Button
              type="text"
              icon={<EditOutlined />}
              onClick={() => openEditor(row)}
            />
          )}
          {can("dept:del") && row.manageable && (
            <Popconfirm
              title={t("确定删除该部门？")}
              onConfirm={async () => {
                try {
                  await deleteDepartment(row.id);
                  message.success(t("部门已删除"));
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
  const parentOptions = [
    { value: 0, label: t("顶级部门") },
    ...flattenTree(buildTree(data.departments))
      .filter((item) => item.id !== editing?.id && item.canCreateChild)
      .map((item) => ({
        value: item.id,
        label: seedLabel("departments", item.code, item.name),
      })),
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("系统 / 部门")}
        title={t("部门管理")}
        description={t("维护组织架构与用户的数据归属。")}
        actions={
          <Permission code="dept:add">
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => openEditor()}
            >
              {t("新增部门")}
            </Button>
          </Permission>
        }
      />
      <Card>
        <div className="table-toolbar">
          <Input
            allowClear
            prefix={<SearchOutlined />}
            placeholder={t("搜索部门名称或编码")}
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
          pagination={false}
          defaultExpandAllRows
          scroll={{ x: 800 }}
        />
      </Card>
      <Drawer
        title={editing ? t("编辑部门") : t("新增部门")}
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
          <Form.Item label={t("上级部门")} name="parentId">
            <Select
              showSearch
              optionFilterProp="label"
              options={parentOptions}
            />
          </Form.Item>
          <Form.Item
            label={t("部门名称")}
            name="name"
            rules={[{ required: true }]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            label={t("部门编码")}
            name="code"
            rules={[{ required: true }]}
          >
            <Input />
          </Form.Item>
          <Form.Item label={t("排序")} name="sort">
            <InputNumber min={0} precision={0} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label={t("启用部门")}
            name="enabled"
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>
        </Form>
      </Drawer>
    </div>
  );
}
