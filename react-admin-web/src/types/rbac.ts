export type PermissionNodeType = "directory" | "menu" | "action";
export type DataScope =
  "ALL" | "DEPT" | "DEPT_AND_CHILDREN" | "SELF" | "CUSTOM";
export type UserStatus = "ACTIVE" | "DISABLED" | "LOCKED" | "LEFT";

export interface DictionaryTypeRecord {
  id: number;
  code: string;
  name: string;
  enabled: boolean;
  system: boolean;
  description: string;
  createdAt: string;
  updatedAt: string;
}

export interface DictionaryItemRecord {
  id: number;
  typeId: number;
  label: string;
  value: string;
  sort: number;
  color: string;
  default: boolean;
  enabled: boolean;
  description: string;
  createdAt: string;
  updatedAt: string;
}

export interface PermissionNode {
  id: number;
  parentId: number;
  type: PermissionNodeType;
  title: string;
  name?: string;
  path?: string;
  component?: string;
  redirect?: string;
  icon?: string;
  permission?: string;
  sort: number;
  hidden: boolean;
  cache: boolean;
  enabled: boolean;
}

export interface RoleRecord {
  id: number;
  name: string;
  code: string;
  level: number;
  dataScope: DataScope;
  deptIds: number[];
  permissionIds: number[];
  enabled: boolean;
  system: boolean;
  manageable: boolean;
  assignable: boolean;
  description: string;
  createdAt: string;
}

export interface AdminUserRecord {
  editRevision?: string;
  id: number;
  username: string;
  nickname: string;
  gender: string;
  phone: string;
  email: string;
  deptId: number;
  jobIds: number[];
  roleIds: number[];
  status: UserStatus;
  enabled: boolean;
  avatar: string;
  isSuperAdmin: boolean;
  mustChangePassword: boolean;
  manageable: boolean;
  departmentName: string;
  departmentCode?: string;
  roleSummaries?: Array<{ id: number; code: string; name: string }>;
  jobSummaries?: Array<{ id: number; code: string; name: string }>;
  roleNames: string[];
  jobNames: string[];
  lastLoginAt?: string;
  createdAt: string;
}

export interface DepartmentRecord {
  id: number;
  parentId: number;
  code: string;
  name: string;
  sort: number;
  enabled: boolean;
  manageable: boolean;
  canCreateChild: boolean;
  createdAt: string;
}

export interface JobRecord {
  id: number;
  name: string;
  code: string;
  sort: number;
  enabled: boolean;
  description: string;
  createdAt: string;
}

export interface RbacState {
  users: AdminUserRecord[];
  roles: RoleRecord[];
  departments: DepartmentRecord[];
  jobs: JobRecord[];
  permissionNodes: PermissionNode[];
}

export interface PermissionTreeNode extends PermissionNode {
  children?: PermissionTreeNode[];
}
