-- +goose Up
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

-- +goose Down
DELETE FROM admin_role_permissions
WHERE role_id = (SELECT id FROM admin_roles WHERE code = 'super_admin');
DELETE FROM admin_permission_nodes
WHERE permission_code IN (
     'user:list', 'user:add', 'user:edit', 'user:del', 'user:reset',
     'roles:list', 'roles:add', 'roles:edit', 'roles:del',
     'menu:list', 'menu:add', 'menu:edit', 'menu:del',
     'dept:list', 'dept:add', 'dept:edit', 'dept:del',
     'job:list', 'job:add', 'job:edit', 'job:del'
   );
DELETE FROM admin_permission_nodes
WHERE route_name IN ('SystemUsers', 'SystemRoles', 'SystemMenus', 'SystemDepartments', 'SystemJobs');
DELETE FROM admin_permission_nodes
WHERE route_name IN ('Dashboard', 'System');
DELETE FROM admin_roles
WHERE code = 'super_admin'
  AND NOT EXISTS (
    SELECT 1 FROM admin_user_roles
    WHERE admin_user_roles.role_id = admin_roles.id
  );
DELETE FROM admin_jobs
WHERE code = 'system-admin'
  AND NOT EXISTS (
    SELECT 1 FROM admin_user_jobs
    WHERE admin_user_jobs.job_id = admin_jobs.id
  );
DELETE department
FROM admin_departments AS department
LEFT JOIN admin_departments AS child ON child.parent_id = department.id
LEFT JOIN admin_users AS user_account ON user_account.primary_department_id = department.id
LEFT JOIN admin_role_scope_departments AS role_scope ON role_scope.department_id = department.id
WHERE department.code = 'example-org'
  AND child.id IS NULL
  AND user_account.id IS NULL
  AND role_scope.department_id IS NULL;
