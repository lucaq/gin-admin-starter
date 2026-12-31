import { create } from "zustand";

import * as adminApi from "@/api/admin";
import type {
  AdminUserRecord,
  DepartmentRecord,
  JobRecord,
  PermissionNode,
  RbacState,
  RoleRecord,
  UserStatus,
} from "@/types/rbac";
import { hasPermission } from "@/utils/permission";
import { buildPermissionTree } from "@/utils/rbac";
import { readSession } from "@/utils/storage";

const emptyData = (): RbacState => ({
  users: [],
  roles: [],
  departments: [],
  jobs: [],
  permissionNodes: [],
});

const loaded = new Set<string>();

interface RbacStore {
  data: RbacState;
  loading: boolean;
  loadCoreData: (force?: boolean) => Promise<void>;
  clear: () => void;
  saveUser: (
    record: AdminUserRecord,
    initialPassword?: string,
  ) => Promise<AdminUserRecord>;
  setUserStatus: (
    id: number,
    status: UserStatus,
    revision: string | undefined,
  ) => Promise<boolean>;
  deleteUser: (id: number, revision: string | undefined) => Promise<void>;
  resetUserPassword: (
    id: number,
    newPassword: string,
    revision: string | undefined,
  ) => Promise<boolean>;
  saveRole: (record: RoleRecord) => Promise<RoleRecord>;
  deleteRole: (id: number) => Promise<void>;
  updateRolePermissions: (
    id: number,
    permissionIds: number[],
  ) => Promise<RoleRecord>;
  savePermissionNode: (record: PermissionNode) => Promise<PermissionNode>;
  deletePermissionNode: (id: number) => Promise<void>;
  saveDepartment: (record: DepartmentRecord) => Promise<DepartmentRecord>;
  deleteDepartment: (id: number) => Promise<void>;
  saveJob: (record: JobRecord) => Promise<JobRecord>;
  setJobStatus: (id: number, enabled: boolean) => Promise<void>;
  deleteJob: (id: number) => Promise<void>;
}

function upsert<T extends { id: number }>(items: T[], value: T) {
  const exists = items.some((item) => item.id === value.id);
  return exists
    ? items.map((item) => (item.id === value.id ? value : item))
    : [...items, value];
}

