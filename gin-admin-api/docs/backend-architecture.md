# 后端模块与 API 边界

后端同时按两个维度组织：HTTP 边界按调用端划分，业务代码按领域划分。

## HTTP 与身份边界

| 边界 | 前缀 | 身份主体 | 认证与授权 |
| --- | --- | --- | --- |
| Admin | `/api/admin/v1` | 后台员工 | 独立 Admin JWT、Admin Session、RBAC、数据范围与操作审计 |
| App | `/api/app/v1` | 前台会员 | 由 `member` 模块提供独立 JWT、Redis Session、会员状态；业务模块自行校验资源归属 |

`internal/transport/http/router.go` 只装配两端共享的 HTTP 能力。管理端路由位于
`internal/transport/http/admin`，前台路由位于 `internal/transport/http/app`。

Admin Token 的 audience 默认为 `gin-admin-api-admin`，Redis 会话位于项目
前缀下的 `admin:session:*`，登录验证码位于 `admin:captcha:*`。App/Member 认证使用不同的 audience、
签名配置、会话命名空间和 Principal 类型。任何一端都不能接受另一端的 Token。

## 业务领域边界

业务模块放在 `internal/modules/<domain>`，不复制成两棵 Admin/App 目录树：

```text
internal/modules/
├── system/               # 后台员工、角色、权限、组织、字典和审计
├── member/               # 前台会员身份与认证
├── jobs/                 # 异步队列、租约、事务事件与消费回执
├── taskcenter/           # 后台任务查询、权限复核与管理命令
├── product/              # 示例：商品领域
│   ├── model/
│   ├── repository/
│   ├── service/
│   │   ├── admin.go      # 后台商品管理用例
│   │   └── app.go        # 前台商品查询用例
│   └── handler/
│       ├── admin.go
│       └── app.go
└── order/                # 示例：订单领域，采用相同规则
```

同一领域可以共享模型、仓储、状态机和事务规则；面向员工与会员的 Handler、DTO
和应用用例应分别实现。前台只能按 Member Principal 检查资源归属，后台只能按
Admin Principal 和 RBAC/数据范围检查管理权限。

## 后台任务的接入边界

- **业务模块**负责业务授权、幂等键和结果核对。单任务用 `Queue.Submit`，需与业务数据原子提交时使用 `Queue.Transaction`，在同一事务受理并入队。参考[任务提交示例](../../docs/worker.zh-CN.md)。
- **Worker** 从 [cmd/worker](../cmd/worker/) 启动，在 [registerTasks](../internal/bootstrap/tasks.go) 注册处理器、消费者和定时计划。分布式调度由 [platform/scheduler](../internal/platform/scheduler/) 负责。
- **任务中心**通过 Admin 路由 `/api/admin/v1/tasks` 提供管理能力。用同一文件的 `configureCenter` 声明可管理的操作，普通角色还需通过 `Center.Scopes` 映射业务范围。详见[管理权限与升级说明](../../docs/task-center.zh-CN.md)。

## 新模块的接入规则

在 bootstrap 中构造业务模块后：

- Admin 用例通过 `admin.Dependencies.Modules` 注册；该注册点默认位于 Admin
  认证和授权就绪检查之后，各业务操作仍需声明自己的动作权限。
- App 公开用例通过 `app.Dependencies.PublicModules` 注册。
- App 登录后用例通过 `app.Dependencies.AuthenticatedModules` 注册；只有 member
  模块提供 `AuthenticateMember` 后，这些路由才会挂载。
- API 契约分别维护在 `api/openapi/admin.yaml` 和 `api/openapi/app.yaml`。

不要将前台会员放入 `system` 的后台员工表，不要向 App 注入 Admin 认证中间件，
也不要为了区分调用端复制业务模型或仓储。

## 从旧配置升级

新配置统一使用 `ADMIN_JWT_*` 和 `ADMIN_AUTH_*`。为避免现有环境升级时无法启动，
程序暂时兼容读取旧的 `JWT_*` 和 `AUTH_*`；同一项同时存在时以 `ADMIN_*` 为准。
旧名称只代表 Admin 域的兼容输入，不能作为 App/Member 域的配置。

登录验证码有效期使用 `ADMIN_CAPTCHA_TTL`，默认 `2m`，允许 `30s` 到 `10m`。公开的 `GET /api/admin/v1/auth/captcha` 生成一次性算术图片，登录时原子消费；验证码只使用 Redis，不需要数据库迁移，Redis 不可用时获取和登录都失败闭合。

Admin Redis 会话由原来的 `<REDIS_KEY_PREFIX>session:*` 调整为
`<REDIS_KEY_PREFIX>admin:session:*`。升级部署后现有后台登录态会失效一次，需要重新登录；
MySQL 中的会话记录和业务数据不需要迁移。

新增认证方案、配置及迁移请见 [前后台认证](authentication.md)。
