-- +goose Up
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

-- +goose Down
DELETE FROM admin_role_permissions
WHERE permission_node_id IN (
  SELECT id FROM admin_permission_nodes
  WHERE route_name IN ('Monitor', 'OnlineUsers', 'OperationLogs')
     OR permission_code IN ('online:kick', 'log:list')
);
DELETE FROM admin_permission_nodes WHERE permission_code IN ('online:kick', 'log:list');
DELETE FROM admin_permission_nodes WHERE route_name IN ('OnlineUsers', 'OperationLogs');
DELETE FROM admin_permission_nodes WHERE route_name = 'Monitor';
