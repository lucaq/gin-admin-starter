# Gin Admin Starter

**一套 Gin 后端，两套管理端，多终端业务开发基础。**

Gin Admin Starter 是一套基于 Go/Gin 的可复用项目基础，提供完整的后台管理系统和独立的前台应用 API。管理端可选择 **Vue 3 + Element Plus** 或 **React 19 + Ant Design**；业务前台可自行开发 Web、H5、小程序、iOS、Android 客户端，统一接入应用 API。从业务逻辑开始开发，不必为每个项目重复搭建账号、权限、认证和基础设施。

[English](README.md) · 简体中文

## 核心功能

### 后台管理与权限控制

- **管理模块：** 用户、角色、菜单、按钮权限、部门、岗位、字典、在线会话及操作日志。
- **多实例授权同步与编辑保护**。MySQL 同事务发布权限变更和关键成功审计。旧员工表单返回冲突，任务中心自动刷新不延长会话。[v0.4 升级与部署](docs/security-upgrade.md)
- **服务端 RBAC：** 基于 Casbin 校验接口操作权限，管理端根据后端权限控制菜单及按钮的显示。
- **五种数据权限范围：** 全部、本部门、本部门及下级、仅本人、自定义部门。适用的后端操作同时校验数据范围。
- **账号安全：** 管理员一次性登录验证码、失败登录锁定、首次及重置密码强制修改、登录和操作审计。

### 异步任务、分布式调度与任务中心

- **异步任务队列**支持任务与业务数据在同一 MySQL 事务提交。提交后通过 Redis Stream 唤醒独立 Worker，支持幂等受理、延迟执行、失败重试、超时接管、事务事件和消费回执。
- **分布式定时任务**支持五段 Cron 和固定间隔，可配置全局单实例触发、每实例执行或按能力范围执行。支持自动选主、故障接管和停机补偿。
- **[任务中心](docs/task-center.zh-CN.md)** 在 React 和 Vue 都提供概览、异步任务、定时任务、执行记录、事务事件、Worker 实例和运行配置。管理员可按授权重试任务、核对外发结果、启停计划、重投指定消费者和调整并发。写操作默认关闭，启用后保留审计记录。

接入业务时，从 [Worker 使用指南](docs/worker.zh-CN.md)和[任务注册示例](gin-admin-api/internal/bootstrap/tasks.go)开始。API 和 Worker 共用一个 Go 工程，可以独立部署。

### 认证体系与多终端 API

- **前后台账号独立：** 管理员和普通会员使用独立认证上下文、JWT 签名密钥及 audience，两类 Token 不可跨 API 使用。
- **服务端会话：** JWT Access Token 结合账号状态及 Redis 会话校验，Refresh Token 轮换，重放旧 Refresh Token 会使对应会话失效。各设备可独立登录、独立退出。
- **账号禁用：** 服务端检查会员状态并处理会话失效，后续请求即使 Access Token 未过期也会被拒绝；恢复账号不会恢复旧会话。
- **API 接口契约：** 提供[后台 OpenAPI](gin-admin-api/api/openapi/admin.yaml)及[前台 OpenAPI](gin-admin-api/api/openapi/app.yaml)，前台 API 内置用户名密码登录、刷新、获取当前身份及退出登录。

| 会话策略（可配置默认值） | 后台管理员 | 前台普通会员 |
| --- | --- | --- |
| Access Token | 15 分钟 | 1 小时 |
| 会话期限 | 闲置 30 分钟，登录后最长 24 小时 | 每次成功刷新后续期 90 天 |
| 会话存储 | MySQL + Redis，保留审计历史 | 会话仅 Redis，账号存 MySQL |

### 管理端体验

- **两套管理端可选：** React + Ant Design、Vue + Element Plus 共用真实后端 API，不使用运行时 Mock。
- **中英文及主题：** 默认英文，可切换简体中文；蓝绿配色、随主题切换的默认 Logo 和 Favicon，偏好本地保存。
- **统一界面：** 响应式登录页、侧边菜单和卡片风格、组织树用户筛选、可选访问标签栏，同时保留各自原生组件库。

### 开发与 AI 二次开发

- **工程化：** Docker Compose、Air/Vite 热更新、统一 Makefile、带版本号的 Goose 数据库迁移。
- **项目定制：** 前后端项目与品牌初始化，可选择一套管理端、两套管理端或仅 API。
- **AI 开发指引：** [AGENTS.md](AGENTS.md) 约定前端选择、权限与 API 规范、派生项目定制及验证流程，方便编码 Agent 按项目约束扩展。
- **质量检查：** GitHub Actions 自动检查配置和共享词表/配色、Go 测试（含并发竞争检测）、前端测试及构建、依赖漏洞扫描。

## 架构概览

