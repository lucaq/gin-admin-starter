import { avatarSource } from "@/utils/account";
import { t, useLanguage, seedLabel, getLanguage } from "@/i18n";
import {
  DeleteOutlined,
  EditOutlined,
  KeyOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import {
  Avatar,
  Button,
  Card,
  Col,
  Drawer,
  Form,
  Input,
  message,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Tree,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  allowedDepartmentIds,
  departmentFilterTree,
  readDepartmentFilter,
  type DepartmentFilterNode,
} from "@/utils/departmentFilter";

import { PageHeader } from "@/components/PageHeader";
import { Permission } from "@/components/Permission";
import { StatusPill } from "@/components/StatusPill";
import { useDictionary } from "@/hooks/useDictionary";
import { useAuthStore } from "@/stores/auth";
import { useRbacStore } from "@/stores/rbac";
import type { AdminUserRecord, UserStatus } from "@/types/rbac";
import { formatDateTime, getInitials } from "@/utils/account";
import { passwordValidator } from "@/utils/account";
import { ApiError, apiMessage } from "@/utils/request";

interface UserFormValues {
  username: string;
  password?: string;
  nickname: string;
  gender: string;
  phone: string;
  email: string;
  avatar: string;
  deptId: number;
  roleIds: number[];
  jobIds: number[];
  status: UserStatus;
}

export default function UsersPage() {
  const language = useLanguage();
  const {
    data,
    loading,
    loadCoreData,
    saveUser,
    setUserStatus,
    deleteUser,
    resetUserPassword,
  } = useRbacStore();
  const can = useAuthStore((state) => state.can);
  const [keyword, setKeyword] = useState("");
  const [status, setStatus] = useState<UserStatus | undefined>();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<AdminUserRecord | null>(null);
  const [saving, setSaving] = useState(false);
  const [resetTarget, setResetTarget] = useState<AdminUserRecord | null>(null);
  const [form] = Form.useForm<UserFormValues>();
  const [resetForm] = Form.useForm<{ password: string }>();
  const genderDictionary = useDictionary("sys_user_gender");
  const [searchParams, setSearchParams] = useSearchParams();
  const selectedDepartment = readDepartmentFilter(searchParams.get("dept"));
  const selectDepartment = (id: number | null) => {
    const next = new URLSearchParams(searchParams);
    if (id === null) next.delete("dept");
    else next.set("dept", String(id));
    setSearchParams(next, { replace: true });
  };
  const filterDepartments = useMemo(
    () => allowedDepartmentIds(data.departments, selectedDepartment),
    [data.departments, selectedDepartment],
  );
  type DepartmentTreeEntry = {
    key: string;
    title: string;
    children: DepartmentTreeEntry[];
  };
  const treeNodes = (rows: DepartmentFilterNode[]): DepartmentTreeEntry[] =>
    rows.map((row) => ({
      key: String(row.id),
      title: seedLabel("departments", row.code, row.name),
      children: treeNodes(row.children),
    }));
  const organizationTree = treeNodes(departmentFilterTree(data.departments));

  const rows = useMemo(() => {
    const query = keyword.trim().toLowerCase();
    return data.users.filter((item) => {
      const hit =
        !query ||
        [
          item.username,
          item.nickname,
          item.email,
          item.phone,
          item.departmentName,
          seedLabel(
            "departments",
            item.departmentCode,
            item.departmentName,
            language,
          ),
        ].some((value) => value?.toLowerCase().includes(query));
      return (
        hit &&
        (!status || item.status === status) &&
        (!filterDepartments || filterDepartments.has(item.deptId))
      );
    });
  }, [data.users, keyword, status, language, filterDepartments]);

  const openCreate = () => {
    setEditing(null);
    form.resetFields();
    form.setFieldsValue({
      gender: "未设置",
      roleIds: [],
      jobIds: [],
      status: "ACTIVE",
      avatar: "",
      phone: "",
      email: "",
    });
    setDrawerOpen(true);
  };

  const openEdit = (record: AdminUserRecord) => {
    setEditing(record);
    form.setFieldsValue({
      username: record.username,
      nickname: record.nickname,
      gender: record.gender,
      phone: record.phone,
      email: record.email,
      avatar: record.avatar,
      deptId: record.deptId,
      roleIds: record.roleIds,
      jobIds: record.jobIds,
      status: record.status,
    });
    setDrawerOpen(true);
  };

  const submit = async () => {
    const values = await form.validateFields();
    const base: AdminUserRecord = editing || {
      id: 0,
      enabled: true,
      isSuperAdmin: false,
      mustChangePassword: true,
      manageable: true,
      departmentName: "",
      roleNames: [],
      jobNames: [],
      createdAt: "",
      username: "",
      nickname: "",
      gender: "未设置",
      phone: "",
      email: "",
      deptId: 0,
      jobIds: [],
      roleIds: [],
      status: "ACTIVE",
      avatar: "",
    };
    setSaving(true);
    try {
      await saveUser(
        { ...base, ...values, enabled: values.status === "ACTIVE" },
        values.password,
      );
      message.success(editing ? t("用户已更新") : t("用户已创建"));
      setDrawerOpen(false);
    } catch (error) {
      form.resetFields(["password"]);
      if (error instanceof ApiError) {
        if ([401, 403, 404].includes(error.status)) {
          setDrawerOpen(false);
          setEditing(null);
          form.resetFields();
          useRbacStore.getState().clear();
        }
        if (error.status === 409) void loadCoreData(true).catch(() => {});
      }
      message.error(apiMessage(error));
    } finally {
      setSaving(false);
    }
  };

  const columns: ColumnsType<AdminUserRecord> = [
    {
      title: t("用户"),
      dataIndex: "username",
      width: 162,
      render: (_, row) => (
        <div className="entity-cell">
          <Avatar src={avatarSource(row.avatar)}>
            {getInitials(row.nickname)}
          </Avatar>
          <span>
            <strong>{row.nickname}</strong>
            <small>@{row.username}</small>
          </span>
        </div>
      ),
    },
    {
      title: t("部门 / 岗位"),
      width: 142,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>
            {seedLabel("departments", row.departmentCode, row.departmentName) ||
              t("未分配部门")}
          </strong>
          <small>
            {(row.jobSummaries
              ? row.jobSummaries.map((job) =>
                  seedLabel("jobs", job.code, job.name),
                )
              : row.jobNames
            ).join(getLanguage() === "en" ? ", " : "、") || t("未分配岗位")}
          </small>
        </span>
      ),
    },
    {
      title: t("角色"),
      dataIndex: "roleNames",
      width: 124,
      render: (values: string[], row) =>
        row.isSuperAdmin ? (
          <Tag color="green">{t("超级管理员")}</Tag>
        ) : (
          <Space size={[4, 4]} wrap>
            {(row.roleSummaries
              ? row.roleSummaries.map((role) =>
                  seedLabel("roles", role.code, role.name),
                )
              : values
            ).map((value) => (
              <Tag key={value}>{value}</Tag>
            ))}
          </Space>
        ),
    },
    {
      title: t("联系方式"),
      width: 110,
      render: (_, row) => (
        <span className="cell-stack">
          <strong>{row.phone || "—"}</strong>
          <small>{row.email || "—"}</small>
        </span>
      ),
    },
    {
      title: t("状态"),
      dataIndex: "status",
      width: 70,
      render: (value: UserStatus, row) =>
        can("user:edit") && row.manageable ? (
          <Switch
            size="small"
            checked={value === "ACTIVE"}
            onChange={async (checked) => {
              try {
                const refreshed = await setUserStatus(
                  row.id,
                  checked ? "ACTIVE" : "DISABLED",
                  row.editRevision,
                );
                if (refreshed) message.success(t("用户状态已更新"));
                else message.warning(t("已提交，列表刷新失败，请重新核对"));
              } catch (error) {
                message.error(apiMessage(error));
              }
            }}
          />
        ) : (
          <StatusPill
            active={value === "ACTIVE"}
            activeText={t("正常")}
            inactiveText={
              value === "LOCKED"
                ? t("锁定")
                : value === "LEFT"
                  ? t("离职")
                  : t("停用")
            }
          />
        ),
    },
    {
      title: t("最后登录"),
      dataIndex: "lastLoginAt",
      width: 118,
      render: (value) => (
        <span className="user-table-date" title={formatDateTime(value)}>
          {formatDateTime(value)}
        </span>
      ),
    },
    {
      title: t("创建时间"),
      dataIndex: "createdAt",
      width: 118,
      render: (value) => (
        <span className="user-table-date" title={formatDateTime(value)}>
          {formatDateTime(value)}
        </span>
      ),
    },
    {
      title: t("操作"),
      width: 116,
      fixed: "right",
      render: (_, row) => (
        <Space size={2}>
          {can("user:edit") && row.manageable && (
            <Tooltip title={t("编辑")}>
              <Button
                type="text"
                icon={<EditOutlined />}
                onClick={() => openEdit(row)}
              />
            </Tooltip>
          )}
          {can("user:reset") && row.manageable && (
            <Tooltip title={t("重置密码")}>
              <Button
                type="text"
                icon={<KeyOutlined />}
                onClick={() => {
                  setResetTarget(row);
                  resetForm.resetFields();
                }}
              />
            </Tooltip>
          )}
          {can("user:del") && row.manageable && (
            <Popconfirm
              title={t("确定删除该用户？")}
              okText={t("删除")}
              okButtonProps={{ danger: true }}
              onConfirm={async () => {
                try {
                  await deleteUser(row.id, row.editRevision);
                  message.success(t("用户已删除"));
                } catch (error) {
                  message.error(apiMessage(error));
                }
              }}
            >
              <Tooltip title={t("删除")}>
                <Button type="text" danger icon={<DeleteOutlined />} />
              </Tooltip>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("系统 / 用户")}
        title={t("用户管理")}
        description={t("管理后台账号、组织归属、岗位与角色。")}
        actions={
          <Permission code="user:add">
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
              {t("新增用户")}
            </Button>
          </Permission>
        }
      />
      <div className="users-organization-layout">
        <Card
          className="users-organization-tree"
          data-testid="department-filter"
          title={t("组织机构")}
          size="small"
        >
          <Button
            type={selectedDepartment === null ? "primary" : "text"}
            block
            onClick={() => selectDepartment(null)}
          >
            {t("全部部门")}
          </Button>
          {organizationTree.length > 0 && (
            <Tree
              aria-label={t("组织机构")}
              blockNode
              defaultExpandAll
              selectedKeys={
                selectedDepartment === null ? [] : [String(selectedDepartment)]
              }
              treeData={organizationTree}
              onSelect={(keys) =>
                selectDepartment(keys.length ? Number(keys[0]) : null)
              }
            />
          )}
        </Card>
        <Card className="users-table-panel">
          <div className="table-toolbar">
            <Space wrap>
              <Input
                allowClear
                prefix={<SearchOutlined />}
                placeholder={t("搜索用户、邮箱、部门")}
                value={keyword}
                onChange={(event) => setKeyword(event.target.value)}
              />
              <Select
                allowClear
                placeholder={t("全部状态")}
                value={status}
                onChange={setStatus}
                style={{ width: 130 }}
                options={[
                  ["ACTIVE", t("正常")],
                  ["DISABLED", t("停用")],
                  ["LOCKED", t("锁定")],
                  ["LEFT", t("离职")],
                ].map(([value, label]) => ({ value, label }))}
              />
              <Button
                onClick={() => {
                  setKeyword("");
                  setStatus(undefined);
                  selectDepartment(null);
                }}
              >
                {t("重置筛选")}
              </Button>
            </Space>
            <Button
              icon={<ReloadOutlined />}
              onClick={() => void loadCoreData(true)}
            >
              {t("刷新")}
            </Button>
          </div>
          <Table
            className="users-table"
            rowKey="id"
            columns={columns}
            dataSource={rows}
            loading={loading}
            scroll={{ x: 960 }}
            pagination={{
              pageSize: 12,
              showSizeChanger: true,
              showTotal: (total) => t("共 {0} 条", total),
            }}
          />
        </Card>
      </div>

      <Drawer
        title={editing ? t("编辑用户") : t("新增用户")}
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
        <Form form={form} layout="vertical" requiredMark={false}>
          <Row gutter={14}>
            <Col span={12}>
              <Form.Item
                label={t("用户名")}
                name="username"
                rules={[{ required: true }]}
              >
                <Input disabled={Boolean(editing)} />
              </Form.Item>
            </Col>
            {!editing && (
              <Col span={12}>
                <Form.Item
                  label={t("初始密码")}
                  name="password"
                  rules={[{ required: true }, { validator: passwordValidator }]}
                >
                  <Input.Password />
                </Form.Item>
              </Col>
            )}
            <Col span={12}>
              <Form.Item
                label={t("显示名称")}
                name="nickname"
                rules={[{ required: true }]}
              >
                <Input />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item label={t("性别")} name="gender">
                <Select
                  loading={genderDictionary.loading}
                  options={genderDictionary.options}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item label={t("手机号")} name="phone">
                <Input />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                label={t("邮箱")}
                name="email"
                rules={[{ type: "email" }]}
              >
                <Input />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item
                label={t("所属部门")}
                name="deptId"
                rules={[{ required: true }]}
              >
                <Select
                  showSearch
                  optionFilterProp="label"
                  options={data.departments.map((item) => ({
                    value: item.id,
                    label: seedLabel("departments", item.code, item.name),
                  }))}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                label={t("角色")}
                name="roleIds"
                rules={[{ required: true }]}
              >
                <Select
                  mode="multiple"
                  options={data.roles
                    .filter((item) => item.assignable)
                    .map((item) => ({
                      value: item.id,
                      label: seedLabel("roles", item.code, item.name),
                    }))}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item label={t("岗位")} name="jobIds">
                <Select
                  mode="multiple"
                  options={data.jobs
                    .filter((item) => item.enabled)
                    .map((item) => ({
                      value: item.id,
                      label: seedLabel("jobs", item.code, item.name),
                    }))}
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item label={t("状态")} name="status">
                <Select
                  disabled={!!editing}
                  options={[
                    ["ACTIVE", t("正常")],
                    ["DISABLED", t("停用")],
                    ["LOCKED", t("锁定")],
                    ["LEFT", t("离职")],
                  ].map(([value, label]) => ({ value, label }))}
                />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item label={t("头像地址")} name="avatar">
                <Input placeholder="https://..." />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Drawer>

      <Modal
        title={t("重置 {0} 的密码", resetTarget?.nickname || "")}
        open={Boolean(resetTarget)}
        onCancel={() => setResetTarget(null)}
        okText={t("确认重置")}
        confirmLoading={saving}
        onOk={async () => {
          const { password } = await resetForm.validateFields();
          if (!resetTarget) return;
          setSaving(true);
          try {
            const refreshed = await resetUserPassword(
              resetTarget.id,
              password,
              resetTarget.editRevision,
            );
            if (refreshed) message.success(t("密码已重置"));
            else message.warning(t("已提交，列表刷新失败，请重新核对"));
            resetForm.resetFields();
            setResetTarget(null);
          } catch (error) {
            resetForm.resetFields();
            setResetTarget(null);
            message.error(apiMessage(error));
          } finally {
            setSaving(false);
          }
        }}
      >
        <Form form={resetForm} layout="vertical">
          <Form.Item
            label={t("新密码")}
            name="password"
            rules={[{ required: true }, { validator: passwordValidator }]}
          >
            <Input.Password />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
