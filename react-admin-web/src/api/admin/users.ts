import type { AdminUserRecord, UserStatus } from "@/types/rbac";
import { apiRequest } from "@/utils/request";
import { loadEveryPage } from "./common";

interface BackendUser {
  edit_revision: string;
  id: number;
  username: string;
  nickname: string;
  gender: string;
  phone: string;
  email: string;
  avatar: string;
  primary_department_id: number;
  department: { id: number; name: string; code?: string };
  roles: Array<{ id: number; code: string; name: string; level: number }>;
  role_ids: number[];
  jobs: Array<{ id: number; code: string; name: string }>;
  job_ids: number[];
  status: UserStatus;
  is_super_admin: boolean;
  must_change_password: boolean;
  manageable: boolean;
  last_login_at?: string | null;
  created_at: string;
}

function managedUser(user: BackendUser): AdminUserRecord {
  return {
    editRevision: user.edit_revision,
    id: user.id,
    username: user.username,
    nickname: user.nickname,
    gender: user.gender || "未设置",
    phone: user.phone,
    email: user.email,
    deptId: user.primary_department_id,
    jobIds: user.job_ids,
    roleIds: user.role_ids,
    status: user.status,
    enabled: user.status === "ACTIVE",
    avatar: user.avatar || user.nickname.slice(0, 1),
    isSuperAdmin: user.is_super_admin,
    mustChangePassword: user.must_change_password,
    manageable: user.manageable,
    departmentName: user.department.name,
    departmentCode: user.department.code,
    roleSummaries: user.roles,
    jobSummaries: user.jobs,
    roleNames: user.roles.map((role) => role.name),
    jobNames: user.jobs.map((job) => job.name),
    lastLoginAt: user.last_login_at ?? undefined,
    createdAt: user.created_at,
  };
}

export async function listUsers() {
  return (await loadEveryPage<BackendUser>("/users")).map(managedUser);
}

export async function createUser(user: AdminUserRecord, password: string) {
  const data = await apiRequest<BackendUser>({
    method: "POST",
    url: "/users",
    data: {
      username: user.username,
      password,
      nickname: user.nickname,
      gender: user.gender,
      phone: user.phone,
      email: user.email,
      avatar: user.avatar,
      primary_department_id: user.deptId,
      role_ids: user.roleIds,
      job_ids: user.jobIds,
      status: user.status,
    },
  });
  return managedUser(data);
}

export async function updateUser(user: AdminUserRecord) {
  const data = await apiRequest<BackendUser>({
    method: "PUT",
    url: `/users/${user.id}`,
    data: {
      expected_revision: user.editRevision,
      nickname: user.nickname,
      gender: user.gender,
      phone: user.phone,
      email: user.email,
      avatar: user.avatar,
      primary_department_id: user.deptId,
      role_ids: user.roleIds,
      job_ids: user.jobIds,
    },
  });
  return managedUser(data);
}

export function setUserStatus(
  id: number,
  status: UserStatus,
  revision: string | undefined,
) {
  return apiRequest<void>({
    method: "PATCH",
    url: `/users/${id}/status`,
    data: { status, expected_revision: revision },
  });
}

export function deleteUser(id: number, revision: string | undefined) {
  return apiRequest<void>({
    params: { expected_revision: revision },
    method: "DELETE",
    url: `/users/${id}`,
  });
}

export function resetUserPassword(
  id: number,
  newPassword: string,
  revision: string | undefined,
) {
  return apiRequest<void>({
    method: "POST",
    url: `/users/${id}/reset-password`,
    data: { new_password: newPassword, expected_revision: revision },
  });
}
