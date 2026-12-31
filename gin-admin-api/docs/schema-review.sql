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

-- ===== 09  后续变更（按迁移顺序） =====

-- 迁移 00006
-- 来源 00006_jobs.sql
/*
-- 时间为 Unix 微秒，比较一律使用 MySQL 主库时钟。身份域隔离，标识与业务键区分大小写。
CREATE TABLE job_operations (
    id VARCHAR(40) PRIMARY KEY,
    domain VARCHAR(64) NOT NULL,
    subject VARCHAR(191) NOT NULL,
    action VARCHAR(64) NOT NULL,
    key_hash BINARY(32) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    rules_version SMALLINT UNSIGNED NOT NULL,
    request_id VARCHAR(128) NOT NULL,
    target VARCHAR(191) NOT NULL,
    version VARCHAR(191) NOT NULL,
    status VARCHAR(24) NOT NULL,
    result VARCHAR(191) NOT NULL DEFAULT '',
    accepted_at BIGINT NOT NULL,
    deadline BIGINT NULL,
    finished_at BIGINT NULL,
    UNIQUE KEY uq_operation (domain, subject, action, key_hash),
    KEY ix_target (domain, subject, target, accepted_at),
    KEY ix_deadline (finished_at, deadline),
    KEY ix_trace (request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 空类型为共享总并发预算。可按具体类型追加限额、暂停新受理，已受理义务继续处理。
CREATE TABLE job_limits (
    kind VARCHAR(64) PRIMARY KEY,
    concurrency INT UNSIGNED NOT NULL,
    paused BOOLEAN NOT NULL DEFAULT FALSE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
INSERT INTO job_limits (kind, concurrency) VALUES ('', 8);

-- 可领任务与当前租约。
CREATE TABLE jobs (
    id VARCHAR(40) PRIMARY KEY,
    operation_id VARCHAR(40) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    format INT UNSIGNED NOT NULL,
    target VARCHAR(191) NOT NULL,
    version VARCHAR(191) NOT NULL,
    capability VARCHAR(128) NOT NULL DEFAULT '' COMMENT '能力及资源范围，空值为通用任务',
    durable BOOLEAN NOT NULL,
    status VARCHAR(24) NOT NULL,
    result VARCHAR(191) NOT NULL DEFAULT '',
    reason VARCHAR(64) NOT NULL DEFAULT '',
    ready_at BIGINT NULL COMMENT '下一次可领时间，执行中为租约截止，暂停和终态为空',
    holder VARCHAR(40) NOT NULL DEFAULT '',
    generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    executions INT UNSIGNED NOT NULL DEFAULT 0,
    external_id VARCHAR(191) NULL COMMENT '可能已外发，只能按此标识查单',
    UNIQUE KEY uq_work (operation_id, kind, target),
    KEY ix_schedule (kind, format, capability, ready_at, id),
    KEY ix_running (status, ready_at, kind),
    CONSTRAINT fk_job_operation FOREIGN KEY (operation_id) REFERENCES job_operations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 每次领取单独保留执行和外发证据。
CREATE TABLE job_attempts (
    job_id VARCHAR(40) NOT NULL,
    generation BIGINT UNSIGNED NOT NULL,
    holder VARCHAR(40) NOT NULL,
    started_at BIGINT NOT NULL,
    execution_at BIGINT NULL COMMENT '仅实际执行占用预算，查单和空领取不计',
    intent_at BIGINT NULL,
    external_id VARCHAR(191) NULL,
    finished_at BIGINT NULL,
    outcome VARCHAR(24) NOT NULL,
    reason VARCHAR(64) NOT NULL DEFAULT '',
    PRIMARY KEY (job_id, generation),
    KEY ix_external (external_id),
    CONSTRAINT fk_attempt_job FOREIGN KEY (job_id) REFERENCES jobs(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 同事务写入的事实事件。
CREATE TABLE outbox_events (
    id VARCHAR(40) PRIMARY KEY,
    operation_id VARCHAR(40) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    format INT UNSIGNED NOT NULL,
    target VARCHAR(191) NOT NULL,
    revision BIGINT UNSIGNED NOT NULL,
    occurred_at BIGINT NOT NULL,
    UNIQUE KEY uq_fact (kind, target, revision),
    CONSTRAINT fk_event_operation FOREIGN KEY (operation_id) REFERENCES job_operations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 每个接收者独立排期，消费时短事务锁行，回滚或断开后自动释放。
CREATE TABLE event_deliveries (
    event_id VARCHAR(40) NOT NULL,
    consumer VARCHAR(64) NOT NULL,
    attempts INT UNSIGNED NOT NULL DEFAULT 0,
    ready_at BIGINT NULL,
    reason VARCHAR(64) NOT NULL DEFAULT '',
    PRIMARY KEY (event_id, consumer),
    KEY ix_delivery (consumer, ready_at, event_id),
    CONSTRAINT fk_delivery_event FOREIGN KEY (event_id) REFERENCES outbox_events(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 本地业务变更与去重回执一起提交。
CREATE TABLE event_receipts (
    event_id VARCHAR(40) NOT NULL,
    consumer VARCHAR(64) NOT NULL,
    processed_at BIGINT NOT NULL,
    PRIMARY KEY (event_id, consumer),
    CONSTRAINT fk_receipt_delivery FOREIGN KEY (event_id, consumer) REFERENCES event_deliveries(event_id, consumer)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
*/

