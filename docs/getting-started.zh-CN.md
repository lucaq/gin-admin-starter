# 使用指南

[返回 README](../README.zh-CN.md) · [English](getting-started.md)

除非命令明确切换目录，本文默认在仓库根目录执行。React 和 Vue 管理端任选其一，也能同时使用，两者连接同一后台 API。

常规启动不会拉起 Worker。按 [Worker 使用指南](worker.zh-CN.md)运行定时报表示例后，用超级管理员登录[任务中心](task-center.zh-CN.md)，可追踪报表任务、消费回执和 Worker 心跳。管理写入默认关闭。

## 1. Docker Compose 本地开发

需要 Docker Desktop 或 Docker Engine + Compose v2、Make、POSIX shell 和 OpenSSL；Windows 可使用 WSL。启动项目之前请确认 Docker 已运行。

全新项目和全新本地数据库：

```sh
make setup WEB=vue
```

`WEB=react` 使用 React，`WEB=both` 同时使用两套，`WEB=none` 只启动 API。初始化要求在终端交互输入首个管理员密码，不提供默认密码。使用 `admin`（或通过 `USERNAME=...` 指定的账号）首次登录时，必须修改密码并重新登录。管理端默认英文；可通过登录页或后台顶部切换到简体中文，选择保存在本地。

分步执行的等价命令，也适用于初始化中断后续做：

```sh
make init
make deps
make migrate-up
make admin-bootstrap USERNAME=admin NICKNAME=Administrator
make up WEB=vue
```

每个数据库只需创建一次超级管理员。已有根目录或后端配置时跳过 `make init`；不要为重新初始化删除数据卷。首次构建与依赖安装可能耗时较长，`make up` 和 `make deps` 会等待健康检查（默认 `WAIT_TIMEOUT=420` 秒）。

默认访问地址：Vue `http://localhost:5173`、React `http://localhost:5174`、API `http://localhost:8080`。所有宿主机端口默认仅绑定 `127.0.0.1`；前端开发服务器代理 `/api`，Air/Vite 提供开发热更新。

### 常用命令

| 命令 | 功能 |
| --- | --- |
| `make help` | 查看根目录命令及参数 |
| `make up WEB=react` | 启动 API 和所选前端（默认 WEB=both） |
| `make ps` | 查看项目服务 |
| `make logs WEB=react` | 跟踪 API 与所选前端日志 |
| `make migrate-status` | 查看迁移状态 |
| `make migrate-up` | 应用待执行迁移 |
| `make member-create USERNAME=testmember` | 在已配置的本地数据库中交互创建会员 |
| `make down` | 停止项目，保留数据卷 |
| `make config-check` | 校验 Compose 配置，不打印密钥 |

不要随意使用 `docker compose down -v`，它会删除该项目的数据库、Redis 与依赖缓存卷。选择一个前端不会自动停止已经运行的另一个前端。

### 直接用 Docker Compose 选择服务

首次初始化推荐用根 Makefile，它会生成随机凭据、迁移数据库并交互创建首个管理员。完成初始化后，四种启动方式如下：

| 选择 | Make 命令 | 直接 Compose 命令 |
| --- | --- | --- |
| React | `make up WEB=react` | `docker compose up -d --wait api react-web` |
| Vue | `make up WEB=vue` | `docker compose up -d --wait api vue-web` |
| 两套同时 | `make up WEB=both` | `docker compose up -d --wait api react-web vue-web` |
| 仅 API | `make up WEB=none` | `docker compose up -d --wait api` |

以上命令在仓库根目录、使用已初始化的默认 `.env` 和内置数据库时适用；自定义配置使用 Makefile 的环境与外部存储参数。上游模板直接运行 `make up` 或 `docker compose up` 会启动两套。选择其中一个不会自动停止另一个；确认需要切换时可执行 `docker compose stop vue-web`（或 `react-web`），不会删除数据库卷。

### AI 辅助二次开发的选择规则

