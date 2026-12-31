import { t, useLanguage, permissionTitle } from "@/i18n";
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
  Radio,
  Select,
  Space,
  Switch,
  Table,
  Tag,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { useMemo, useState } from "react";

import { PageHeader } from "@/components/PageHeader";
import { Permission } from "@/components/Permission";
import { StatusPill } from "@/components/StatusPill";
import { useAuthStore } from "@/stores/auth";
import { useRbacStore } from "@/stores/rbac";
import type { PermissionNode, PermissionNodeType } from "@/types/rbac";
import { buildTree, flattenTree } from "@/utils/rbac";
import { apiMessage } from "@/utils/request";

const componentOptions = [
  "ParentView",
  "DashboardView",
  "RoleView",
  "UserView",
  "MenuView",
  "DepartmentView",
  "JobView",
  "TaskCenterView",
  "DictionaryView",
  "OnlineView",
  "OperationLogView",
];

const protectedNames = new Set([
  "Dashboard",
  "System",
  "SystemUsers",
  "SystemRoles",
  "SystemMenus",
  "SystemDepartments",
  "SystemJobs",
  "SystemDictionaries",
  "Monitor",
  "OnlineUsers",
  "OperationLogs",
  "Tasks",
  "TasksOverview",
  "TasksAsync",
  "TasksSchedules",
  "TasksExecutions",
  "TasksEvents",
  "TasksWorkers",
  "TasksSettings",
]);
const protectedPermissions = new Set([
  "user:list",
  "user:add",
  "user:edit",
  "user:del",
  "user:reset",
  "roles:list",
  "roles:add",
  "roles:edit",
  "roles:del",
  "menu:list",
  "menu:add",
  "menu:edit",
  "menu:del",
  "dept:list",
  "dept:add",
  "dept:edit",
  "dept:del",
  "job:list",
  "job:add",
  "job:edit",
  "job:del",
  "dict:list",
  "dict:add",
  "dict:edit",
  "dict:del",
  "online:kick",
  "log:list",
  "task:overview",
  "task:list",
  "task:detail",
  "task:retry",
  "task:cancel",
  "task:reconcile",
  "task:action:list",
  "task:schedule:list",
  "task:schedule:status",
  "task:schedule:trigger",
  "task:execution:list",
  "task:event:list",
  "task:event:redeliver",
  "task:worker:list",
  "task:limit:list",
  "task:limit:edit",
]);

const isProtected = (node: PermissionNode) =>
  protectedNames.has(node.name || "") ||
  protectedPermissions.has(node.permission || "");

