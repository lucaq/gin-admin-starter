import { t } from "@/i18n";
import type {
  AccountSessionRecord,
  LoginLogRecord,
  SecuritySummary,
  UserProfileInput,
} from "@/types/account";
import type {
  LoginResult,
  MenuItem,
  SessionUser,
  TokenPair,
} from "@/types/menu";
import type {
  AdminUserRecord,
  DepartmentRecord,
  DictionaryItemRecord,
  DictionaryTypeRecord,
  JobRecord,
  PermissionNode,
  RoleRecord,
  UserStatus,
} from "@/types/rbac";
import { apiRequest } from "@/utils/request";
import { readSession } from "@/utils/storage";

interface BackendUserSummary {
  id: number;
  username: string;
  nickname: string;
  avatar: string;
  gender: string;
  phone: string;
  email: string;
  department: { id: number; name: string; code?: string };
  roles: Array<{ id: number; code: string; name: string; level: number }>;
  jobs: Array<{ id: number; code: string; name: string }>;
  role: string;
  roleName: string;
  super_admin: boolean;
  must_change_password: boolean;
  auth_version: number;
}

interface BackendBootstrap {
  token: string;
  tokens: TokenPair;
  user: BackendUserSummary;
  permissions: string[];
  menus: MenuItem[];
}

interface BackendMe {
  user: BackendUserSummary;
  permissions: string[];
}

interface BackendPage<T> {
  items: T[];
  total: number;
  page: number;
  page_size?: number;
  pageSize?: number;
}

interface ChangeResult<T> {
  value: T;
  projectionRebuildNeeded: boolean;
}

