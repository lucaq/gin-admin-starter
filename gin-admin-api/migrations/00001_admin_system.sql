-- +goose Up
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

CREATE TABLE admin_user_roles (
  user_id BIGINT UNSIGNED NOT NULL,
  role_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (user_id, role_id),
  KEY idx_admin_user_roles_role (role_id, user_id),
  CONSTRAINT fk_admin_user_roles_user FOREIGN KEY (user_id) REFERENCES admin_users (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_user_roles_role FOREIGN KEY (role_id) REFERENCES admin_roles (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE admin_user_jobs (
  user_id BIGINT UNSIGNED NOT NULL,
  job_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (user_id, job_id),
  KEY idx_admin_user_jobs_job (job_id, user_id),
  CONSTRAINT fk_admin_user_jobs_user FOREIGN KEY (user_id) REFERENCES admin_users (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_user_jobs_job FOREIGN KEY (job_id) REFERENCES admin_jobs (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE admin_role_permissions (
  role_id BIGINT UNSIGNED NOT NULL,
  permission_node_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (role_id, permission_node_id),
  KEY idx_admin_role_permissions_node (permission_node_id, role_id),
  CONSTRAINT fk_admin_role_permissions_role FOREIGN KEY (role_id) REFERENCES admin_roles (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_role_permissions_node FOREIGN KEY (permission_node_id) REFERENCES admin_permission_nodes (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE admin_role_scope_departments (
  role_id BIGINT UNSIGNED NOT NULL,
  department_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (role_id, department_id),
  KEY idx_admin_role_scope_departments_dept (department_id, role_id),
  CONSTRAINT fk_admin_role_scope_departments_role FOREIGN KEY (role_id) REFERENCES admin_roles (id) ON DELETE CASCADE ON UPDATE RESTRICT,
  CONSTRAINT fk_admin_role_scope_departments_dept FOREIGN KEY (department_id) REFERENCES admin_departments (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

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

-- +goose Down
DROP TABLE IF EXISTS casbin_rule;
DROP TABLE IF EXISTS admin_operation_logs;
DROP TABLE IF EXISTS admin_login_logs;
DROP TABLE IF EXISTS admin_sessions;
DROP TABLE IF EXISTS admin_role_scope_departments;
DROP TABLE IF EXISTS admin_role_permissions;
DROP TABLE IF EXISTS admin_user_jobs;
DROP TABLE IF EXISTS admin_user_roles;
DROP TABLE IF EXISTS admin_users;
DROP TABLE IF EXISTS admin_permission_nodes;
DROP TABLE IF EXISTS admin_roles;
DROP TABLE IF EXISTS admin_jobs;
DROP TABLE IF EXISTS admin_departments;
