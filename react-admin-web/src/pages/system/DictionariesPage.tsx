import {
  t,
  useLanguage,
  dictionaryLabel,
  seedLabel,
  seedDescription,
} from "@/i18n";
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
  Col,
  ColorPicker,
  Drawer,
  Empty,
  Form,
  Input,
  InputNumber,
  List,
  message,
  Popconfirm,
  Row,
  Space,
  Switch,
  Table,
  Tag,
} from "antd";
import type { Color } from "antd/es/color-picker";
import type { ColumnsType } from "antd/es/table";
import { useEffect, useMemo, useState } from "react";

import * as adminApi from "@/api/admin";
import { PageHeader } from "@/components/PageHeader";
import { Permission } from "@/components/Permission";
import { StatusPill } from "@/components/StatusPill";
import { invalidateDictionary } from "@/hooks/useDictionary";
import { useAuthStore } from "@/stores/auth";
import type { DictionaryItemRecord, DictionaryTypeRecord } from "@/types/rbac";
import { apiMessage } from "@/utils/request";

const requiredSystemValues = new Set(["男", "女", "未设置"]);

export default function DictionariesPage() {
  const language = useLanguage();
  const can = useAuthStore((state) => state.can);
  const [types, setTypes] = useState<DictionaryTypeRecord[]>([]);
  const [items, setItems] = useState<DictionaryItemRecord[]>([]);
  const [selectedId, setSelectedId] = useState(0);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(true);
  const [typeOpen, setTypeOpen] = useState(false);
  const [itemOpen, setItemOpen] = useState(false);
  const [editingType, setEditingType] = useState<DictionaryTypeRecord | null>(
    null,
  );
  const [editingItem, setEditingItem] = useState<DictionaryItemRecord | null>(
    null,
  );
  const [typeForm] = Form.useForm<DictionaryTypeRecord>();
  const [itemForm] = Form.useForm<DictionaryItemRecord>();

  const selected = types.find((item) => item.id === selectedId);
  const isRequiredSystemItem = (record: DictionaryItemRecord) =>
    selected?.code === "sys_user_gender" &&
    requiredSystemValues.has(record.value);
  const visibleTypes = useMemo(() => {
    const query = keyword.trim().toLowerCase();
    return types.filter(
      (item) =>
        !query ||
        `${item.name}${seedLabel("dictionaryTypes", item.code, item.name, language)}${item.code}${item.description}${seedDescription("dictionaryTypes", item.code, item.description, language)}`
          .toLowerCase()
          .includes(query),
    );
  }, [keyword, types, language]);

  const loadItems = async (typeId: number) => {
    setItems(typeId ? await adminApi.listDictionaryItems(typeId) : []);
  };

  const loadTypes = async (preferredId?: number) => {
    setLoading(true);
    try {
      const result = await adminApi.listDictionaryTypes();
      setTypes(result);
      const nextId =
        preferredId && result.some((item) => item.id === preferredId)
          ? preferredId
          : result.some((item) => item.id === selectedId)
            ? selectedId
            : result[0]?.id || 0;
      setSelectedId(nextId);
      await loadItems(nextId);
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    let active = true;
    const timer = window.setTimeout(() => {
      void adminApi
        .listDictionaryTypes()
        .then(async (result) => {
          if (!active) return;
          const nextId = result[0]?.id || 0;
          setTypes(result);
          setSelectedId(nextId);
          const nextItems = nextId
            ? await adminApi.listDictionaryItems(nextId)
            : [];
          if (active) setItems(nextItems);
        })
        .catch((error) => {
          if (active) message.error(apiMessage(error));
        })
        .finally(() => {
          if (active) setLoading(false);
        });
    }, 0);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, []);

  const selectType = async (record: DictionaryTypeRecord) => {
    setSelectedId(record.id);
    try {
      await loadItems(record.id);
    } catch (error) {
      message.error(apiMessage(error));
    }
  };

  const openType = (record?: DictionaryTypeRecord) => {
    setEditingType(record || null);
    typeForm.setFieldsValue(
      record || {
        id: 0,
        code: "",
        name: "",
        enabled: true,
        system: false,
        description: "",
        createdAt: "",
        updatedAt: "",
      },
    );
    setTypeOpen(true);
  };

  const saveType = async () => {
    const values = await typeForm.validateFields();
    setLoading(true);
    try {
      const record = {
        ...(editingType || values),
        ...values,
        id: editingType?.id || 0,
        system: editingType?.system || false,
        createdAt: editingType?.createdAt || "",
        updatedAt: editingType?.updatedAt || "",
      };
      const saved = editingType
        ? await adminApi.updateDictionaryType(record)
        : await adminApi.createDictionaryType(record);
      invalidateDictionary(saved.code);
      setTypeOpen(false);
      await loadTypes(saved.id);
      message.success(t("字典类型已保存"));
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setLoading(false);
    }
  };

  const openItem = (record?: DictionaryItemRecord) => {
    setEditingItem(record || null);
    itemForm.setFieldsValue(
      record || {
        id: 0,
        typeId: selectedId,
        label: "",
        value: "",
        sort: 999,
        color: "",
        default: false,
        enabled: true,
        description: "",
        createdAt: "",
        updatedAt: "",
      },
    );
    setItemOpen(true);
  };

  const saveItem = async () => {
    const values = await itemForm.validateFields();
    setLoading(true);
    try {
      const record = {
        ...(editingItem || values),
        ...values,
        id: editingItem?.id || 0,
        typeId: editingItem?.typeId || selectedId,
        createdAt: editingItem?.createdAt || "",
        updatedAt: editingItem?.updatedAt || "",
      };
      if (editingItem) await adminApi.updateDictionaryItem(record);
      else await adminApi.createDictionaryItem(record);
      if (selected) invalidateDictionary(selected.code);
      setItemOpen(false);
      await loadItems(selectedId);
      message.success(t("字典项已保存"));
    } catch (error) {
      message.error(apiMessage(error));
    } finally {
      setLoading(false);
    }
  };

  const columns: ColumnsType<DictionaryItemRecord> = [
    {
      title: t("显示名称"),
      dataIndex: "label",
      width: 150,
      render: (value, row) => (
        <Tag color={row.color || undefined}>
          {dictionaryLabel(selected?.code || "", row.value, value)}
        </Tag>
      ),
    },
    {
      title: t("字典值"),
      dataIndex: "value",
      width: 160,
      render: (value) => <code>{value}</code>,
    },
    { title: t("排序"), dataIndex: "sort", width: 80 },
    {
      title: t("默认"),
      dataIndex: "default",
      width: 80,
      render: (value: boolean) =>
        value ? <Tag color="blue">{t("是")}</Tag> : "—",
    },
    {
      title: t("状态"),
      dataIndex: "enabled",
      width: 90,
      render: (value: boolean) => <StatusPill active={value} />,
    },
    { title: t("说明"), dataIndex: "description", ellipsis: true },
    {
      title: t("操作"),
      width: 105,
      fixed: "right",
      render: (_, row) => (
        <Space size={2}>
          {can("dict:edit") && (
            <Button
              type="text"
              icon={<EditOutlined />}
              onClick={() => openItem(row)}
            />
          )}
          {can("dict:del") && (
            <Popconfirm
              title={t("确定删除该字典项？")}
              disabled={isRequiredSystemItem(row)}
              onConfirm={async () => {
                try {
                  await adminApi.deleteDictionaryItem(row.id);
                  if (selected) invalidateDictionary(selected.code);
                  await loadItems(selectedId);
                  message.success(t("字典项已删除"));
                } catch (error) {
                  message.error(apiMessage(error));
                }
              }}
            >
              <Button
                type="text"
                danger
                disabled={isRequiredSystemItem(row)}
                icon={<DeleteOutlined />}
              />
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow={t("系统 / 字典")}
        title={t("字典管理")}
        description={t(
          "集中维护业务下拉选项；业务页面通过统一 Hook 读取启用数据。",
        )}
        actions={
          <Permission code="dict:add">
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => openType()}
            >
              {t("新增字典")}
            </Button>
          </Permission>
        }
      />
      <Row gutter={[14, 14]}>
        <Col xs={24} lg={7}>
          <Card
            title={t("字典类型")}
            extra={
              <Button
                type="text"
                icon={<ReloadOutlined />}
                onClick={() => void loadTypes()}
              />
            }
          >
            <Input
              allowClear
              prefix={<SearchOutlined />}
              placeholder={t("名称 / 编码")}
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
              style={{ marginBottom: 12 }}
            />
            <List
              className="dictionary-type-list"
              loading={loading}
              dataSource={visibleTypes}
              locale={{ emptyText: t("暂无字典") }}
              renderItem={(record) => (
                <List.Item
                  className={record.id === selectedId ? "is-active" : ""}
                  onClick={() => void selectType(record)}
                >
                  <List.Item.Meta
                    title={seedLabel(
                      "dictionaryTypes",
                      record.code,
                      record.name,
                    )}
                    description={record.code}
                  />
                  <StatusPill active={record.enabled} />
                </List.Item>
              )}
            />
          </Card>
        </Col>
        <Col xs={24} lg={17}>
          <Card
            title={
              selected
                ? `${seedLabel("dictionaryTypes", selected.code, selected.name)} · ${selected.code}`
                : t("字典项")
            }
            extra={
              selected ? (
                <Space>
                  {can("dict:edit") && (
                    <Button
                      icon={<EditOutlined />}
                      onClick={() => openType(selected)}
                    >
                      {t("编辑字典")}
                    </Button>
                  )}
                  {can("dict:del") && !selected.system && (
                    <Popconfirm
                      title={t("请先删除全部字典项。确定删除该字典？")}
                      onConfirm={async () => {
                        try {
                          await adminApi.deleteDictionaryType(selected.id);
                          invalidateDictionary(selected.code);
                          await loadTypes();
                          message.success(t("字典类型已删除"));
                        } catch (error) {
                          message.error(apiMessage(error));
                        }
                      }}
                    >
                      <Button danger icon={<DeleteOutlined />}>
                        {t("删除字典")}
                      </Button>
                    </Popconfirm>
                  )}
                  <Permission code="dict:add">
                    <Button
                      type="primary"
                      icon={<PlusOutlined />}
                      onClick={() => openItem()}
                    >
                      {t("新增字典项")}
                    </Button>
                  </Permission>
                </Space>
              ) : null
            }
          >
            {selected ? (
              <Table
                rowKey="id"
                columns={columns}
                dataSource={items}
                loading={loading}
                scroll={{ x: 850 }}
                pagination={false}
              />
            ) : (
              <Empty description={t("请从左侧选择一个字典")} />
            )}
          </Card>
        </Col>
      </Row>

      <Drawer
        title={editingType ? t("编辑字典") : t("新增字典")}
        width={500}
        open={typeOpen}
        onClose={() => setTypeOpen(false)}
        extra={
          <Space>
            <Button onClick={() => setTypeOpen(false)}>{t("取消")}</Button>
            <Button
              type="primary"
              loading={loading}
              onClick={() => void saveType()}
            >
              {t("保存")}
            </Button>
          </Space>
        }
      >
        <Form form={typeForm} layout="vertical">
          <Form.Item
            label={t("字典名称")}
            name="name"
            rules={[{ required: true }]}
          >
            <Input maxLength={100} />
          </Form.Item>
          <Form.Item
            label={t("字典编码")}
            name="code"
            rules={[
              { required: true },
              {
                pattern: /^[a-z][a-z0-9_]{1,63}$/,
                message: t("使用小写字母、数字和下划线"),
              },
            ]}
          >
            <Input disabled={Boolean(editingType)} placeholder="order_source" />
          </Form.Item>
          <Form.Item label={t("说明")} name="description">
            <Input.TextArea rows={3} maxLength={500} showCount />
          </Form.Item>
          <Form.Item label={t("启用")} name="enabled" valuePropName="checked">
            <Switch disabled={editingType?.system} />
          </Form.Item>
        </Form>
      </Drawer>

      <Drawer
        title={editingItem ? t("编辑字典项") : t("新增字典项")}
        width={520}
        open={itemOpen}
        onClose={() => setItemOpen(false)}
        extra={
          <Space>
            <Button onClick={() => setItemOpen(false)}>{t("取消")}</Button>
            <Button
              type="primary"
              loading={loading}
              onClick={() => void saveItem()}
            >
              {t("保存")}
            </Button>
          </Space>
        }
      >
        <Form form={itemForm} layout="vertical">
          <Form.Item
            label={t("显示名称")}
            name="label"
            rules={[{ required: true }]}
          >
            <Input maxLength={100} />
          </Form.Item>
          <Form.Item
            label={t("字典值")}
            name="value"
            rules={[{ required: true }]}
          >
            <Input
              maxLength={100}
              disabled={Boolean(
                editingItem && isRequiredSystemItem(editingItem),
              )}
            />
          </Form.Item>
          <Form.Item label={t("排序")} name="sort">
            <InputNumber min={0} max={999999} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label={t("标签颜色")}
            name="color"
            getValueFromEvent={(color: Color) => color?.toHexString?.() || ""}
          >
            <ColorPicker showText allowClear />
          </Form.Item>
          <Form.Item label={t("说明")} name="description">
            <Input.TextArea rows={2} maxLength={500} />
          </Form.Item>
          <Space size="large">
            <Form.Item
              label={t("默认选项")}
              name="default"
              valuePropName="checked"
            >
              <Switch />
            </Form.Item>
            <Form.Item label={t("启用")} name="enabled" valuePropName="checked">
              <Switch
                disabled={Boolean(
                  editingItem && isRequiredSystemItem(editingItem),
                )}
              />
            </Form.Item>
          </Space>
        </Form>
      </Drawer>
    </div>
  );
}
