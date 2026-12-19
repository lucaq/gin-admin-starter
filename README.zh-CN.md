# Gin Admin Starter

**一套 Gin 后端，两套管理端。**

面向 Go 开发者的通用全栈后台管理模板。按需选择 **Vue 3 + Element Plus** 或 **React 19 + Ant Design**，复用同一套 API、权限体系、数据库和会话基础设施，从业务模块开始开发，而不必为每个项目重新搭建后台基础能力。

[English](README.md) · 简体中文

## 核心功能

- **后台管理：** 用户、角色、菜单和按钮权限、部门、岗位、字典、在线会话及操作日志。
- **访问控制：** 基于 Casbin 的服务端 RBAC，以及五种角色数据范围。前端按后端权限渲染导航和操作，但不能取代后端鉴权。
- **身份认证：** 后台管理员与前台会员各自独立，JWT Access Token、Refresh Token 轮换、Redis 会话校验、多端会话、管理员一次性登录验证码、初始及重置密码强制修改。
- **中英文界面：** 默认英文，登录页与后台顶部均可切换简体中文，本地记住选择。
- **双配色主题：** 默认蓝色，可在登录页和后台顶部切换绿色，本地记住选择。
- **统一界面：** 响应式登录页、侧边菜单与卡片风格、组织树用户筛选、可选访问标签栏，以及随配色切换的默认 Logo 与 Favicon；保留各自原生组件库。
- **工程化：** Docker Compose、Air/Vite 热更新、Goose 数据库迁移、项目与品牌初始化工具、统一 Makefile。
- **连接真实 API：** 两套管理端均使用实际后端，不使用运行时 Mock。前台会员 API 是业务扩展基础，不包含面向用户的 App、公开注册或会员管理界面。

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

## 项目结构

```text
gin-admin-starter/
├── gin-admin-api/      # HTTP API、业务模块、迁移、OpenAPI
├── react-admin-web/    # React 管理界面
├── vue-admin-web/      # Vue 管理界面
├── docs/               # 公开指南及界面截图
├── scripts/            # 本地配置辅助工具
├── compose.yaml
└── Makefile
```

后台接口前缀为 `/api/admin/v1`，前台会员接口为 `/api/app/v1`，使用独立的认证上下文、audience 和签名密钥。两套浏览器管理端共享后台认证域与数据模型。

## 基于模板开发自己的项目

1. 选择所需管理端，使用品牌初始化命令修改名称、Logo 和包名。
2. **在新项目生成凭据前**，使用后端初始化工具设置 Go module、数据库名称和 Redis 命名空间。
3. 在对应的 HTTP 边界扩展业务模块，定义权限，并新增带版本号的 Goose 迁移。

详见[前端指南（英文）](docs/frontend.md)、[使用与定制指南](docs/getting-started.zh-CN.md#4-定制项目)及[架构说明（英文）](docs/architecture.md)。

## 检查与构建

本机开发需要 Go 1.26.12 或更高版本，以及符合要求的 Node.js（22.x 不低于 22.22.2、24.x 不低于 24.15.0 或 26+），并使用对应前端声明的 pnpm 版本。

```sh
make test-env                    # 配置生成与升级测试（需 Python 3）
make check WEB=both              # Go 格式、vet、测试、编译；双端测试构建
make -C gin-admin-api schema-review
```

进行本机检查前，请在两个前端目录内使用 `pnpm install --frozen-lockfile` 安装依赖。生成的[数据库结构总览](gin-admin-api/docs/schema-review.sql)仅供查阅，运行时使用逐份 Goose 迁移，不直接执行总览。

## 文档

| 文档 | 内容 |
| --- | --- |
| [使用指南](docs/getting-started.zh-CN.md) | Compose、本机开发、配置、迁移、项目定制与部署 |
| [Getting started](docs/getting-started.md) | 英文使用指南 |
| [架构说明（英文）](docs/architecture.md) | HTTP 边界、后端模块、权限、会话规则和数据模型 |
| [前端指南（英文）](docs/frontend.md) | React/Vue 的选择与功能扩展 |
| [国际化](docs/i18n.md) | 语言设置、内置标签翻译与共享词表维护 |
| [后台 OpenAPI](gin-admin-api/api/openapi/admin.yaml) · [前台 OpenAPI](gin-admin-api/api/openapi/app.yaml) | API 接口契约 |
| [后端](gin-admin-api/README.md) · [React](react-admin-web/README.md) · [Vue](vue-admin-web/README.md) | 各组件说明 |
| [前后台认证](gin-admin-api/docs/authentication.md) | 会话与认证细节 |
| [第三方声明](THIRD_PARTY_NOTICES.md) | 第三方设计参考和声明 |

根目录 Compose 用于**本地开发**。正式部署需要配置生产凭据、网络限制、HTTPS、数据库备份及迁移流程，详见使用指南。真实 `.env` 和密钥不得进入版本控制。

## 开源协议与贡献

项目原创代码使用 [MIT 协议](LICENSE)，版权 © 2026 lucaq。第三方组件及资源保留各自的授权条款，详见[第三方声明](THIRD_PARTY_NOTICES.md)。参与开发请阅读[贡献指南](CONTRIBUTING.md)，安全漏洞请按[安全报告规范](SECURITY.md)私密提交。
