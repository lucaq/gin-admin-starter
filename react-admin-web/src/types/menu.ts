export interface MenuMeta {
  title: string;
  icon?: string;
  hidden?: boolean;
  affix?: boolean;
  permissions?: string[];
  breadcrumb?: boolean;
  noCache?: boolean;
}

export interface MenuItem {
  id?: number;
  parentId?: number;
  path: string;
  name: string;
  component: string;
  redirect?: string;
  meta: MenuMeta;
  children?: MenuItem[];
}

export interface SessionUser {
  id: number;
  username: string;
  nickname: string;
  avatar: string;
  role: string;
  roleName: string;
  gender: string;
  phone: string;
  email: string;
  department: DepartmentSummary;
  roles: RoleSummary[];
  jobs: JobSummary[];
  superAdmin: boolean;
  mustChangePassword: boolean;
  authVersion: number;
}

export interface DepartmentSummary {
  id: number;
  code?: string;
  name: string;
}

export interface RoleSummary {
  id: number;
  code: string;
  name: string;
  level: number;
}

export interface JobSummary {
  id: number;
  code: string;
  name: string;
}

export interface TokenPair {
  access_token: string;
  refresh_token: string;
  token_type: string;
  expires_at: string;
  expires_in: number;
}

export interface LoginResult {
  token: string;
  tokens: TokenPair;
  user: SessionUser;
  permissions: string[];
  menus: MenuItem[];
}
