import { t, useLanguage, seedLabel, seedDescription } from "@/i18n";
import {
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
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
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tree,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { useMemo, useState } from "react";

import { PageHeader } from "@/components/PageHeader";
import { Permission } from "@/components/Permission";
import { StatusPill } from "@/components/StatusPill";
import { useAuthStore } from "@/stores/auth";
import { useRbacStore } from "@/stores/rbac";
import type { DataScope, PermissionTreeNode, RoleRecord } from "@/types/rbac";
import { formatDateTime } from "@/utils/account";
import { permissionTreeData } from "@/utils/rbac";
import { apiMessage } from "@/utils/request";

export default function RolesPage() {
  const language = useLanguage();
  const scopeNames: Record<DataScope, string> = {
    ALL: t("全部数据"),
    DEPT: t("本部门"),
    DEPT_AND_CHILDREN: t("本部门及下级"),
    SELF: t("仅本人"),
    CUSTOM: t("自定义部门"),
  };

  const {
    data,
    loading,
    loadCoreData,
    saveRole,
    deleteRole,
    updateRolePermissions,
  } = useRbacStore();
  const can = useAuthStore((state) => state.can);
  const [keyword, setKeyword] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<RoleRecord | null>(null);
  const [permissionRole, setPermissionRole] = useState<RoleRecord | null>(null);
  const [checkedKeys, setCheckedKeys] = useState<number[]>([]);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<RoleRecord>();

  const rows = useMemo(
    () =>
      data.roles.filter(
        (item) =>
          !keyword.trim() ||
          `${item.name}${seedLabel("roles", item.code, item.name, language)}${item.code}${item.description}${seedDescription("roles", item.code, item.description, language)}`
            .toLowerCase()
            .includes(keyword.trim().toLowerCase()),
      ),
    [data.roles, keyword, language],
  );
  const treeData = permissionTreeData(
    useMemo(() => {
      const nodes = data.permissionNodes;
      const attach = (parentId: number): PermissionTreeNode[] =>
        nodes
          .filter((node) => node.parentId === parentId)
          .sort((a, b) => a.sort - b.sort)
          .map((node) => ({ ...node, children: attach(node.id) }));
      return attach(0);
    }, [data.permissionNodes]),
  );

  const openEditor = (record?: RoleRecord) => {
    setEditing(record || null);
    form.setFieldsValue(
      record || {
        id: 0,
        name: "",
        code: "",
        level: 10,
        dataScope: "ALL",
        deptIds: [],
        permissionIds: [],
        enabled: true,
        system: false,
        manageable: true,
        assignable: true,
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
      await saveRole({
        ...(editing || values),
        ...values,
        id: editing?.id || 0,
        permissionIds: editing?.permissionIds || [],
        system: editing?.system || false,
        manageable: editing?.manageable ?? true,
        assignable: editing?.assignable ?? true,
        createdAt: editing?.createdAt || "",
      });
      message.success(editing ? t("角色已更新") : t("角色已创建"));
      setDrawerOpen(false);
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setSaving(false);
    }
  };

  const columns: ColumnsType<RoleRecord> = [
    {
      title: t("角色名称"),
      width: 180,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>{seedLabel("roles", row.code, row.name)}</strong>
          <small>{row.code}</small>
        </span>
      ),
    },
    { title: t("级别"), dataIndex: "level", width: 80 },
    {
      title: t("数据范围"),
      dataIndex: "dataScope",
      width: 150,
      render: (value: DataScope) => <Tag>{scopeNames[value]}</Tag>,
    },
    {
      title: t("权限数"),
      dataIndex: "permissionIds",
      width: 95,
      render: (value: number[]) => value.length,
    },
    {
      title: t("状态"),
      dataIndex: "enabled",
      width: 100,
      render: (value: boolean) => <StatusPill active={value} />,
    },
    {
      title: t("说明"),
      dataIndex: "description",
      ellipsis: true,
      render: (value, row) => seedDescription("roles", row.code, value),
    },
    {
      title: t("创建时间"),
      dataIndex: "createdAt",
      width: 155,
      render: formatDateTime,
    },
    {
      title: t("操作"),
      width: 145,
      fixed: "right",
      render: (_, row) => (
        <Space size={2}>
          {can("roles:edit") && row.manageable && (
            <Button
              type="text"
              icon={<EditOutlined />}
              onClick={() => openEditor(row)}
            />
          )}
          {can("roles:edit") && row.manageable && (
            <Button
              type="text"
              icon={<SafetyCertificateOutlined />}
              onClick={() => {
                setPermissionRole(row);
                setCheckedKeys(row.permissionIds);
              }}
            />
          )}
          {can("roles:del") && row.manageable && !row.system && (
            <Popconfirm
              title={t("确定删除该角色？")}
              onConfirm={async () => {
                try {
                  await deleteRole(row.id);
                  message.success(t("角色已删除"));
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
        eyebrow={t("系统 / 角色")}
        title={t("角色管理")}
        description={t("配置角色级别、数据范围与菜单操作权限。")}
        actions={
          <Permission code="roles:add">
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => openEditor()}
            >
              {t("新增角色")}
            </Button>
          </Permission>
        }
      />
      <Card>
        <div className="table-toolbar">
          <Input
            allowClear
            prefix={<SearchOutlined />}
            placeholder={t("搜索角色名称或编码")}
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
          scroll={{ x: 1000 }}
          pagination={{
            pageSize: 12,
            showTotal: (total) => t("共 {0} 条", total),
          }}
        />
      </Card>
      <Drawer
        title={editing ? t("编辑角色") : t("新增角色")}
        width={520}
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
            label={t("角色名称")}
            name="name"
            rules={[{ required: true }]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            label={t("角色编码")}
            name="code"
            rules={[{ required: true }]}
          >
            <Input disabled={Boolean(editing)} />
          </Form.Item>
          <Form.Item
            label={t("角色级别")}
            name="level"
            rules={[{ required: true }]}
          >
            <InputNumber min={1} precision={0} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item label={t("数据范围")} name="dataScope">
            <Select
              options={Object.entries(scopeNames).map(([value, label]) => ({
                value,
                label,
              }))}
            />
          </Form.Item>
          <Form.Item
            noStyle
            shouldUpdate={(before, after) =>
              before.dataScope !== after.dataScope
            }
          >
            {({ getFieldValue }) =>
              getFieldValue("dataScope") === "CUSTOM" ? (
                <Form.Item label={t("授权部门")} name="deptIds">
                  <Select
                    mode="multiple"
                    options={data.departments.map((item) => ({
                      value: item.id,
                      label: seedLabel("departments", item.code, item.name),
                    }))}
                  />
                </Form.Item>
              ) : null
            }
          </Form.Item>
          <Form.Item
            label={t("启用角色")}
            name="enabled"
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>
          <Form.Item label={t("角色说明")} name="description">
            <Input.TextArea rows={4} />
          </Form.Item>
        </Form>
      </Drawer>
      <Modal
        title={t(
          "配置权限 · {0}",
          permissionRole
            ? seedLabel("roles", permissionRole.code, permissionRole.name)
            : "",
        )}
        width={680}
        open={Boolean(permissionRole)}
        onCancel={() => setPermissionRole(null)}
        okText={t("保存权限")}
        confirmLoading={saving}
        onOk={async () => {
          if (!permissionRole) return;
          setSaving(true);
          try {
            await updateRolePermissions(permissionRole.id, checkedKeys);
            message.success(t("角色权限已更新"));
            setPermissionRole(null);
          } catch (error) {
            message.error(apiMessage(error));
          } finally {
            setSaving(false);
          }
        }}
      >
        <div className="permission-tree-toolbar">
          <span>
            {t("已选择")}
            {checkedKeys.length}
            {t("个权限节点")}
          </span>
          <Space>
            <Button
              size="small"
              onClick={() =>
                setCheckedKeys(data.permissionNodes.map((node) => node.id))
              }
            >
              {t("全选")}
            </Button>
            <Button size="small" onClick={() => setCheckedKeys([])}>
              {t("清空")}
            </Button>
          </Space>
        </div>
        <Tree
          checkable
          selectable={false}
          defaultExpandAll
          checkedKeys={checkedKeys}
          treeData={treeData}
          onCheck={(keys) => setCheckedKeys(keys as number[])}
        />
      </Modal>
    </div>
  );
}
