-- MySQL 新库初始化总览（仅供审阅和导出，禁止直接导入或取消注释执行）
-- 在后端目录运行 make schema-review 重新生成。请勿手改。
-- 初始化和升级统一使用 make migrate-up。只有迁移命令会记录 Goose 版本。

-- 关系速览
--   员工归属一个主部门，可兼任多个岗位。角色决定员工的权限和数据范围。
--   后台会话和审计日志关联员工。前台会员使用独立账号。
--   先列出表结构，再列出初始数据。每个 SQL 块上方标明源迁移文件。

-- ===== 01  后台组织 =====

-- 部门树。parent_id 指向上级部门，根部门没有上级。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_departments (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  parent_id BIGINT UNSIGNED NULL,
  code VARCHAR(64) NOT NULL,
  name VARCHAR(100) NOT NULL,
  sort INT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_departments_code (code),
  KEY idx_admin_departments_parent_id (parent_id),
  KEY idx_admin_departments_status (status),
  CONSTRAINT fk_admin_departments_parent FOREIGN KEY (parent_id) REFERENCES admin_departments (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT chk_admin_departments_status CHECK (status IN ('ENABLED', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 岗位目录。岗位可分配给多名员工。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_jobs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  code VARCHAR(64) NOT NULL,
  name VARCHAR(100) NOT NULL,
  sort INT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL,
  description VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_jobs_code (code),
  KEY idx_admin_jobs_status (status),
  CONSTRAINT chk_admin_jobs_status CHECK (status IN ('ENABLED', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- ===== 02  后台员工 =====

-- 员工账号。主部门必填，同时记录账号状态、登录锁定和软删除时间。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_users (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  username VARCHAR(64) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  nickname VARCHAR(64) NOT NULL,
  gender VARCHAR(16) NOT NULL DEFAULT '',
  phone VARCHAR(32) NOT NULL DEFAULT '',
  email VARCHAR(191) NOT NULL DEFAULT '',
  avatar VARCHAR(500) NOT NULL DEFAULT '',
  primary_department_id BIGINT UNSIGNED NOT NULL,
  status VARCHAR(16) NOT NULL,
  is_super_admin BOOLEAN NOT NULL DEFAULT FALSE,
  failed_login_count INT UNSIGNED NOT NULL DEFAULT 0,
  locked_until DATETIME(6) NULL,
  password_changed_at DATETIME(6) NULL,
  must_change_password BOOLEAN NOT NULL DEFAULT TRUE,
  auth_version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  last_login_at DATETIME(6) NULL,
  created_by BIGINT UNSIGNED NULL,
  updated_by BIGINT UNSIGNED NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  deleted_at DATETIME(6) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_users_username (username),
  KEY idx_admin_users_department (primary_department_id),
  KEY idx_admin_users_status (status),
  KEY idx_admin_users_deleted_at (deleted_at),
  CONSTRAINT fk_admin_users_department FOREIGN KEY (primary_department_id) REFERENCES admin_departments (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT chk_admin_users_status CHECK (status IN ('ACTIVE', 'DISABLED', 'LOCKED', 'LEFT'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 员工与岗位的多对多关系。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_user_jobs (
  user_id BIGINT UNSIGNED NOT NULL,
  job_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (user_id, job_id),
  KEY idx_admin_user_jobs_job (job_id, user_id),
  CONSTRAINT fk_admin_user_jobs_user FOREIGN KEY (user_id) REFERENCES admin_users (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_user_jobs_job FOREIGN KEY (job_id) REFERENCES admin_jobs (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- ===== 03  角色与权限（RBAC） =====

-- 角色级别和数据范围。CUSTOM 对应下方的自定义部门范围。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_roles (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  code VARCHAR(64) NOT NULL,
  name VARCHAR(100) NOT NULL,
  level INT UNSIGNED NOT NULL,
  data_scope VARCHAR(32) NOT NULL,
  status VARCHAR(16) NOT NULL,
  is_system BOOLEAN NOT NULL DEFAULT FALSE,
  description VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_roles_code (code),
  KEY idx_admin_roles_level (level),
  KEY idx_admin_roles_status (status),
  CONSTRAINT chk_admin_roles_status CHECK (status IN ('ENABLED', 'DISABLED')),
  CONSTRAINT chk_admin_roles_data_scope CHECK (data_scope IN ('ALL', 'DEPT', 'DEPT_AND_CHILDREN', 'SELF', 'CUSTOM'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 权限树。目录和菜单定义路由，操作节点以 permission_code 标识按钮权限。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_permission_nodes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  parent_id BIGINT UNSIGNED NULL,
  type VARCHAR(16) NOT NULL,
  title VARCHAR(100) NOT NULL,
  permission_code VARCHAR(100) NULL,
  route_name VARCHAR(100) NULL,
  path VARCHAR(255) NOT NULL DEFAULT '',
  component_key VARCHAR(100) NOT NULL DEFAULT '',
  redirect VARCHAR(255) NOT NULL DEFAULT '',
  icon VARCHAR(100) NOT NULL DEFAULT '',
  sort INT NOT NULL DEFAULT 0,
  hidden BOOLEAN NOT NULL DEFAULT FALSE,
  cache BOOLEAN NOT NULL DEFAULT FALSE,
  status VARCHAR(16) NOT NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_permission_nodes_permission_code (permission_code),
  UNIQUE KEY uk_admin_permission_nodes_route_name (route_name),
  KEY idx_admin_permission_nodes_parent_id (parent_id),
  KEY idx_admin_permission_nodes_type (type),
  KEY idx_admin_permission_nodes_status (status),
  CONSTRAINT fk_admin_permission_nodes_parent FOREIGN KEY (parent_id) REFERENCES admin_permission_nodes (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT chk_admin_permission_nodes_type CHECK (type IN ('DIRECTORY', 'MENU', 'ACTION')),
  CONSTRAINT chk_admin_permission_nodes_status CHECK (status IN ('ENABLED', 'DISABLED')),
  CONSTRAINT chk_admin_permission_nodes_shape CHECK (
    (type = 'ACTION' AND permission_code IS NOT NULL AND permission_code <> '' AND route_name IS NULL AND path = '' AND component_key = '') OR
    (type = 'MENU' AND permission_code IS NULL AND route_name IS NOT NULL AND route_name <> '' AND path <> '' AND component_key <> '') OR
    (type = 'DIRECTORY' AND permission_code IS NULL AND route_name IS NOT NULL AND route_name <> '' AND path <> '' AND component_key = 'ParentView')
  )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 员工可以拥有多个角色。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_user_roles (
  user_id BIGINT UNSIGNED NOT NULL,
  role_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (user_id, role_id),
  KEY idx_admin_user_roles_role (role_id, user_id),
  CONSTRAINT fk_admin_user_roles_user FOREIGN KEY (user_id) REFERENCES admin_users (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_user_roles_role FOREIGN KEY (role_id) REFERENCES admin_roles (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 角色获授的目录、菜单和操作节点。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_role_permissions (
  role_id BIGINT UNSIGNED NOT NULL,
  permission_node_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (role_id, permission_node_id),
  KEY idx_admin_role_permissions_node (permission_node_id, role_id),
  CONSTRAINT fk_admin_role_permissions_role FOREIGN KEY (role_id) REFERENCES admin_roles (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_role_permissions_node FOREIGN KEY (permission_node_id) REFERENCES admin_permission_nodes (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 自定义数据范围内，角色可以访问的部门。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_role_scope_departments (
  role_id BIGINT UNSIGNED NOT NULL,
  department_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (role_id, department_id),
  KEY idx_admin_role_scope_departments_dept (department_id, role_id),
  CONSTRAINT fk_admin_role_scope_departments_role FOREIGN KEY (role_id) REFERENCES admin_roles (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_role_scope_departments_dept FOREIGN KEY (department_id) REFERENCES admin_departments (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- Casbin 策略表。可根据员工角色和角色权限重建。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE casbin_rule (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  ptype VARCHAR(100) NOT NULL,
  v0 VARCHAR(100) NOT NULL DEFAULT '',
  v1 VARCHAR(100) NOT NULL DEFAULT '',
  v2 VARCHAR(100) NOT NULL DEFAULT '',
  v3 VARCHAR(100) NOT NULL DEFAULT '',
  v4 VARCHAR(100) NOT NULL DEFAULT '',
  v5 VARCHAR(100) NOT NULL DEFAULT '',
  PRIMARY KEY (id),
  UNIQUE KEY uk_casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- ===== 04  后台会话 =====

-- 按员工记录会话、刷新令牌摘要、过期和撤销时间。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_sessions (
  id CHAR(36) NOT NULL,
  family_id CHAR(36) NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  refresh_token_hash CHAR(64) NOT NULL,
  auth_version BIGINT UNSIGNED NOT NULL,
  device VARCHAR(255) NOT NULL DEFAULT '',
  ip_address VARCHAR(64) NOT NULL DEFAULT '',
  user_agent VARCHAR(500) NOT NULL DEFAULT '',
  expires_at DATETIME(6) NOT NULL,
  last_seen_at DATETIME(6) NOT NULL,
  revoked_at DATETIME(6) NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_sessions_refresh_hash (refresh_token_hash),
  KEY idx_admin_sessions_family (family_id),
  KEY idx_admin_sessions_user (user_id),
  KEY idx_admin_sessions_expires_at (expires_at),
  CONSTRAINT fk_admin_sessions_user FOREIGN KEY (user_id) REFERENCES admin_users (id) ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- ===== 05  后台审计 =====

-- 登录结果。未匹配到员工时也能记录用户名和失败原因。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_login_logs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NULL,
  username VARCHAR(64) NOT NULL,
  ip_address VARCHAR(64) NOT NULL DEFAULT '',
  location VARCHAR(255) NOT NULL DEFAULT '',
  device VARCHAR(255) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL,
  message VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  KEY idx_admin_login_logs_user (user_id),
  KEY idx_admin_login_logs_username (username),
  KEY idx_admin_login_logs_status (status),
  KEY idx_admin_login_logs_created_at (created_at),
  CONSTRAINT fk_admin_login_logs_user FOREIGN KEY (user_id) REFERENCES admin_users (id) ON DELETE SET NULL ON UPDATE RESTRICT,
  CONSTRAINT chk_admin_login_logs_status CHECK (status IN ('SUCCESS', 'FAILED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 按请求追踪操作人、资源、变更前后内容和操作结果。
-- 来源 00001_admin_system.sql
/*
CREATE TABLE admin_operation_logs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  request_id VARCHAR(128) NOT NULL,
  operator_id BIGINT UNSIGNED NULL,
  operator_name VARCHAR(64) NOT NULL DEFAULT '',
  action VARCHAR(100) NOT NULL,
  resource_type VARCHAR(100) NOT NULL DEFAULT '',
  resource_id VARCHAR(100) NOT NULL DEFAULT '',
  method VARCHAR(16) NOT NULL,
  route VARCHAR(255) NOT NULL,
  ip_address VARCHAR(64) NOT NULL DEFAULT '',
  result VARCHAR(16) NOT NULL,
  before_json JSON NULL,
  after_json JSON NULL,
  reason VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  KEY idx_admin_operation_logs_request (request_id),
  KEY idx_admin_operation_logs_operator (operator_id),
  KEY idx_admin_operation_logs_action (action),
  KEY idx_admin_operation_logs_result (result),
  KEY idx_admin_operation_logs_created_at (created_at),
  CONSTRAINT fk_admin_operation_logs_operator FOREIGN KEY (operator_id) REFERENCES admin_users (id) ON DELETE SET NULL ON UPDATE RESTRICT,
  CONSTRAINT chk_admin_operation_logs_result CHECK (result IN ('SUCCESS', 'FAILED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- ===== 06  数据字典 =====

-- 字典类型。业务通过唯一编码查找一组选项。
-- 来源 00004_dictionaries.sql
/*
CREATE TABLE admin_dictionary_types (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  code VARCHAR(64) NOT NULL,
  name VARCHAR(100) NOT NULL,
  status VARCHAR(16) NOT NULL,
  is_system BOOLEAN NOT NULL DEFAULT FALSE,
  description VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_dictionary_types_code (code),
  KEY idx_admin_dictionary_types_status (status),
  CONSTRAINT chk_admin_dictionary_types_status CHECK (status IN ('ENABLED', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- 字典选项。同一类型内取值唯一，可设置排序、颜色和默认项。
-- 来源 00004_dictionaries.sql
/*
CREATE TABLE admin_dictionary_items (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  type_id BIGINT UNSIGNED NOT NULL,
  label VARCHAR(100) NOT NULL,
  value VARCHAR(100) NOT NULL,
  sort INT NOT NULL DEFAULT 0,
  color VARCHAR(32) NOT NULL DEFAULT '',
  is_default BOOLEAN NOT NULL DEFAULT FALSE,
  status VARCHAR(16) NOT NULL,
  description VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_admin_dictionary_items_value (type_id, value),
  KEY idx_admin_dictionary_items_type_sort (type_id, sort, id),
  KEY idx_admin_dictionary_items_status (status),
  CONSTRAINT fk_admin_dictionary_items_type FOREIGN KEY (type_id) REFERENCES admin_dictionary_types (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT chk_admin_dictionary_items_status CHECK (status IN ('ENABLED', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- ===== 07  前台会员 =====

-- 会员账号独立于后台员工。会员会话只保存在 Redis。
-- 来源 00005_app_members.sql
/*
CREATE TABLE app_members (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  username VARCHAR(64) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  UNIQUE KEY uk_app_members_username (username),
  CONSTRAINT chk_app_members_status CHECK (status IN ('ACTIVE','DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
*/

-- ===== 08  初始数据（按迁移顺序） =====

-- 示例组织、岗位、超级管理员角色、工作台和系统管理权限。首个员工账号由 admin bootstrap 创建。
-- 来源 00002_system_seed.sql
/*
INSERT INTO admin_departments (code, name, sort, status)
VALUES ('example-org', '示例组织', 0, 'ENABLED')
ON DUPLICATE KEY UPDATE code = VALUES(code);

INSERT INTO admin_jobs (code, name, sort, status, description)
VALUES ('system-admin', '系统管理员', 0, 'ENABLED', '受保护的系统初始化岗位')
ON DUPLICATE KEY UPDATE code = VALUES(code);

INSERT INTO admin_roles (code, name, level, data_scope, status, is_system, description)
VALUES ('super_admin', '超级管理员', 1, 'ALL', 'ENABLED', TRUE, '模板受保护的超级管理员角色')
ON DUPLICATE KEY UPDATE code = VALUES(code);

INSERT INTO admin_permission_nodes
  (parent_id, type, title, route_name, path, component_key, redirect, icon, sort, hidden, cache, status)
VALUES
  (NULL, 'MENU', '工作台', 'Dashboard', '/dashboard', 'DashboardView', '', 'DataBoard', 0, FALSE, TRUE, 'ENABLED'),
  (NULL, 'DIRECTORY', '系统管理', 'System', '/system', 'ParentView', '/system/users', 'Setting', 10, FALSE, FALSE, 'ENABLED')
ON DUPLICATE KEY UPDATE route_name = VALUES(route_name);

SET @system_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'System');

INSERT INTO admin_permission_nodes
  (parent_id, type, title, route_name, path, component_key, redirect, icon, sort, hidden, cache, status)
VALUES
  (@system_id, 'MENU', '用户管理', 'SystemUsers', 'users', 'UserView', '', 'User', 10, FALSE, TRUE, 'ENABLED'),
  (@system_id, 'MENU', '角色管理', 'SystemRoles', 'roles', 'RoleView', '', 'UserFilled', 20, FALSE, TRUE, 'ENABLED'),
  (@system_id, 'MENU', '菜单管理', 'SystemMenus', 'menus', 'MenuView', '', 'Menu', 30, FALSE, TRUE, 'ENABLED'),
  (@system_id, 'MENU', '部门管理', 'SystemDepartments', 'departments', 'DepartmentView', '', 'OfficeBuilding', 40, FALSE, TRUE, 'ENABLED'),
  (@system_id, 'MENU', '岗位管理', 'SystemJobs', 'jobs', 'JobView', '', 'Postcard', 50, FALSE, TRUE, 'ENABLED')
ON DUPLICATE KEY UPDATE route_name = VALUES(route_name);

SET @users_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'SystemUsers');
SET @roles_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'SystemRoles');
SET @menus_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'SystemMenus');
SET @departments_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'SystemDepartments');
SET @jobs_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'SystemJobs');

INSERT INTO admin_permission_nodes
  (parent_id, type, title, permission_code, sort, hidden, cache, status)
VALUES
  (@users_id, 'ACTION', '用户查询', 'user:list', 1, TRUE, FALSE, 'ENABLED'),
  (@users_id, 'ACTION', '用户新增', 'user:add', 2, TRUE, FALSE, 'ENABLED'),
  (@users_id, 'ACTION', '用户编辑', 'user:edit', 3, TRUE, FALSE, 'ENABLED'),
  (@users_id, 'ACTION', '用户删除', 'user:del', 4, TRUE, FALSE, 'ENABLED'),
  (@users_id, 'ACTION', '重置密码', 'user:reset', 5, TRUE, FALSE, 'ENABLED'),
  (@roles_id, 'ACTION', '角色查询', 'roles:list', 1, TRUE, FALSE, 'ENABLED'),
  (@roles_id, 'ACTION', '角色新增', 'roles:add', 2, TRUE, FALSE, 'ENABLED'),
  (@roles_id, 'ACTION', '角色编辑', 'roles:edit', 3, TRUE, FALSE, 'ENABLED'),
  (@roles_id, 'ACTION', '角色删除', 'roles:del', 4, TRUE, FALSE, 'ENABLED'),
  (@menus_id, 'ACTION', '菜单查询', 'menu:list', 1, TRUE, FALSE, 'ENABLED'),
  (@menus_id, 'ACTION', '菜单新增', 'menu:add', 2, TRUE, FALSE, 'ENABLED'),
  (@menus_id, 'ACTION', '菜单编辑', 'menu:edit', 3, TRUE, FALSE, 'ENABLED'),
  (@menus_id, 'ACTION', '菜单删除', 'menu:del', 4, TRUE, FALSE, 'ENABLED'),
  (@departments_id, 'ACTION', '部门查询', 'dept:list', 1, TRUE, FALSE, 'ENABLED'),
  (@departments_id, 'ACTION', '部门新增', 'dept:add', 2, TRUE, FALSE, 'ENABLED'),
  (@departments_id, 'ACTION', '部门编辑', 'dept:edit', 3, TRUE, FALSE, 'ENABLED'),
  (@departments_id, 'ACTION', '部门删除', 'dept:del', 4, TRUE, FALSE, 'ENABLED'),
  (@jobs_id, 'ACTION', '岗位查询', 'job:list', 1, TRUE, FALSE, 'ENABLED'),
  (@jobs_id, 'ACTION', '岗位新增', 'job:add', 2, TRUE, FALSE, 'ENABLED'),
  (@jobs_id, 'ACTION', '岗位编辑', 'job:edit', 3, TRUE, FALSE, 'ENABLED'),
  (@jobs_id, 'ACTION', '岗位删除', 'job:del', 4, TRUE, FALSE, 'ENABLED')
ON DUPLICATE KEY UPDATE permission_code = VALUES(permission_code);

SET @super_admin_role_id = (SELECT id FROM admin_roles WHERE code = 'super_admin');
INSERT IGNORE INTO admin_role_permissions (role_id, permission_node_id)
SELECT @super_admin_role_id, id FROM admin_permission_nodes;
*/

-- 系统监控目录、在线用户和操作日志菜单，以及对应的超级管理员授权。
-- 来源 00003_monitoring_permissions.sql
/*
INSERT INTO admin_permission_nodes
  (parent_id, type, title, route_name, path, component_key, redirect, icon, sort, hidden, cache, status)
VALUES
  (NULL, 'DIRECTORY', '系统监控', 'Monitor', '/monitor', 'ParentView', '/monitor/online', 'Monitor', 20, FALSE, FALSE, 'ENABLED')
ON DUPLICATE KEY UPDATE route_name = VALUES(route_name);

SET @monitor_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'Monitor');

INSERT INTO admin_permission_nodes
  (parent_id, type, title, route_name, path, component_key, redirect, icon, sort, hidden, cache, status)
VALUES
  (@monitor_id, 'MENU', '在线用户', 'OnlineUsers', 'online', 'OnlineView', '', 'Connection', 10, FALSE, FALSE, 'ENABLED'),
  (@monitor_id, 'MENU', '操作日志', 'OperationLogs', 'operation-logs', 'OperationLogView', '', 'Tickets', 20, FALSE, FALSE, 'ENABLED')
ON DUPLICATE KEY UPDATE route_name = VALUES(route_name);

SET @online_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'OnlineUsers');
SET @operation_logs_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'OperationLogs');

INSERT INTO admin_permission_nodes
  (parent_id, type, title, permission_code, sort, hidden, cache, status)
VALUES
  (@online_id, 'ACTION', '在线会话管理', 'online:kick', 1, TRUE, FALSE, 'ENABLED'),
  (@operation_logs_id, 'ACTION', '操作日志查询', 'log:list', 1, TRUE, FALSE, 'ENABLED')
ON DUPLICATE KEY UPDATE permission_code = VALUES(permission_code);

SET @super_admin_role_id = (SELECT id FROM admin_roles WHERE code = 'super_admin');
INSERT IGNORE INTO admin_role_permissions (role_id, permission_node_id)
SELECT @super_admin_role_id, id
FROM admin_permission_nodes
WHERE route_name IN ('Monitor', 'OnlineUsers', 'OperationLogs')
   OR permission_code IN ('online:kick', 'log:list');
*/

-- 用户性别字典、系统管理下的字典菜单和操作权限，以及对应的超级管理员授权。
-- 来源 00004_dictionaries.sql
/*
INSERT INTO admin_dictionary_types (code, name, status, is_system, description)
VALUES ('sys_user_gender', '用户性别', 'ENABLED', TRUE, '用户资料和用户管理共用的性别选项')
ON DUPLICATE KEY UPDATE code = VALUES(code);

SET @gender_type_id = (SELECT id FROM admin_dictionary_types WHERE code = 'sys_user_gender');
INSERT INTO admin_dictionary_items
  (type_id, label, value, sort, color, is_default, status, description)
VALUES
  (@gender_type_id, '男', '男', 10, '#409EFF', FALSE, 'ENABLED', ''),
  (@gender_type_id, '女', '女', 20, '#E66AA2', FALSE, 'ENABLED', ''),
  (@gender_type_id, '未设置', '未设置', 30, '#909399', TRUE, 'ENABLED', '')
ON DUPLICATE KEY UPDATE value = VALUES(value);

SET @system_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'System');
INSERT INTO admin_permission_nodes
  (parent_id, type, title, route_name, path, component_key, redirect, icon, sort, hidden, cache, status)
VALUES
  (@system_id, 'MENU', '字典管理', 'SystemDictionaries', 'dictionaries', 'DictionaryView', '', 'Collection', 60, FALSE, TRUE, 'ENABLED')
ON DUPLICATE KEY UPDATE route_name = VALUES(route_name);

SET @dictionaries_id = (SELECT id FROM admin_permission_nodes WHERE route_name = 'SystemDictionaries');
INSERT INTO admin_permission_nodes
  (parent_id, type, title, permission_code, sort, hidden, cache, status)
VALUES
  (@dictionaries_id, 'ACTION', '字典查询', 'dict:list', 1, TRUE, FALSE, 'ENABLED'),
  (@dictionaries_id, 'ACTION', '字典新增', 'dict:add', 2, TRUE, FALSE, 'ENABLED'),
  (@dictionaries_id, 'ACTION', '字典编辑', 'dict:edit', 3, TRUE, FALSE, 'ENABLED'),
  (@dictionaries_id, 'ACTION', '字典删除', 'dict:del', 4, TRUE, FALSE, 'ENABLED')
ON DUPLICATE KEY UPDATE permission_code = VALUES(permission_code);

SET @super_admin_role_id = (SELECT id FROM admin_roles WHERE code = 'super_admin');
INSERT IGNORE INTO admin_role_permissions (role_id, permission_node_id)
SELECT @super_admin_role_id, id
FROM admin_permission_nodes
WHERE route_name = 'SystemDictionaries'
   OR permission_code IN ('dict:list', 'dict:add', 'dict:edit', 'dict:del');
*/
