import dayjs from "dayjs";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  apiErrorLabel,
  dictionaryLabel,
  enumLabel,
  getLanguage,
  languageStorageKey,
  menuTitle,
  permissionTitle,
  readLanguage,
  seedDescription,
  seedLabel,
  setLanguage,
  summaryRoleLabel,
  t,
} from "@/i18n";
import { formatDateTime } from "@/utils/account";

function fakeStorage(): Storage {
  const data = new Map<string, string>();
  return {
    get length() {
      return data.size;
    },
    clear: () => data.clear(),
    getItem: (key) => data.get(key) ?? null,
    key: (index) => Array.from(data.keys())[index] ?? null,
    removeItem: (key) => {
      data.delete(key);
    },
    setItem: (key, value) => {
      data.set(key, value);
    },
  };
}
afterEach(() => {
  setLanguage("en", fakeStorage());
  vi.unstubAllGlobals();
});
describe("React locale", () => {
  it("defaults to English regardless of the browser's preferred locale", () => {
    vi.stubGlobal("navigator", { language: "zh-CN", languages: ["zh-CN"] });
    const storage = fakeStorage();
    expect(readLanguage(storage)).toBe("en");
    storage.setItem(languageStorageKey, "unsupported");
    expect(readLanguage(storage)).toBe("en");
  });
  it("persists language, translates labels and templates, and updates dayjs", () => {
    const storage = fakeStorage();
    setLanguage("zh-CN", storage);
    expect(getLanguage()).toBe("zh-CN");
    expect(readLanguage(storage)).toBe("zh-CN");
    expect(t("登录管理后台")).toBe("登录管理后台");
    expect(dayjs.locale()).toBe("zh-cn");
    expect(formatDateTime("2026-01-02T12:00:00Z")).toBe(
      new Intl.DateTimeFormat("zh-CN", {
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
      }).format(new Date("2026-01-02T12:00:00Z")),
    );
    setLanguage("en", storage);
    expect(readLanguage(storage)).toBe("en");
    expect(t("登录管理后台")).toBe("Sign in to admin console");
    expect(t("共 {0} 条", 3)).toBe("3 records");
    expect(t("共 {0} 条", 1)).toBe("1 record");
    expect(dayjs.locale()).toBe("en");
  });
  it("localizes only original seed data scoped by its stable identity", () => {
    expect(seedLabel("departments", "example-org", "示例组织")).toBe(
      "Example Organization",
    );
    expect(seedLabel("departments", "custom-dept", "示例组织")).toBe(
      "示例组织",
    );
    expect(seedLabel("departments", "example-org", "自定义部门")).toBe(
      "自定义部门",
    );
    expect(seedLabel("departments", "unknown", "Custom")).toBe("Custom");
    expect(seedLabel("roles", "super_admin", "超级管理员")).toBe(
      "Super Administrator",
    );
    expect(
      seedDescription("jobs", "system-admin", "受保护的系统初始化岗位"),
    ).toBe("Protected system initialization job");
    expect(seedDescription("jobs", "system-admin", "Edited text")).toBe(
      "Edited text",
    );
    expect(menuTitle({ name: "Dashboard", meta: { title: "工作台" } })).toBe(
      "Dashboard",
    );
    expect(menuTitle({ name: "CustomRoute", meta: { title: "工作台" } })).toBe(
      "工作台",
    );
    expect(
      permissionTitle({ permission: "user:edit", title: "用户编辑" }),
    ).toBe("Edit Users");
    expect(dictionaryLabel("sys_user_gender", "男", "男")).toBe("Male");
    expect(dictionaryLabel("custom", "男", "男")).toBe("男");
    expect(dictionaryLabel("sys_user_gender", "男", "修改")).toBe("修改");
    expect(dictionaryLabel("sys_user_gender", "other", "男")).toBe("男");
    setLanguage("zh-CN", fakeStorage());
    expect(seedLabel("departments", "example-org", "示例组织")).toBe(
      "示例组织",
    );
    expect(dictionaryLabel("sys_user_gender", "男", "男")).toBe("男");
  });
  it("preserves the primary role and actionable error details", () => {
    const user = {
      role: "super_admin",
      roleName: "超级管理员",
      roles: [
        { code: "super_admin", name: "超级管理员" },
        { code: "custom", name: "Another" },
      ],
    };
    expect(summaryRoleLabel(user)).toBe("Super Administrator");
    expect(summaryRoleLabel({ ...user, roleName: "Edited primary" })).toBe(
      "Edited primary",
    );
    expect(apiErrorLabel("VALIDATION_ERROR", "Detailed validation")).toBe(
      "Detailed validation",
    );
    expect(enumLabel("auditActions", "user:create")).toBe("Create User");
    expect(enumLabel("auditActions", "custom:create")).toBe("custom:create");
    setLanguage("zh-CN", fakeStorage());
    expect(apiErrorLabel("VALIDATION_ERROR", "Detailed validation")).toContain(
      "Detailed validation",
    );
    expect(enumLabel("auditActions", "user:create")).toBe("新增用户");
  });
});
