-- +goose Up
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

-- +goose Down
DELETE FROM admin_role_permissions
WHERE permission_node_id IN (
  SELECT id FROM admin_permission_nodes
  WHERE route_name = 'SystemDictionaries'
     OR permission_code IN ('dict:list', 'dict:add', 'dict:edit', 'dict:del')
);
DELETE FROM admin_permission_nodes WHERE permission_code IN ('dict:list', 'dict:add', 'dict:edit', 'dict:del');
DELETE FROM admin_permission_nodes WHERE route_name = 'SystemDictionaries';
DROP TABLE IF EXISTS admin_dictionary_items;
DROP TABLE IF EXISTS admin_dictionary_types;
