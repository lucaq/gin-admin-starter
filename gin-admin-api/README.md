# Gin Admin API

Gin 后端 API 模板，包含后台认证、一次性算术图片验证码、会话、用户、角色、菜单/按钮权限、五种角色数据范围、部门、岗位、字典、动态菜单和操作日志，并包含独立的前台会员认证。

API 和 Worker 共用本模块，分开启动。按[异步任务和调度指南](../docs/worker.zh-CN.md)接入队列、事务事件和定时计划。处理器与管理策略的注册入口在 [bootstrap/tasks.go](internal/bootstrap/tasks.go)。[后台任务中心](../docs/task-center.zh-CN.md)通过 `/api/admin/v1/tasks` 提供查询和受控操作，默认只读。

完整的模板初始化、首次启动、配置和联调步骤统一放在[中文使用指南](../docs/getting-started.zh-CN.md)。模块与前后台边界见 [`docs/backend-architecture.md`](./docs/backend-architecture.md)。

全新项目先在根目录运行 `./scripts/init-env.sh` 创建随机凭据。本机开发可在项目根目录执行 `make deps`，等待依赖就绪，再回到本目录依次执行 `make migrate-up`、`make admin-bootstrap USERNAME=admin`（仅首次，交互输入密码）、`make run`；全 Docker 开发在项目根目录执行 `make setup WEB=vue`（首次新库）或 `make up WEB=both`（已有配置与管理员），启动相应依赖及前端。

后端默认运行在 `http://127.0.0.1:8080`：

- 管理端接口前缀：`/api/admin/v1`，契约为 [`api/openapi/admin.yaml`](./api/openapi/admin.yaml)。
- 前台接口前缀：`/api/app/v1`，契约入口为 [`api/openapi/app.yaml`](./api/openapi/app.yaml)，已提供会员登录、刷新、当前账号和登出四个接口，业务模块仍由派生项目实现。

登录前通过公开接口 `GET /api/admin/v1/auth/captcha` 获取算术验证码，再把 `captcha_id`、`captcha_answer` 与用户名、密码一起提交。答案摘要存放在 Redis 的 `admin:captcha:*` 命名空间，默认有效期由 `ADMIN_CAPTCHA_TTL=2m` 控制；验证码一次性消费，不需要数据库迁移。

认证规则、升级步骤、配置及客户端重试策略见 [前后台认证](./docs/authentication.md)。

## 本机命令

Go 版本以 `go.mod` 为准，当前至少 1.26.12。执行 `make help` 查看完整命令；默认读取本目录 `.env`，其他环境可指定 `ENV=test`（读取 `.env.test`）或 `ENV_FILE=/absolute/path/.env`。

- `make check`：格式检查、vet、全量测试和编译校验，不会改写格式或启动服务。
- `make build`：编译全部后端命令以校验源码（不生成持久二进制）；需要二进制时执行 `go build -o bin/api ./cmd/api`。
- `make member-create USERNAME=testmember`：可选，在已迁移的测试环境中交互创建会员，密码不作为命令参数。
- 复制模板后、生成本地配置前可先用 `make init-project MODULE=example.com/acme/admin-api NAME="Acme Admin API" DATABASE_NAME=acme_admin REDIS_PREFIX=acme_admin: DRY_RUN=1` 预览重命名，再去掉 `DRY_RUN=1` 应用；不修改现有真实环境配置。

## 数据库结构与迁移

[新库初始化 SQL 总览](./docs/schema-review.sql) 仅供审阅和导出。每个 SQL 块都包在注释里，避免误执行。**请勿直接导入、取消注释执行或手工填写版本表。** 手动执行建表语句会遗漏 Goose 的逐条版本记录，后续升级可能重复建表。

新库初始化和已有库升级都在本目录运行 `make migrate-up`，底层命令为 `go run ./cmd/migrate up`。用 `make migrate-status` 查看迁移状态。使用 Compose 时，在项目根目录运行 `make migrate-up`。种子数据包含超级管理员角色，首个员工账号仍按[首次启动步骤](../docs/getting-started.zh-CN.md#1-docker-compose-本地开发)单独创建。

### 更新总览

在本目录离线执行以下命令，无需加载 `.env` 或连接 MySQL、Redis。

```bash
make schema-review              # 等同于 go run ./cmd/schema-review
go test ./cmd/schema-review     # 核对内容、依赖顺序、迁移路径和生成结果
```

[`migrations/`](./migrations/) 是唯一 SQL 来源。保留已经发布的迁移，数据库变更另加新版本，重新生成总览并一起提交。请勿手改生成文件或将它放进迁移目录。

生成器只读取普通 Goose `Up` 段。00001～00005 的建表语句按依赖分组，初始数据保留原始顺序和会话变量。后续迁移按版本顺序完整附在末尾，避免打乱数据依赖。遇到特殊 Goose 指令或 SQL 块注释时，生成器会报错并保留原稿，需先扩展生成器和测试。
