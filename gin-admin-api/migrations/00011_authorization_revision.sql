-- +goose Up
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

-- +goose Down
DROP TABLE admin_authz_revision;
ALTER TABLE admin_users DROP COLUMN edit_revision;