```mermaid
flowchart TB
    AdminUI["React 管理端 / Vue 管理端（已提供）"]
    Clients["Web / H5 / 小程序 / iOS / Android（自行开发）"]
    subgraph Backend["Go / Gin 后端"]
        AdminAPI["/api/admin/v1"]
        AppAPI["/api/app/v1"]
        AdminAuth["管理员认证 + Casbin RBAC"]
        MemberAuth["会员认证 + 会话校验"]
        System["后台管理与任务中心"]
        Business["业务模块（按需扩展）"]
        AdminAPI --> AdminAuth --> System
        AppAPI --> MemberAuth --> Business
        AdminAuth -. 授权的业务管理操作 .-> Business
    end
    AdminUI --> AdminAPI
    Clients --> AppAPI
    System --> DB[("MySQL")]
    Business --> DB
    AdminAuth --> Cache[("Redis")]
    Worker["独立 Worker · 任务执行与定时调度"]
    Worker -->|领取任务、写入结果| DB
    Worker -->|等待通知、参与选主| Cache
    MemberAuth --> Cache
    AdminAuth --> DB
    MemberAuth --> DB
```

**模板已提供：** 通用后台管理、两套管理界面及独立认证的前台 API 基础。**需自行开发：** 面向用户的客户端、业务 API、产品所需的注册和第三方登录（如微信、Apple 登录）。模板不包含公开会员注册接口或会员管理后台页面。客户端安全与扩展方式详见[架构说明](docs/architecture.md)及[认证与会话规则](gin-admin-api/docs/authentication.md)。

## 界面预览

以下为默认英文、蓝色配色界面的真实运行截图，使用独立测试数据库和演示数据。用户输入的名称保留原文。点击图片查看原尺寸。

| React · Ant Design | Vue · Element Plus |
| --- | --- |
| [![React 工作台](docs/screenshots/react-dashboard.png)](docs/screenshots/react-dashboard.png) | [![Vue 工作台](docs/screenshots/vue-dashboard.png)](docs/screenshots/vue-dashboard.png) |
| [用户管理](docs/screenshots/react-users.png) | [用户管理](docs/screenshots/vue-users.png) |
| [登录页](docs/screenshots/react-login.png) | [登录页](docs/screenshots/vue-login.png) |

## 技术栈

| 层级 | 技术 |
| --- | --- |
| 后端 | Go · Gin · GORM · Casbin · JWT |
| 数据 | MySQL · Redis · Goose |
| React 管理端 | React 19 · TypeScript · Ant Design 6 · React Router · Zustand · Vite |
| Vue 管理端 | Vue 3 · TypeScript · Element Plus · Vue Router · Pinia · Vite |
| 工具 | Docker Compose · Make · Air · pnpm · Vitest |

## 选择管理端

