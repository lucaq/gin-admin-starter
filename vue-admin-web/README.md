# Vue Admin Web

**Language:** English is the default; choose Simplified Chinese from the sign-in page or header. The preference is saved locally under the configured storage namespace. Only unchanged, code-matched starter seed labels are translated; your own labels and data are preserved.

Vue 3 后台管理前端模板。Node.js 22.22.2+（22.x）或 24.15.0+（24.x），亦支持 26+；使用 package.json 声明的 pnpm 版本。

完整的模板初始化、首次启动和前后端联调步骤统一放在上级目录的 [`README.md`](../README.md)。

已连接 `gin-admin-api` 的真实登录、算术图片验证码、会话、用户、角色、菜单/按钮权限、部门、岗位、字典和审计接口，不提供运行时 Mock 模式。验证码可点击刷新，登录失败后会自动换一张；没有有效验证码时不能提交登录。用户、角色和部门页面会显示后端按角色层级与数据范围计算的可操作结果。字段适配位于 `src/api/admin.ts`，动态页面白名单位于 `src/router/dynamic.ts`。参考项目及许可说明见 [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md)。

## 任务中心

[任务中心](../docs/task-center.zh-CN.md)的七个页面共用 [TaskCenter.vue](src/tasks/TaskCenter.vue)。[model.ts](src/tasks/model.ts) 处理 `/api/admin/v1/tasks` 请求、刷新与原命令查回。管理写入默认关闭，示例数据由[独立 Worker](../docs/worker.zh-CN.md)产生。

## 本地运行（无需启动另一套前端）

Node.js 22.22.2+（22.x）、24.15.0+（24.x）或 26+；按 package.json 的 packageManager 使用 pnpm 11.16.0。

在仓库根目录按 [快速启动说明](../README.md) 准备共享 Gin API、MySQL、Redis 和管理员账号。单独运行本前端：

```bash
cd vue-admin-web
test -f .env || cp .env.example .env
pnpm install --frozen-lockfile
pnpm dev
```

打开 http://localhost:5173（开发服务默认仅监听本机）。`/api` 由开发服务器代理到 `http://127.0.0.1:8080`；可在本地 `.env` 设置 `VITE_DEV_API_TARGET` 指向其它 API 服务，以及调整 `VITE_API_BASE_URL`（默认为 `/api/admin/v1`）。生产静态站点需要反向代理或正确配置 API 地址，不使用 Vite 的开发代理。

所有 `VITE_*` 值均可能进入浏览器构建产物，不得填写数据库密码、JWT 密钥、访问令牌等秘密信息。真实 `.env` 不提交 Git；本地已有文件不需重新复制。

## 派生项目品牌初始化

在本前端目录执行：

```bash
pnpm init:project -- --name "Your Admin" --package-name "your-vue-admin"
pnpm install --frozen-lockfile
pnpm dev
```

初始化更新 package.json 的包名、README 标题，以及 `.env.example` 与本地 `.env` 的品牌字段；已有 API 地址、密码策略及其他非品牌设置保留。本地配置不存在时才从更新后的示例创建。提供 `--logo` 或 `--favicon` 可复制自有公开图片到 public/brand；未经指定的图片配置保持原样。查看全部选项：`pnpm init:project -- --help`。

## 质量检查与预览

```bash
pnpm typecheck
pnpm test
pnpm build
pnpm preview
```

构建输出在 `dist/`，本机预览地址 http://localhost:4173。预览用于本地检查静态构建，不作为生产服务。