export const useRbacStore = create<RbacStore>((set, get) => ({
  data: emptyData(),
  loading: false,

  loadCoreData: async (force = false) => {
    if (get().loading) return;
    set({ loading: true });
    const granted = readSession()?.permissions ?? [];
    const canAny = (permissions: string[]) =>
      permissions.some((permission) => hasPermission(granted, permission));
    const tasks: Promise<void>[] = [];
    const schedule = <T>(
      key: keyof RbacState,
      allowed: boolean,
      request: () => Promise<T>,
    ) => {
      if (!allowed || (!force && loaded.has(key))) return;
      tasks.push(
        request().then((value) => {
          set((state) => ({ data: { ...state.data, [key]: value } }));
          loaded.add(key);
        }),
      );
    };

    schedule(
      "users",
      canAny(["user:list", "user:add", "user:edit", "user:del", "user:reset"]),
      adminApi.listUsers,
    );
    schedule(
      "roles",
      canAny([
        "roles:list",
        "roles:add",
        "roles:edit",
        "roles:del",
        "user:add",
        "user:edit",
      ]),
      adminApi.listRoles,
    );
    schedule(
      "departments",
      canAny([
        "dept:list",
        "dept:add",
        "dept:edit",
        "dept:del",
        "user:add",
        "user:edit",
        "roles:add",
        "roles:edit",
      ]),
      adminApi.listDepartments,
    );
    schedule(
      "jobs",
      canAny([
        "job:list",
        "job:add",
        "job:edit",
        "job:del",
        "user:add",
        "user:edit",
      ]),
      adminApi.listJobs,
    );
    schedule(
      "permissionNodes",
      canAny([
        "menu:list",
        "menu:add",
        "menu:edit",
        "menu:del",
        "roles:list",
        "roles:edit",
      ]),
      adminApi.listPermissionNodes,
    );

    try {
      await Promise.all(tasks);
    } finally {
      set({ loading: false });
    }
  },

  clear: () => {
    loaded.clear();
    set({ data: emptyData(), loading: false });
  },

  saveUser: async (record, initialPassword = "") => {
    const saved = record.id
      ? await adminApi.updateUser(record)
      : await adminApi.createUser(record, initialPassword);
    set((state) => ({
      data: { ...state.data, users: upsert(state.data.users, saved) },
    }));
    return saved;
  },

  setUserStatus: async (id, status, revision) => {
    await adminApi.setUserStatus(id, status, revision);
    try {
      const users = await adminApi.listUsers();
      set((state) => ({ data: { ...state.data, users } }));
      return true;
    } catch {
      return false;
    }
  },
  deleteUser: async (id, revision) => {
    await adminApi.deleteUser(id, revision);
    set((state) => ({
      data: {
        ...state.data,
        users: state.data.users.filter((item) => item.id !== id),
      },
    }));
  },

  resetUserPassword: async (id, password, revision) => {
    await adminApi.resetUserPassword(id, password, revision);
    try {
      const users = await adminApi.listUsers();
      set((state) => ({ data: { ...state.data, users } }));
      return true;
    } catch {
      return false;
    }
  },

  saveRole: async (record) => {
    const saved = record.id
      ? await adminApi.updateRole(record)
      : await adminApi.createRole(record);
    set((state) => ({
      data: { ...state.data, roles: upsert(state.data.roles, saved) },
    }));
    return saved;
  },

  deleteRole: async (id) => {
    await adminApi.deleteRole(id);
    set((state) => ({
      data: {
        ...state.data,
        roles: state.data.roles.filter((item) => item.id !== id),
      },
    }));
  },

  updateRolePermissions: async (id, permissionIds) => {
    const saved = await adminApi.replaceRolePermissions(id, permissionIds);
    set((state) => ({
      data: { ...state.data, roles: upsert(state.data.roles, saved) },
    }));
    return saved;
  },

  savePermissionNode: async (record) => {
    const saved = record.id
      ? await adminApi.updatePermissionNode(record)
      : await adminApi.createPermissionNode(record);
    const nodes = await adminApi.listPermissionNodes();
    set((state) => ({ data: { ...state.data, permissionNodes: nodes } }));
    return saved;
  },

  deletePermissionNode: async (id) => {
    await adminApi.deletePermissionNode(id);
    const nodes = await adminApi.listPermissionNodes();
    set((state) => ({ data: { ...state.data, permissionNodes: nodes } }));
  },

  saveDepartment: async (record) => {
    const saved = record.id
      ? await adminApi.updateDepartment(record)
      : await adminApi.createDepartment(record);
    set((state) => ({
      data: {
        ...state.data,
        departments: upsert(state.data.departments, saved),
      },
    }));
    return saved;
  },

  deleteDepartment: async (id) => {
    await adminApi.deleteDepartment(id);
    set((state) => ({
      data: {
        ...state.data,
        departments: state.data.departments.filter((item) => item.id !== id),
      },
    }));
  },

  saveJob: async (record) => {
    const saved = record.id
      ? await adminApi.updateJob(record)
      : await adminApi.createJob(record);
    set((state) => ({
      data: { ...state.data, jobs: upsert(state.data.jobs, saved) },
    }));
    return saved;
  },

  setJobStatus: async (id, enabled) => {
    await adminApi.setJobStatus(id, enabled);
    set((state) => ({
      data: {
        ...state.data,
        jobs: state.data.jobs.map((item) =>
          item.id === id ? { ...item, enabled } : item,
        ),
      },
    }));
  },

  deleteJob: async (id) => {
    await adminApi.deleteJob(id);
    set((state) => ({
      data: {
        ...state.data,
        jobs: state.data.jobs.filter((item) => item.id !== id),
      },
    }));
  },
}));

export function getPermissionTree() {
  return buildPermissionTree(
    useRbacStore.getState().data.permissionNodes,
    true,
  );
}