- **维护上游模板**：两套前端功能均需维护并测试。
- **新业务项目**：没有明确选择时，AI 必须先询问：“后台管理端使用 React + Ant Design、Vue + Element Plus、两套都维护，还是仅 API？”结合团队现有技术和需求给出建议，但不擅自决定。等待期间可推进不依赖前端选择的后端工作；演示两套不等于确认长期都维护。
- **已有业务项目**：优先检查已有 `AGENTS.md`、启动/部署配置和业务代码，已有一致的明确选择则直接沿用；只有缺失、冲突或用户要求切换时才询问。仅存在两套目录并不说明都在使用。
- **确认后**，在派生项目根目录 `AGENTS.md` 的 [Upstream Starter 一节](#记录上游来源与同步历史)记录实际选择，如 `Admin frontend: react`。同步派生项目 Makefile 的 `WEB ?= react` 默认值及部署配置，后续显式使用相应的 `WEB` 启动和测试。只为所选前端开发业务页面，不擅自删除另一套源码或切换框架。API-only 后续也可以在用户确认后添加前端。

**可选裁剪**：只启动所选管理端即可，保留另一套源码不会安装或启动另一套。不提供项目生成器或自动删除功能。若使用者希望精简，先确认是否删除未选前端；仅在派生项目中裁剪，检查 Compose 服务及卷声明、Makefile 的 WEB 选项及词表/配色检查、初始化脚本和测试、CI 矩阵及文档链接。保留 MIT 版权与适用第三方声明、必要 API/迁移/部署文档，不删除真实数据卷、配置或历史。裁剪后重新执行配置、共享资源及所选前端的测试构建。

详细流程见[前端选择指南（英文）](frontend.md#frontend-selection-for-a-derived-project)和[可选裁剪清单（英文）](frontend.md#optional-pruning-in-a-derived-project)。

## 2. 环境配置

| 文件 | 使用方 |
| --- | --- |
| 根目录 `.env` | Docker Compose |
| `gin-admin-api/.env` | 本机 Go 开发 |
| `gin-admin-api/.env.test`、`.env.production` | 明确指定的后端测试和生产环境 |
| `react-admin-web/.env`、`vue-admin-web/.env` | 前端品牌与 API 配置 |

新项目使用 `make init`（或 `./scripts/init-env.sh`）生成本地凭据和缺失的前端配置，保留已有前端配置。生成的根配置与本机后端配置使用相同本地存储连接及随机凭据，并限制文件权限。不要直接复制 `.env.example` 中的空密钥字段后启动。

真实环境文件和密钥不得提交；前端 `VITE_*` 字段会进入浏览器代码，不能放数据库或服务密钥。

### 兼容已有本地配置

以下维护工具需要 Python 3；新项目使用 Compose 不需要 Python：

```sh
python3 scripts/upgrade-env.py --dry-run
make upgrade-env
make config-check
make init-native     # 只生成缺失的本机后端配置
```

升级工具只补齐缺失的会员 JWT 密钥和 Redis 密码，不轮换、不覆盖已有数据库凭据。显式空值、重复或非字面量配置、外部 Redis 的真实密码须人工检查。已有本地 Redis 数据需要在有意重启 Redis 前同步其他客户端认证配置。如果后端 `.env` 已存在，不会被工具覆盖。自定义外部存储需要明确配置本机连接。

根目录 Compose 命令可指定 `ENV_FILE=.env.test`，例如 `make config-check ENV_FILE=.env.test`。本机后端在自己的目录通过 `ENV=test` 或 `ENV_FILE=/absolute/path/to/file` 选择配置。

### 连接外部 MySQL 和 Redis

先初始化本地配置，再在根目录 `.env` 中设置实际连接参数（下方只是占位示例）：

```dotenv
COMPOSE_DB_DSN='user:password@tcp(db-host:3306)/database?charset=utf8mb4&parseTime=true&loc=UTC'
COMPOSE_REDIS_ADDR='redis-host:6379'
COMPOSE_REDIS_USERNAME=''
COMPOSE_REDIS_PASSWORD='actual-external-password'
COMPOSE_REDIS_DB=0
```

容器访问宿主机服务使用 `host.docker.internal` 而不是 `127.0.0.1`，并限制数据服务的网络来源。即使不启动内置服务，也应保留 Compose 插值所需的本地配置字段。

仅对明确选择的开发/测试数据库执行：

```sh
make migrate-up EXTERNAL=1
# 仅新数据库执行：
make admin-bootstrap EXTERNAL=1 USERNAME=admin NICKNAME=Administrator
make up EXTERNAL=1 WEB=vue
```

`EXTERNAL=1` 跳过内置 MySQL 和 Redis 的启动，不代表跳过迁移；执行迁移或创建管理员前检查目标数据库。

## 3. 本机开发

本机需要 Go 1.26.12 或兼容的更高版本、符合要求的 Node.js（22.x 不低于 22.22.2、24.x 不低于 24.15.0 或 26+），以及各前端声明的 pnpm 版本（推荐 Corepack）。数据服务可由 Docker 提供，也可使用明确配置的本地开发 MySQL 和 Redis。

新项目（根目录）：

```sh
make init
make deps
```

已有根目录配置时跳过 `make init`，按需执行 `make upgrade-env`、`make init-native`。外部数据服务或自定义环境应手动检查本机后端端口与连接地址。

后端（单独终端）：

```sh
cd gin-admin-api
go mod download
make migrate-up
# 仅新数据库执行：
make admin-bootstrap USERNAME=admin NICKNAME=Administrator
make run
```

前端（另一个终端），二选一：

```sh
cd vue-admin-web
test -f .env || cp .env.example .env
corepack enable
pnpm install --frozen-lockfile
pnpm dev
```

或：

```sh
cd react-admin-web
test -f .env || cp .env.example .env
corepack enable
pnpm install --frozen-lockfile
pnpm dev
```

两个管理端都连接真实 API，不包含运行时 Mock 服务。见[前端指南（英文）](frontend.md)。

## 4. 定制项目

### 记录上游来源与同步历史

复制模板或重建 Git 历史前，在**工作区干净的上游模板仓库**中执行以下命令。即使有发布标签，也要保留完整提交 SHA。

```sh
git rev-parse HEAD
git tag --points-at HEAD
```

由开发者或 AI 在**派生项目**根目录的 `AGENTS.md` 中添加以下小节。初始化工具不会自动写入。示例假设项目从 `v0.3.0` 派生并已选用 React，请按实际来源和选择填写。已有前端记录时将其移到这里，只保留一个当前值（`react`、`vue`、`both` 或 `none`）。尚未选定时，等[确认前端](#ai-辅助二次开发的选择规则)后再补该字段。

```markdown
## Upstream Starter

- Repository: https://github.com/lucaq/gin-admin-starter
- Base version: v0.3.0
- Base commit: 993796bafd1cf9699070ddf6400f0b28127c634a
- Admin frontend: react
```

仓库地址须去除凭据。`Base version` 填精确指向来源提交的发布标签，确认该提交没有发布标签时填 `untagged`。使用源码压缩包、浅克隆或给旧项目补记录时，结合最初的下载或导入记录核对上游历史。无法核实的字段逐项填 `unknown`，不要用派生仓库的首个提交、附近的标签或当前最新版推断来源。

**后续同步步骤**

1. 读取原始基线和同步历史，将目标版本解析为完整 SHA，例如 `git rev-parse 'v0.3.0^{commit}'`。在上游仓库比较两次提交，例如从 `v0.2.0` 派生的项目可运行 `git diff --stat v0.2.0 v0.3.0`。有已验证的全量同步记录时，从最近一次全量同步开始比较。单独核对历次局部同步和本地改动。基线不明时，直接比对所需文件并说明不确定之处。
2. 阅读发布说明，核对依赖。按已选前端和 API 逐文件合入所需变更及其依赖，保留本地模块路径、品牌、业务规则、权限、环境和部署配置。核对 Goose 迁移历史和版本号冲突，必要时将结构变化移植为新的本地迁移，保留已执行的迁移。
3. 按项目已确认的 `WEB` 选择运行相关测试和构建，涉及迁移时用隔离数据库验证。验证通过后，在同一节的 `### Sync history` 下追加日期、目标标签及完整 SHA、同步范围、保留差异和验证结果。两个原始基线字段保持不变。只有所有适用组件均已同步并验证，才能记为全量同步。

例如，从 `v0.2.0` 派生的项目只同步了 Worker 文档，检查链接后可按以下格式记录。

```markdown
### Sync history

- YYYY-MM-DD | v0.3.0 (993796bafd1cf9699070ddf6400f0b28127c634a) | 局部同步：仅 Worker 指南 | 未引入任务中心 | 链接检查通过
```

### 运行初始化工具

新派生项目建议**在生成本地凭据前**先运行后端初始化工具。从根目录执行：

```sh
make -C gin-admin-api init-project \
  MODULE=example.com/acme/admin-api NAME='Acme Admin API' \
  DATABASE_NAME=acme_admin REDIS_PREFIX=acme_admin: DRY_RUN=1
```

检查涉及的文件，移除 `DRY_RUN=1` 即可应用。工具更新 Go module 和 import 路径、应用名称、数据库/Redis 默认设置及身份域标识；不会迁移已有数据库，也不会重写真实环境凭据。后端目录仍为 `gin-admin-api/`。

选择所需前端：

```sh
cd vue-admin-web   # 或 react-admin-web
pnpm init:project -- --name 'Acme Admin' --package-name acme-admin-web --short-name 'ACME' --mark AC
```

通过 `pnpm init:project -- --help` 查看 Logo、favicon 等定制参数。已有 API 地址和其他无关本地配置将被保留。Logo 和 favicon 文件为可选项。

派生项目应保留各自业务代码、品牌、环境配置与迁移历史。扩展业务时参考[架构说明](architecture.md)、[后台契约](../gin-admin-api/api/openapi/admin.yaml)和[前台契约](../gin-admin-api/api/openapi/app.yaml)。

## 5. 数据库与认证

唯一可执行迁移来源是 [gin-admin-api/migrations](../gin-admin-api/migrations/)。Goose 使用 `goose_db_version` 记录已执行版本。新增迁移使用新版本号，不重写已经发布的 SQL。通过 `make migrate-up` 或本机后端同名命令迁移；已有数据库先运行 `make migrate-status`。

[数据库结构总览](../gin-admin-api/docs/schema-review.sql)是用于查阅和导出的生成文件，SQL 故意放在注释里。**不要直接执行总览或手工填写迁移版本号。**

```sh
make -C gin-admin-api schema-review
```

生成过程不依赖数据库。后台登录必须通过一次性验证码与独立后台身份校验。会员创建是可信管理命令，不提供公开注册。更多细节见[前后台认证](../gin-admin-api/docs/authentication.md)与[架构说明](architecture.md)。

## 6. 测试与生产部署

安装前端依赖并准备本机工具链后：

```sh
make test-env
make check WEB=both
```

根目录 check 涵盖 Go 格式检查、vet、测试、编译，所选前端测试、构建和 React lint。部分 Go 集成测试要求明确指定隔离 Redis 地址，绝不能指向真实业务数据。详见[后端说明](../gin-admin-api/README.md)。

根目录 Compose 和 Air/Vite 用于本地开发，不是生产部署方案。正式部署时：

- 明确设置 `APP_ENV=production`、彼此独立的管理员与会员强随机密钥，以及真实 MySQL、Redis 凭据；程序拒绝已知开发默认值。
- 数据服务仅限受信任网络，API 和界面通过 HTTPS 反向代理暴露，正确配置允许来源及可信代理。
- 备份并核对目标数据库，按版本执行迁移，部署编译后的后端二进制并使用 systemd 或 PM2 等管理进程；构建所选前端，使用反向代理托管静态 `dist/` 产物。
- 通过 `/healthz` 检查进程存活，`/readyz` 检查依赖就绪。不将内部探针及存储端口直接暴露到公网。

后端另有针对 PM2 流程的[更新脚本](../gin-admin-api/scripts/deploy.sh)。使用前核对环境、Git 拉取、迁移、重启等实际影响；它不是适用于所有环境的无人值守发布或回滚方案。

返回[中文版 README](../README.zh-CN.md)。

## 升级至 v0.4

先阅读[授权升级说明](security-upgrade.md)。先停旧 API 写入和自动重启，备份并演练迁移，部署后检查 `/readyz/admin`。同步切换管理端，保留旧表单草稿供人工核对。