-- 迁移 00007
-- 来源 00007_scheduler.sql
/*
-- 定义由代码注册，重启只校验定义，不覆盖启停和进度。时间使用写库 Unix 微秒。
CREATE TABLE scheduled_tasks (
    name VARCHAR(96) NOT NULL,
    scope_key VARCHAR(191) NOT NULL,
    definition_hash BINARY(32) NOT NULL,
    schedule_spec VARCHAR(128) NOT NULL,
    timezone VARCHAR(96) NOT NULL,
    misfire VARCHAR(16) NOT NULL,
    conflicted BOOLEAN NOT NULL DEFAULT FALSE COMMENT '定义冲突时所有实例停调，需显式迁移恢复',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    last_at BIGINT NULL,
    next_at BIGINT NULL COMMENT '停用期间为空，恢复时从下一周期开始',
    PRIMARY KEY (name, scope_key),
    KEY ix_due_plan (enabled, next_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 触发与实际执行分开记录。合并补偿时保留覆盖区间。
CREATE TABLE scheduled_task_runs (
    name VARCHAR(96) NOT NULL,
    scope_key VARCHAR(191) NOT NULL,
    planned_at BIGINT NOT NULL,
    range_start BIGINT NOT NULL,
    triggered_at BIGINT NOT NULL,
    trigger_reason VARCHAR(24) NOT NULL,
    worker_id VARCHAR(40) NOT NULL,
    status VARCHAR(24) NOT NULL,
    operation_id VARCHAR(40) NULL,
    finished_at BIGINT NULL,
    PRIMARY KEY (name, scope_key, planned_at),
    KEY ix_run_time (triggered_at),
    FOREIGN KEY (name, scope_key) REFERENCES scheduled_tasks(name, scope_key),
    FOREIGN KEY (operation_id) REFERENCES job_operations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 每次启动一份心跳，离线判断仅用于观测，不授予执行权。
CREATE TABLE worker_instances (
    id VARCHAR(40) PRIMARY KEY,
    version VARCHAR(96) NOT NULL,
    capabilities JSON NOT NULL,
    scheduler_role VARCHAR(24) NOT NULL,
    concurrency INT UNSIGNED NOT NULL,
    active_slots INT UNSIGNED NOT NULL,
    wake_mode VARCHAR(16) NOT NULL,
    started_at BIGINT NOT NULL,
    heartbeat_at BIGINT NOT NULL,
    heartbeat_interval BIGINT NOT NULL,
    stopped_at BIGINT NULL,
    stale_at BIGINT GENERATED ALWAYS AS (heartbeat_at + 3 * heartbeat_interval) STORED,
    KEY ix_heartbeat (heartbeat_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
*/

