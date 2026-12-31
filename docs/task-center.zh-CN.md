# 后台任务中心

React 和 Vue 共用 `/api/admin/v1/tasks`。从一级菜单“任务中心”进入。使用前阅读[启动指南](getting-started.zh-CN.md)和[Worker 手册](worker.zh-CN.md)。任务中心不启动 Worker，也不向会员开放。

## 页面、接口与权限

两套管理端的页面均在 `/tasks` 下。下表的读取接口相对于 `/api/admin/v1/tasks`，完整契约见[后台 OpenAPI](../gin-admin-api/api/openapi/admin.yaml)。岗位管理仍使用 `job:*` 权限。

| 页面 | 页面路径 | 读取接口 | 查看权限 |
| --- | --- | --- | --- |
| 任务概览 | `/tasks/overview` | `GET /overview` | `task:overview` |
| 异步任务 | `/tasks/async` | `GET /jobs` | `task:list` |
| 定时任务 | `/tasks/schedules` | `GET /schedules` | `task:schedule:list` |
| 执行记录 | `/tasks/executions` | `GET /executions` | `task:execution:list` |
| 事务事件 | `/tasks/events` | `GET /events` | `task:event:list` |
| Worker 实例 | `/tasks/workers` | `GET /workers` | `task:worker:list` |
| 运行配置 | `/tasks/settings` | `GET /limits` | `task:limit:list` |

任务详情与管理记录另需 `task:detail` 和 `task:action:list`。重试、取消、原单核对分别使用 `task:retry`、`task:cancel`、`task:reconcile`。计划启停和立即执行分别使用 `task:schedule:status`、`task:schedule:trigger`。重投和限额修改分别使用 `task:event:redeliver`、`task:limit:edit`。动作权限还需配合对应的查看权限和业务策略。

## 本地试用

1. 在隔离环境执行 `make migrate-up`。使用已初始化的超级管理员登录。默认只读，没有历史时列表为空。
2. 在本地配置中启用 `JOBS_ENABLED`、`WORKER_EXAMPLES_ENABLED`、`SCHEDULER_ENABLED` 和 `TASK_CENTER_WRITES`，API 与 Worker 使用一致的 `SCHEDULER_TIMEZONE`。按启动指南重启 API 与所选前端。可用 `make worker-up REPLICAS=2` 启动示例消费者。不要在生产打开示例。
3. 在 Worker 页确认实例版本、可处理格式、角色和心跳。打开定时任务中的 `example.minute`，核对未来五次后选择“立即执行”，填写不含敏感信息的原因并二次确认。若有能力实例，`example.scoped` 还需要 `example:reports`。计划首次登记需等待 Worker 上报。
4. 触发历史中通过操作编号查看同批任务。在异步任务页按操作编号查询，打开执行记录和事务事件，确认示例报告最终成功，两个消费者各有一条回执。运行配置中可调整共享总量和类型上限。全局默认 8，每台实例默认 2 个执行槽，任务与事件共用实例槽。
5. 恢复原有限额和开关，按 Worker 手册停用示例。关闭管理写入后仍可查看历史、查询此前已受理的命令。功能开关从环境读取，修改后需重启对应进程。

## 排障与操作

- 概览的实时队列不受所选时间窗口影响。历史按 UTC 完成时间，区间左闭右开。成功率只计算成功和明确失败，未知时间另列。列表状态可输入逗号分隔的状态码，时间使用 RFC3339。旧数据无准确证据时显示未知。
- 执行记录每行对应一次领取。未实际开始、查单与失租不可据此推断业务已执行。提前重试只改变原任务排期。重新发起需要业务重建当前输入并保留后继关联。取消操作覆盖全部未完成项，不能撤销已有外部效果。外发不明只允许按原标识查询。
- 单消费者重投仅适用于无回执、已停止自动重试且允许人工处理的投递。再次失败直接返回待核查。不要删除回执或清零次数。
- 用执行方式筛选可靠任务、本地回调和信息不全的旧记录。定义匹配要求名称、作用域和定义摘要一致。待处理区间从过期的计划点到采样时间，实际补偿以触发历史为准。有实例查看权限时，详情显示心跳有效且格式和能力匹配的实例数，空闲槽位需另查。
- 停用可靠计划不撤回已入队任务。重新启用从下一周期开始。人工触发独立入队，可能与自动周期并行。类型暂停阻止普通新受理，保留原有任务和持久清理。配置冲突须通过定义迁移解决。本地回调只读。
- 首次出现提交结果不明时使用“查回原命令”。未找到时检查管理记录，再以原键重试。禁止直接创建另一份意图。心跳仅供观测，达到三倍上报周期标疑似离线，执行权仍由租约和代次决定。Redis 故障可能影响后台身份验证，Worker 仍可短轮询和降级调度。

## 授权与接入

仅 `super_admin` 初始获得任务中心。按需分配目录、页面和对应动作。详见 [Admin OpenAPI](../gin-admin-api/api/openapi/admin.yaml)。系统级实例、计划及限额要求相应权限具备 ALL 范围。普通角色的业务数据按 `Center.Scopes` 显式映射完整业务操作，默认不可见。不同主体不可混在同一授权操作内。管理员权限和任务写策略均须通过。

在 `internal/bootstrap/tasks.go` 的 `configureCenter` 中按类型和格式配置 `Policy`。通过 `Validate` 复核业务权限和对象版本，使用当前业务数据实现 `Rebuild`。外发核对需要只查询原单的处理器，终态另注册 `Verification` 生成只读任务。消费者按种类、版本、名称单独授权。API 调用 `scheduler.Catalog` 编译可靠计划，注册时和 Worker 共享定义。不可在管理事务内调用外部服务。默认示例仅演示本地报告，无外部服务。

## 升级、回退和验证

在副本备份并演练。迁移 00008–00009 后先升级兼容消费者。00010 添加新菜单组件，旧 API 和旧前端无法解析，切换期间隔离旧流量，再应用 00010 并更新 API 与双端。旧菜单仍需服务时推迟菜单迁移。先验只读，再开放写入。回退先关闭写入口、暂停新触发、核对未决命令，保留兼容消费者。在切回旧 API 前禁用新增菜单节点并核对角色授权。保留历史、管理记录和幂等证据。有数据的环境不要执行 Down。升级后核查权限投影、数据库容量和索引成本。

使用 `make check WEB=both` 和 `make test-worker`。后者在隔离 MySQL、Redis 上执行任务中心事务与 Worker 故障测试。真实浏览器还需按本页试用流程逐端验证。