interface BackendUser {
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

interface BackendDepartment extends DepartmentRecord {
  children?: BackendDepartment[];
}

export interface OnlineSessionRecord {
  id: string;
  key: string;
  userId: number;
  username: string;
  nickname: string;
  department: string;
  department_code?: string;
  ipAddress: string;
  ip: string;
  address: string;
  browser: string;
  device: string;
  userAgent: string;
  loginAt: string;
  lastActiveAt: string;
  expiresAt: string;
  currentSession: boolean;
}

export interface OperationLogRecord {
  id: number;
  requestId: string;
  operatorId?: number;
  operatorName: string;
  action: string;
  resourceType: string;
  resourceId: string;
  method: string;
  route: string;
  ipAddress: string;
  result: "SUCCESS" | "FAILED";
  before?: unknown;
  after?: unknown;
  reason: string;
  createdAt: string;
}

export interface PageResult<T> {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
}

export interface CaptchaChallenge {
  captchaId: string;
  image: string;
  expiresIn: number;
}

function sessionUser(user: BackendUserSummary): SessionUser {
  return {
    id: user.id,
    username: user.username,
    nickname: user.nickname,
    avatar: user.avatar || user.nickname.slice(0, 1),
    role: user.role,
    roleName: user.roleName || user.roles.map((role) => role.name).join("、"),
    gender: user.gender || "未设置",
    phone: user.phone,
    email: user.email,
    department: user.department,
    roles: user.roles,
    jobs: user.jobs,
    superAdmin: user.super_admin,
    mustChangePassword: user.must_change_password,
    authVersion: user.auth_version,
  };
}

function managedUser(user: BackendUser): AdminUserRecord {
  return {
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

function flattenDepartments(items: BackendDepartment[]): DepartmentRecord[] {
  return items.flatMap((item) => {
    const { children = [], ...record } = item;
    return [record, ...flattenDepartments(children)];
  });
}

async function loadEveryPage<T>(path: string) {
  const result: T[] = [];
  let page = 1;
  while (true) {
    const response = await apiRequest<BackendPage<T>>({
      method: "GET",
      url: path,
      params: { page, page_size: 100 },
    });
    result.push(...response.items);
    if (result.length >= response.total || response.items.length === 0)
      return result;
    page += 1;
  }
}

export async function login(
  username: string,
  password: string,
  remember: boolean,
  captchaId: string,
  captchaAnswer: string,
) {
  const data = await apiRequest<BackendBootstrap>({
    method: "POST",
    url: "/auth/login",
    data: {
      username,
      password,
      remember,
      captcha_id: captchaId,
      captcha_answer: captchaAnswer,
    },
  });
  return { ...data, user: sessionUser(data.user) } satisfies LoginResult;
}

export async function captcha(): Promise<CaptchaChallenge> {
  const data = await apiRequest<{
    captcha_id: string;
    image: string;
    expires_in: number;
  }>({ method: "GET", url: "/auth/captcha" });
  return {
    captchaId: data.captcha_id,
    image: data.image,
    expiresIn: data.expires_in,
  };
}

export function refresh(refreshToken: string) {
  return apiRequest<TokenPair>({
    method: "POST",
    url: "/auth/refresh",
    data: { refresh_token: refreshToken },
  });
}

export function logout() {
  return apiRequest<void>({ method: "DELETE", url: "/auth/logout" });
}

export async function currentSession(saved: LoginResult): Promise<LoginResult> {
  const [me, menus] = await Promise.all([
    apiRequest<BackendMe>({ method: "GET", url: "/auth/me" }),
    apiRequest<MenuItem[]>({ method: "GET", url: "/auth/menus" }),
  ]);
  const active = readSession();
  if (
    !active ||
    active.tokens.refresh_token.split(".")[0] !==
      saved.tokens.refresh_token.split(".")[0]
  ) {
    throw new Error(t("登录状态已变更"));
  }
  return {
    ...active,
    token: active.tokens.access_token,
    user: sessionUser(me.user),
    permissions: me.permissions,
    menus,
  };
}

export function updateProfile(profile: UserProfileInput) {
  return apiRequest<void>({
    method: "PATCH",
    url: "/auth/profile",
    data: profile,
  });
}

export function changePassword(currentPassword: string, newPassword: string) {
  return apiRequest<void>({
    method: "PUT",
    url: "/auth/password",
    data: { current_password: currentPassword, new_password: newPassword },
  });
}

export async function securitySummary(): Promise<SecuritySummary> {
  const data = await apiRequest<{
    password_changed_at: string | null;
    must_change_password: boolean;
    active_sessions: number;
  }>({ method: "GET", url: "/auth/security" });
  return {
    passwordChangedAt: data.password_changed_at,
    mustChangePassword: data.must_change_password,
    activeSessions: data.active_sessions,
  };
}

export function ownSessions() {
  return apiRequest<AccountSessionRecord[]>({
    method: "GET",
    url: "/auth/sessions",
  });
}

export function revokeOwnSession(id: string) {
  return apiRequest<void>({
    method: "DELETE",
    url: `/auth/sessions/${encodeURIComponent(id)}`,
  });
}

export async function ownLoginLogs() {
  const data = await apiRequest<BackendPage<LoginLogRecord>>({
    method: "GET",
    url: "/auth/login-logs",
    params: { page: 1, page_size: 100 },
  });
  return data.items;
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

export function setUserStatus(id: number, status: UserStatus) {
  return apiRequest<void>({
    method: "PATCH",
    url: `/users/${id}/status`,
    data: { status },
  });
}

export function deleteUser(id: number) {
  return apiRequest<void>({ method: "DELETE", url: `/users/${id}` });
}

export function resetUserPassword(id: number, newPassword: string) {
  return apiRequest<void>({
    method: "POST",
    url: `/users/${id}/reset-password`,
    data: { new_password: newPassword },
  });
}

export function listRoles() {
  return loadEveryPage<RoleRecord>("/roles");
}

function rolePayload(role: RoleRecord) {
  return {
    name: role.name,
    code: role.code,
    level: role.level,
    dataScope: role.dataScope,
    deptIds: role.deptIds,
    enabled: role.enabled,
    description: role.description,
  };
}

export async function createRole(role: RoleRecord) {
  const result = await apiRequest<ChangeResult<RoleRecord>>({
    method: "POST",
    url: "/roles",
    data: rolePayload(role),
  });
  return result.value;
}

export async function updateRole(role: RoleRecord) {
  const result = await apiRequest<ChangeResult<RoleRecord>>({
    method: "PUT",
    url: `/roles/${role.id}`,
    data: rolePayload(role),
  });
  return result.value;
}

export async function replaceRolePermissions(
  id: number,
  permissionIds: number[],
) {
  const result = await apiRequest<ChangeResult<RoleRecord>>({
    method: "PUT",
    url: `/roles/${id}/permissions`,
    data: { permissionIds },
  });
  return result.value;
}

export function deleteRole(id: number) {
  return apiRequest<ChangeResult<Record<string, never>>>({
    method: "DELETE",
    url: `/roles/${id}`,
  });
}

export function listPermissionNodes() {
  return apiRequest<PermissionNode[]>({
    method: "GET",
    url: "/permission-nodes",
    params: { includeDisabled: true },
  });
}

function permissionPayload(node: PermissionNode) {
  return {
    parentId: node.parentId,
    type: node.type,
    title: node.title,
    name: node.name ?? "",
    path: node.path ?? "",
    component: node.component ?? "",
    redirect: node.redirect ?? "",
    icon: node.icon ?? "",
    permission: node.permission ?? "",
    sort: node.sort,
    hidden: node.hidden,
    cache: node.cache,
    enabled: node.enabled,
  };
}

export async function createPermissionNode(node: PermissionNode) {
  const result = await apiRequest<ChangeResult<PermissionNode>>({
    method: "POST",
    url: "/permission-nodes",
    data: permissionPayload(node),
  });
  return result.value;
}

export async function updatePermissionNode(node: PermissionNode) {
  const result = await apiRequest<ChangeResult<PermissionNode>>({
    method: "PUT",
    url: `/permission-nodes/${node.id}`,
    data: permissionPayload(node),
  });
  return result.value;
}

export function deletePermissionNode(id: number) {
  return apiRequest<ChangeResult<Record<string, never>>>({
    method: "DELETE",
    url: `/permission-nodes/${id}`,
  });
}

export async function listDepartments() {
  return flattenDepartments(
    await apiRequest<BackendDepartment[]>({
      method: "GET",
      url: "/departments",
    }),
  );
}

function departmentPayload(department: DepartmentRecord) {
  return {
    parentId: department.parentId,
    code: department.code,
    name: department.name,
    sort: department.sort,
    enabled: department.enabled,
  };
}

export function createDepartment(department: DepartmentRecord) {
  return apiRequest<DepartmentRecord>({
    method: "POST",
    url: "/departments",
    data: departmentPayload(department),
  });
}

export function updateDepartment(department: DepartmentRecord) {
  return apiRequest<DepartmentRecord>({
    method: "PUT",
    url: `/departments/${department.id}`,
    data: departmentPayload(department),
  });
}

export function deleteDepartment(id: number) {
  return apiRequest<void>({ method: "DELETE", url: `/departments/${id}` });
}

export function listJobs() {
  return loadEveryPage<JobRecord>("/jobs");
}

function jobPayload(job: JobRecord) {
  return {
    code: job.code,
    name: job.name,
    sort: job.sort,
    enabled: job.enabled,
    description: job.description,
  };
}

export function createJob(job: JobRecord) {
  return apiRequest<JobRecord>({
    method: "POST",
    url: "/jobs",
    data: jobPayload(job),
  });
}

export function updateJob(job: JobRecord) {
  return apiRequest<JobRecord>({
    method: "PUT",
    url: `/jobs/${job.id}`,
    data: jobPayload(job),
  });
}

export function setJobStatus(id: number, enabled: boolean) {
  return apiRequest<void>({
    method: "PATCH",
    url: `/jobs/${id}/status`,
    data: { enabled },
  });
}

export function deleteJob(id: number) {
  return apiRequest<void>({ method: "DELETE", url: `/jobs/${id}` });
}

export function listDictionaryTypes() {
  return apiRequest<DictionaryTypeRecord[]>({
    method: "GET",
    url: "/dictionaries",
  });
}

function dictionaryTypePayload(record: DictionaryTypeRecord) {
  return {
    code: record.code,
    name: record.name,
    enabled: record.enabled,
    description: record.description,
  };
}

export function createDictionaryType(record: DictionaryTypeRecord) {
  return apiRequest<DictionaryTypeRecord>({
    method: "POST",
    url: "/dictionaries",
    data: dictionaryTypePayload(record),
  });
}

export function updateDictionaryType(record: DictionaryTypeRecord) {
  return apiRequest<DictionaryTypeRecord>({
    method: "PUT",
    url: `/dictionaries/${record.id}`,
    data: dictionaryTypePayload(record),
  });
}

export function deleteDictionaryType(id: number) {
  return apiRequest<void>({ method: "DELETE", url: `/dictionaries/${id}` });
}

export function listDictionaryItems(typeId: number) {
  return apiRequest<DictionaryItemRecord[]>({
    method: "GET",
    url: `/dictionaries/${typeId}/items`,
    params: { includeDisabled: true },
  });
}

export function dictionaryValues(code: string) {
  return apiRequest<DictionaryItemRecord[]>({
    method: "GET",
    url: `/dictionaries/values/${encodeURIComponent(code)}`,
  });
}

function dictionaryItemPayload(record: DictionaryItemRecord) {
  return {
    label: record.label,
    value: record.value,
    sort: record.sort,
    color: record.color,
    default: record.default,
    enabled: record.enabled,
    description: record.description,
  };
}

export function createDictionaryItem(record: DictionaryItemRecord) {
  return apiRequest<DictionaryItemRecord>({
    method: "POST",
    url: `/dictionaries/${record.typeId}/items`,
    data: dictionaryItemPayload(record),
  });
}

export function updateDictionaryItem(record: DictionaryItemRecord) {
  return apiRequest<DictionaryItemRecord>({
    method: "PUT",
    url: `/dictionary-items/${record.id}`,
    data: dictionaryItemPayload(record),
  });
}

export function deleteDictionaryItem(id: number) {
  return apiRequest<void>({
    method: "DELETE",
    url: `/dictionary-items/${id}`,
  });
}

export async function onlineSessions(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
}) {
  const data = await apiRequest<BackendPage<OnlineSessionRecord>>({
    method: "GET",
    url: "/sessions",
    params: {
      keyword: params.keyword,
      page: params.page,
      page_size: params.pageSize,
    },
  });
  return {
    items: data.items,
    total: data.total,
    page: data.page,
    pageSize: data.page_size ?? data.pageSize ?? 20,
  } satisfies PageResult<OnlineSessionRecord>;
}

export function forceLogout(id: string) {
  return apiRequest<void>({
    method: "DELETE",
    url: `/sessions/${encodeURIComponent(id)}`,
  });
}

export async function operationLogs(params: {
  keyword?: string;
  result?: string;
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
}) {
  const data = await apiRequest<BackendPage<OperationLogRecord>>({
    method: "GET",
    url: "/operation-logs",
    params: { ...params, page_size: params.pageSize },
  });
  return {
    items: data.items,
    total: data.total,
    page: data.page,
    pageSize: data.page_size ?? data.pageSize ?? 20,
  } satisfies PageResult<OperationLogRecord>;
}
