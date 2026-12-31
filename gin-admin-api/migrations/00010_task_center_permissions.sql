-- +goose Up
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

-- +goose Down
DELETE FROM admin_role_permissions WHERE permission_node_id IN
 (SELECT id FROM admin_permission_nodes WHERE route_name IN ('Tasks','TasksOverview','TasksAsync','TasksSchedules','TasksExecutions','TasksEvents','TasksWorkers','TasksSettings') OR permission_code IN ('task:overview','task:list','task:detail','task:retry','task:cancel','task:reconcile','task:action:list','task:schedule:list','task:schedule:status','task:schedule:trigger','task:execution:list','task:event:list','task:event:redeliver','task:worker:list','task:limit:list','task:limit:edit'));
DELETE FROM admin_permission_nodes WHERE permission_code IN ('task:overview','task:list','task:detail','task:retry','task:cancel','task:reconcile','task:action:list','task:schedule:list','task:schedule:status','task:schedule:trigger','task:execution:list','task:event:list','task:event:redeliver','task:worker:list','task:limit:list','task:limit:edit');
DELETE FROM admin_permission_nodes WHERE route_name IN ('Tasks','TasksOverview','TasksAsync','TasksSchedules','TasksExecutions','TasksEvents','TasksWorkers','TasksSettings') AND route_name<>'Tasks';
DELETE FROM admin_permission_nodes WHERE route_name='Tasks';