两套前端共用同一后端，不需要同时开发或部署。已有 React 技术栈选 React + Ant Design；已有 Vue 技术栈选 Vue + Element Plus；比较体验或维护模板选 both；只开发 API 选 none。AI 二次开发时，若未确定框架，应先询问用户、确认后记录派生项目选择并保持启动配置一致；已有明确选择则直接沿用。另一套源码可保留；如需精简，经用户确认后再裁剪，不自动删除。详见[前端选择与 AI 开发规则](docs/getting-started.zh-CN.md#ai-辅助二次开发的选择规则)及[AGENTS.md](AGENTS.md)。

## 快速启动

**环境要求：** Docker Desktop 或 Docker Engine + Compose v2、Make、POSIX shell 和 OpenSSL（Windows 可使用 WSL）。容器开发方式无需在宿主机安装 Go 或 Node.js。

克隆或下载仓库，进入根目录，针对**全新的本地数据库**选择一条命令：

```sh
make setup WEB=vue
# 或 make setup WEB=react
# 或 make setup WEB=both
```

初始化会生成独立随机凭据，启动 MySQL 和 Redis，执行数据库迁移，交互式创建首个管理员，再启动 API 与所选管理端。项目不提供默认管理员密码，首次登录必须修改密码。

| 服务 | 默认本地地址 |
| --- | --- |
| Vue 管理端 | [http://localhost:5173](http://localhost:5173) |
| React 管理端 | [http://localhost:5174](http://localhost:5174) |
| API | [http://localhost:8080](http://localhost:8080) |
| 后台授权就绪 | [/readyz/admin](http://localhost:8080/readyz/admin) |
| API 就绪检查 | [http://localhost:8080/readyz](http://localhost:8080/readyz) |

开发服务默认只绑定本机地址，不要将开发环境直接暴露到公网。

如果已经存在本地配置或数据库，请不要重新运行 setup，参照[使用指南](docs/getting-started.zh-CN.md)分步执行。

### 日常开发

```sh
make up WEB=react     # vue、react、both 或 none（仅 API）
make ps
make logs WEB=react
make migrate-status
make migrate-up      # 执行待应用的迁移
make down            # 停止服务，保留数据卷
make help
```

所选前端与 API 一同启动。切换选择不会自动停止已经运行的另一套前端。

### 试用任务中心

常规启动不会拉起 Worker。在已初始化的独立本地环境中，运行以下命令启动示例 Worker 和每分钟一次的报表计划。可将 `WEB=both` 换成所选管理端。

```sh
WORKER_EXAMPLES_ENABLED=true SCHEDULER_ENABLED=true TASK_CENTER_WRITES=false make up WEB=both WORKER=1
```

用超级管理员登录，打开 **任务中心 → 定时任务**，等待 `example.minute` 首次触发，再用触发历史中的操作编号追踪异步任务和两份消费回执。此命令保持任务中心只读。要试用“立即执行”等操作，参阅[写入开关与权限](docs/task-center.zh-CN.md)。

示例仅用于本地试用。待任务完成后，用 `make worker-down` 停止示例 Worker，再按日常开发命令启动 API 和所选前端，恢复常规配置。

## 项目结构

```text
gin-admin-starter/
├── gin-admin-api/      # HTTP API、独立 Worker、业务模块、迁移、OpenAPI
├── react-admin-web/    # React 管理界面
├── vue-admin-web/      # Vue 管理界面
├── docs/               # 公开指南及界面截图
├── scripts/            # 本地配置辅助工具
├── compose.yaml
└── Makefile
```

后台接口前缀为 `/api/admin/v1`，前台会员接口为 `/api/app/v1`，使用独立的认证上下文、audience 和签名密钥。两套浏览器管理端共享后台认证域与数据模型。

## 基于模板开发自己的项目

1. 在派生项目根目录的 `AGENTS.md` 中[记录上游仓库、标签和提交](docs/getting-started.zh-CN.md#记录上游来源与同步历史)。保留原始基线，后续按[上游同步指南](docs/upstream-sync.zh-CN.md)核对更新。
2. 在同一节记录已确认的前端选择。为选用的管理端分别运行品牌初始化命令，修改名称、Logo 和包名。仅使用 API 时跳过品牌初始化。
3. **在新项目生成凭据前**，使用后端初始化工具设置 Go module、数据库名称和 Redis 命名空间。
4. 在对应的 HTTP 边界扩展业务模块，定义权限，并新增带版本号的 Goose 迁移。

详见[前端指南（英文）](docs/frontend.md)、[使用与定制指南](docs/getting-started.zh-CN.md#4-定制项目)及[架构说明（英文）](docs/architecture.md)。

## 检查与构建

本机开发需要 Go 1.26.12 或更高版本，以及符合要求的 Node.js（22.x 不低于 22.22.2、24.x 不低于 24.15.0 或 26+），并使用对应前端声明的 pnpm 版本。

```sh
make test-env                    # 配置生成与升级测试（需 Python 3）
make check WEB=both              # Go 格式、vet、测试、编译；双端测试构建
make test-worker                 # 非 root 用户，需本机 MySQL 服务端、客户端和 redis-server
make -C gin-admin-api schema-review
```

进行本机检查前，请在两个前端目录内使用 `pnpm install --frozen-lockfile` 安装依赖。生成的[数据库结构总览](gin-admin-api/docs/schema-review.sql)仅供查阅，运行时使用逐份 Goose 迁移，不直接执行总览。

## 文档

| 文档 | 内容 |
| --- | --- |
| [使用指南](docs/getting-started.zh-CN.md) | Compose、本机开发、配置、迁移、项目定制与部署 |
| [Getting started](docs/getting-started.md) | 英文使用指南 |
| [上游版本核对与选择性同步指南](docs/upstream-sync.zh-CN.md) | 版本比对、差异分类、按模块同步、验证与记录 |
| [架构说明（英文）](docs/architecture.md) | HTTP 边界、后端模块、权限、会话规则和数据模型 |
| [后台任务中心](docs/task-center.zh-CN.md) | 任务追踪、计划启停、事件重投、实例监控与并发配置 |
| [异步任务与定时调度](docs/worker.zh-CN.md) | 独立 Worker、任务注册、Cron、停机补偿与故障恢复 |
| [前端指南（英文）](docs/frontend.md) | React/Vue 的选择与功能扩展 |
| [国际化](docs/i18n.md) | 语言设置、内置标签翻译与共享词表维护 |
| [后台 OpenAPI](gin-admin-api/api/openapi/admin.yaml) · [前台 OpenAPI](gin-admin-api/api/openapi/app.yaml) | API 接口契约 |
| [后端](gin-admin-api/README.md) · [React](react-admin-web/README.md) · [Vue](vue-admin-web/README.md) | 各组件说明 |
| [前后台认证](gin-admin-api/docs/authentication.md) | 会话与认证细节 |
| [第三方声明](THIRD_PARTY_NOTICES.md) | 第三方设计参考和声明 |

根目录 Compose 用于**本地开发**。正式部署需要配置生产凭据、网络限制、HTTPS、数据库备份及迁移流程，详见使用指南。真实 `.env` 和密钥不得进入版本控制。

## 开源协议与贡献

项目原创代码使用 [MIT 协议](LICENSE)，版权 © 2026 lucaq。第三方组件及资源保留各自的授权条款，详见[第三方声明](THIRD_PARTY_NOTICES.md)。参与开发请阅读[贡献指南](CONTRIBUTING.md)，安全漏洞请按[安全报告规范](SECURITY.md)私密提交。