-- 迁移 00008
-- 来源 00008_task_center.sql
/*
-- 保留既有任务与代次。缺少准确证据的历史时间不回填。
ALTER TABLE job_operations ADD KEY ix_accept_time (accepted_at,id);
ALTER TABLE jobs
 ADD COLUMN changed_at BIGINT NULL,
 ADD COLUMN finished_at BIGINT NULL,
 ADD KEY ix_job_finish (finished_at,id),
 ADD KEY ix_job_status_finish (status,finished_at),
 ADD KEY ix_job_kind_finish (kind,finished_at);
ALTER TABLE job_attempts
 ADD COLUMN claim_reason VARCHAR(24) NULL,
 ADD KEY ix_execution (execution_at,job_id),
 ADD KEY ix_attempt_start (started_at,job_id,generation),
 ADD KEY ix_holder_time (holder,started_at);
ALTER TABLE outbox_events ADD KEY ix_event_time (occurred_at,id);
ALTER TABLE scheduled_tasks
 ADD COLUMN mode VARCHAR(24) NULL,
 ADD COLUMN job_kind VARCHAR(64) NULL,
 ADD COLUMN capability VARCHAR(128) NULL,
 ADD COLUMN management_version BIGINT UNSIGNED NOT NULL DEFAULT 0;
-- scheduled_task_runs.operation_id 复用 00007 外键索引。
ALTER TABLE worker_instances ADD COLUMN runtime_info JSON NULL;
-- 类型没有独立上限时使用无符号整型最大值，旧版领取规则仍然适用。
ALTER TABLE job_limits ADD COLUMN management_version BIGINT UNSIGNED NOT NULL DEFAULT 0;
*/

-- 迁移 00009
-- 来源 00009_task_management_actions.sql
/*
-- 管理命令、审计和人工触发历史。占位与最终结果在同一事务提交。
CREATE TABLE task_management_actions (
 id VARCHAR(40) PRIMARY KEY,
 operator_id BIGINT UNSIGNED NOT NULL,
 key_hash BINARY(32) NOT NULL,
 fingerprint BINARY(32) NOT NULL,
 rules_version INT NOT NULL DEFAULT 1,
 request_id VARCHAR(128) NOT NULL,
 action VARCHAR(32) NOT NULL,
 resource VARCHAR(32) NOT NULL,
 target_id VARCHAR(512) NOT NULL,
 reason VARCHAR(200) NOT NULL,
 before_state JSON NULL,
 after_state JSON NULL,
 source_job VARCHAR(40) NULL COMMENT '重新发起的原任务，只允许一个后继',
 operation_id VARCHAR(40) NULL,
 committed_at BIGINT NULL,
 UNIQUE KEY uq_actor_key (operator_id,key_hash),
 UNIQUE KEY uq_relaunch (source_job),
 KEY ix_action_target (resource,target_id,committed_at),
 KEY ix_action_time (committed_at,id),
 KEY ix_action_op (operation_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
*/

-- 迁移 00010
-- 来源 00010_task_center_permissions.sql
/*
-- 使用唯一键检查冲突。若下游已有同名路由或权限，停止迁移，不能接管其授权。
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (NULL,'DIRECTORY','任务中心','Tasks','/tasks','ParentView','/tasks/overview','Tickets',30,FALSE,FALSE,'ENABLED');
SET @tasks = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (@tasks,'MENU','任务概览','TasksOverview','overview','TaskCenterView','','Tickets',10,FALSE,FALSE,'ENABLED');
SET @page = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,permission_code,sort,hidden,cache,status) VALUES
  (@page,'ACTION','查看概览','task:overview',1,TRUE,FALSE,'ENABLED');
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (@tasks,'MENU','异步任务','TasksAsync','async','TaskCenterView','','Tickets',20,FALSE,FALSE,'ENABLED');
SET @page = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,permission_code,sort,hidden,cache,status) VALUES
  (@page,'ACTION','查看任务','task:list',1,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','任务详情','task:detail',2,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','重试任务','task:retry',3,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','取消操作','task:cancel',4,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','原单核对','task:reconcile',5,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','管理记录','task:action:list',6,TRUE,FALSE,'ENABLED');
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (@tasks,'MENU','定时任务','TasksSchedules','schedules','TaskCenterView','','Tickets',30,FALSE,FALSE,'ENABLED');
SET @page = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,permission_code,sort,hidden,cache,status) VALUES
  (@page,'ACTION','查看计划','task:schedule:list',1,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','启停计划','task:schedule:status',2,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','立即执行','task:schedule:trigger',3,TRUE,FALSE,'ENABLED');
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (@tasks,'MENU','执行记录','TasksExecutions','executions','TaskCenterView','','Tickets',40,FALSE,FALSE,'ENABLED');
SET @page = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,permission_code,sort,hidden,cache,status) VALUES
  (@page,'ACTION','查看执行记录','task:execution:list',1,TRUE,FALSE,'ENABLED');
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (@tasks,'MENU','事务事件','TasksEvents','events','TaskCenterView','','Tickets',50,FALSE,FALSE,'ENABLED');
SET @page = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,permission_code,sort,hidden,cache,status) VALUES
  (@page,'ACTION','查看事务事件','task:event:list',1,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','重投消费者','task:event:redeliver',2,TRUE,FALSE,'ENABLED');
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (@tasks,'MENU','Worker 实例','TasksWorkers','workers','TaskCenterView','','Tickets',60,FALSE,FALSE,'ENABLED');
SET @page = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,permission_code,sort,hidden,cache,status) VALUES
  (@page,'ACTION','查看实例','task:worker:list',1,TRUE,FALSE,'ENABLED');
INSERT INTO admin_permission_nodes (parent_id,type,title,route_name,path,component_key,redirect,icon,sort,hidden,cache,status)
VALUES (@tasks,'MENU','运行配置','TasksSettings','settings','TaskCenterView','','Tickets',70,FALSE,FALSE,'ENABLED');
SET @page = LAST_INSERT_ID();
INSERT INTO admin_permission_nodes (parent_id,type,title,permission_code,sort,hidden,cache,status) VALUES
  (@page,'ACTION','查看限额','task:limit:list',1,TRUE,FALSE,'ENABLED'),
  (@page,'ACTION','修改限额','task:limit:edit',2,TRUE,FALSE,'ENABLED');
INSERT INTO admin_role_permissions (role_id,permission_node_id)
SELECT r.id,p.id FROM admin_roles r CROSS JOIN admin_permission_nodes p
WHERE r.code='super_admin' AND (p.route_name IN ('Tasks','TasksOverview','TasksAsync','TasksSchedules','TasksExecutions','TasksEvents','TasksWorkers','TasksSettings') OR p.permission_code IN ('task:overview','task:list','task:detail','task:retry','task:cancel','task:reconcile','task:action:list','task:schedule:list','task:schedule:status','task:schedule:trigger','task:execution:list','task:event:list','task:event:redeliver','task:worker:list','task:limit:list','task:limit:edit'));
*/