export default function MenusPage() {
  const language = useLanguage();
  const typeNames: Record<PermissionNodeType, string> = {
    directory: t("目录"),
    menu: t("菜单"),
    action: t("按钮"),
  };

  const {
    data,
    loading,
    loadCoreData,
    savePermissionNode,
    deletePermissionNode,
  } = useRbacStore();
  const can = useAuthStore((state) => state.can);
  const [keyword, setKeyword] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<PermissionNode | null>(null);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<PermissionNode>();

  const treeRows = useMemo(() => {
    const query = keyword.trim().toLowerCase();
    const matched = query
      ? data.permissionNodes.filter((node) =>
          `${node.title}${permissionTitle(node, language)}${node.name || ""}${node.path || ""}${node.permission || ""}`
            .toLowerCase()
            .includes(query),
        )
      : data.permissionNodes;
    if (!query) return buildTree(matched);
    const ids = new Set<number>();
    matched.forEach((node) => {
      ids.add(node.id);
      let parentId = node.parentId;
      while (parentId) {
        ids.add(parentId);
        parentId =
          data.permissionNodes.find((item) => item.id === parentId)?.parentId ||
          0;
      }
    });
    return buildTree(data.permissionNodes.filter((node) => ids.has(node.id)));
  }, [data.permissionNodes, keyword, language]);

  const openEditor = (record?: PermissionNode, parentId = 0) => {
    setEditing(record || null);
    form.setFieldsValue(
      record || {
        id: 0,
        parentId,
        type: "menu",
        title: "",
        name: "",
        path: "",
        component: "",
        redirect: "",
        icon: "",
        permission: "",
        sort: 0,
        hidden: false,
        cache: false,
        enabled: true,
      },
    );
    setDrawerOpen(true);
  };

  const submit = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      await savePermissionNode({
        ...(editing || values),
        ...values,
        id: editing?.id || 0,
      });
      message.success(editing ? t("菜单节点已更新") : t("菜单节点已创建"));
      setDrawerOpen(false);
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setSaving(false);
    }
  };

  const columns: ColumnsType<PermissionNode> = [
    {
      title: t("节点名称"),
      dataIndex: "title",
      width: 250,
      fixed: "left",
      render: (_, row) => (
        <span className="cell-stack">
          <strong>{permissionTitle(row)}</strong>
          <small>{row.name || "—"}</small>
        </span>
      ),
    },
    {
      title: t("类型"),
      dataIndex: "type",
      width: 85,
      render: (value: PermissionNodeType) => (
        <Tag
          color={
            value === "directory" ? "blue" : value === "menu" ? "green" : "gold"
          }
        >
          {typeNames[value]}
        </Tag>
      ),
    },
    {
      title: t("路由 / 权限标识"),
      width: 230,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>
            {row.type === "action" ? row.permission || "—" : row.path || "—"}
          </strong>
          <small>{row.component || "—"}</small>
        </span>
      ),
    },
    {
      title: t("图标"),
      dataIndex: "icon",
      width: 110,
      render: (value) => value || "—",
    },
    { title: t("排序"), dataIndex: "sort", width: 72 },
    {
      title: t("显示"),
      dataIndex: "hidden",
      width: 82,
      render: (value: boolean) =>
        value ? <Tag>{t("隐藏")}</Tag> : <Tag color="green">{t("显示")}</Tag>,
    },
    {
      title: t("状态"),
      dataIndex: "enabled",
      width: 95,
      render: (value: boolean) => <StatusPill active={value} />,
    },
    {
      title: t("操作"),
      width: 146,
      fixed: "right",
      render: (_, row) => (
        <Space size={2}>
          {can("menu:add") && row.type !== "action" && (
            <Button
              type="text"
              icon={<PlusOutlined />}
              onClick={() => openEditor(undefined, row.id)}
            />
          )}
          {can("menu:edit") && (
            <Button
              type="text"
              icon={<EditOutlined />}
              disabled={isProtected(row)}
              onClick={() => openEditor(row)}
            />
          )}
          {can("menu:del") && (
            <Popconfirm
              title={t("确定删除该节点？")}
              description={t("存在子节点时服务端会拒绝删除。")}
              disabled={isProtected(row)}
              onConfirm={async () => {
                try {
                  await deletePermissionNode(row.id);
                  message.success(t("节点已删除"));
                } catch (error) {
                  message.error(apiMessage(error));
                }
              }}
            >
              <Button
                type="text"
                danger
                disabled={isProtected(row)}
                icon={<DeleteOutlined />}
              />
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  const parentOptions = [
    { value: 0, label: t("顶级节点") },
    ...flattenTree(buildTree(data.permissionNodes))
      .filter((node) => node.id !== editing?.id && node.type !== "action")
      .map((node) => ({ value: node.id, label: permissionTitle(node) })),
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("系统 / 菜单")}
        title={t("菜单管理")}
        description={t("维护服务端下发的目录、页面路由与操作权限。")}
        actions={
          <Permission code="menu:add">
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => openEditor()}
            >
              {t("新增节点")}
            </Button>
          </Permission>
        }
      />
      <Card>
        <div className="table-toolbar">
          <Input
            allowClear
            prefix={<SearchOutlined />}
            placeholder={t("搜索名称、路由或权限标识")}
            value={keyword}
            onChange={(event) => setKeyword(event.target.value)}
            style={{ width: 300 }}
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
          dataSource={treeRows}
          loading={loading}
          scroll={{ x: 1080 }}
          pagination={false}
          defaultExpandAllRows
        />
      </Card>
      <Drawer
        title={editing ? t("编辑菜单节点") : t("新增菜单节点")}
        width={560}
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
          <Form.Item label={t("节点类型")} name="type">
            <Radio.Group
              buttonStyle="solid"
              options={Object.entries(typeNames).map(([value, label]) => ({
                value,
                label,
              }))}
            />
          </Form.Item>
          <Form.Item label={t("上级节点")} name="parentId">
            <Select
              showSearch
              optionFilterProp="label"
              options={parentOptions}
            />
          </Form.Item>
          <Form.Item
            label={t("显示名称")}
            name="title"
            rules={[{ required: true }]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            noStyle
            shouldUpdate={(before, after) => before.type !== after.type}
          >
            {({ getFieldValue }) =>
              getFieldValue("type") !== "action" ? (
                <>
                  <Form.Item
                    label={t("路由名称")}
                    name="name"
                    rules={[{ required: true }]}
                  >
                    <Input placeholder={t("例如 SystemUsers")} />
                  </Form.Item>
                  <Form.Item
                    label={t("路由路径")}
                    name="path"
                    rules={[{ required: true }]}
                  >
                    <Input
                      placeholder={t("顶级路由以 / 开头，子路由填写 users")}
                    />
                  </Form.Item>
                  <Form.Item
                    label={t("前端组件")}
                    name="component"
                    rules={[{ required: true }]}
                  >
                    <Select
                      showSearch
                      options={componentOptions.map((value) => ({
                        value,
                        label: value,
                      }))}
                    />
                  </Form.Item>
                  <Form.Item label={t("重定向")} name="redirect">
                    <Input />
                  </Form.Item>
                  <Form.Item label={t("图标名称")} name="icon">
                    <Input placeholder={t("Ant Design 图标映射名称")} />
                  </Form.Item>
                </>
              ) : (
                <Form.Item
                  label={t("权限标识")}
                  name="permission"
                  rules={[{ required: true }]}
                >
                  <Input placeholder={t("例如 user:add")} />
                </Form.Item>
              )
            }
          </Form.Item>
          <Form.Item label={t("排序")} name="sort">
            <InputNumber min={0} precision={0} style={{ width: "100%" }} />
          </Form.Item>
          <Space size={26}>
            <Form.Item label={t("隐藏")} name="hidden" valuePropName="checked">
              <Switch />
            </Form.Item>
            <Form.Item
              label={t("缓存页面")}
              name="cache"
              valuePropName="checked"
            >
              <Switch />
            </Form.Item>
            <Form.Item label={t("启用")} name="enabled" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Space>
        </Form>
      </Drawer>
    </div>
  );
}