-- 迁移 00011
-- 来源 00011_authorization_revision.sql
/*
-- Refuse a legacy tree where a disabled ancestor could leave an action
-- enabled. Fix the source assignments before retrying this migration.
CREATE TEMPORARY TABLE authz_tree_preflight (
  invalid_edge TINYINT NOT NULL,
  CONSTRAINT chk_no_enabled_child_of_disabled_node CHECK (invalid_edge = 0)
);
INSERT INTO authz_tree_preflight (invalid_edge)
SELECT 1 FROM admin_permission_nodes child
JOIN admin_permission_nodes parent ON child.parent_id = parent.id
WHERE child.status = 'ENABLED' AND parent.status = 'DISABLED' LIMIT 1;
DROP TEMPORARY TABLE authz_tree_preflight;

-- DDL precedes the last publication. No positive revision until all rules exist.
ALTER TABLE admin_users ADD COLUMN edit_revision BIGINT UNSIGNED NOT NULL DEFAULT 1;
CREATE TABLE admin_authz_revision (
  id TINYINT UNSIGNED PRIMARY KEY,
  revision BIGINT UNSIGNED NOT NULL,
  CONSTRAINT chk_authz_singleton CHECK (id = 1 AND revision > 0)
) ENGINE=InnoDB;

-- DDL implicitly committed the initial transaction. Resume one for the
-- projection, revision and Goose version row, committed by Goose.
START TRANSACTION;
DELETE FROM casbin_rule;
INSERT INTO casbin_rule (ptype, v0, v1)
SELECT 'p', CONCAT('role:', r.code), p.permission_code
FROM admin_role_permissions rp
JOIN admin_roles r ON r.id = rp.role_id AND r.status = 'ENABLED'
JOIN admin_permission_nodes p ON p.id = rp.permission_node_id
WHERE p.status = 'ENABLED' AND p.type = 'ACTION' AND p.permission_code IS NOT NULL;
INSERT INTO casbin_rule (ptype, v0, v1)
SELECT 'g', CONCAT('user:', u.id), CONCAT('role:', r.code)
FROM admin_user_roles ur
JOIN admin_users u ON u.id = ur.user_id AND u.status = 'ACTIVE' AND u.deleted_at IS NULL
JOIN admin_departments d ON d.id = u.primary_department_id AND d.status = 'ENABLED'
JOIN admin_roles r ON r.id = ur.role_id AND r.status = 'ENABLED';
INSERT INTO admin_authz_revision (id, revision) VALUES (1, 1);
*/
