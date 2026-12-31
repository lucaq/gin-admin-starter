# 前后台认证与会话规则

## 默认策略

| | 前台 Member | 后台 Admin |
|---|---|---|
| Access JWT | 1 小时 | 15 分钟 |
| 会话期限 | 每次刷新重新计算 90 天，无固定最长时间 | 闲置 30 分钟，首次登录后最多 24 小时 |
| 多设备登录 | 独立会话，互不影响 | 独立会话，互不影响 |
| 持久层 | 账号在 app_members，会话只在 Redis | admin_sessions（保留审计）+ Redis |
| 主动退出 | 删除当前设备 Redis key | 设置当前数据库记录 revoked_at，删除 Redis key |

配置：ADMIN_JWT_ACCESS_TTL、ADMIN_JWT_REFRESH_TTL（后台绝对最长时间）、ADMIN_AUTH_SESSION_IDLE_TTL、MEMBER_JWT_ACCESS_TTL、MEMBER_JWT_REFRESH_TTL。所有 Go duration 均使用 h/m/s，90 天为 2160h。前后台 secret 和 audience 必须不同；所有运行环境均显式设置不同的 JWT 密钥。新项目使用根目录 `./scripts/init-env.sh` 生成。生产环境拒绝公开开发默认凭据及无效环境名。

## 前台

- 新增 migration 00005，仅创建 app_members 账号表；无 app_sessions 表。
- 每次登录校验用户名、密码、账号状态并生成独立会话 ID。Access JWT 签名包含会员 ID 和会话 ID；Refresh Token 是随机的 opaque token，服务端仅存 SHA-256 摘要。
- Redis：`<prefix>app:session:<uid>:<id>` 为摘要，独立 TTL；`<prefix>app:sessions:<uid>` 为按到期时间排序的会话 ID 索引。两个都存在才算有效。索引丢失时拒绝旧会话，避免误恢复。使用单实例 Redis，与现有模板一致。
- Access：JWT 校验 → DB 账号必须 ACTIVE → Redis 会话存在且在索引中；不更新最后活跃时间，也不保存原始 Access Token。
- Refresh：独立 POST 接口，在账号行锁保护下校验账号状态，Lua 原子比较当前摘要、替换摘要、重置当前会话 TTL 90 天。旧 Access 在原有效期内且会话仍有效时可用（JWT 校验允许 30 秒时钟偏差）；仅当有效会话收到不匹配的 Refresh 摘要时，Lua 原子删除对应设备会话及索引项，因此旧 Refresh 重放会使该设备需要重新登录。Redis 记录已删除或过期则不能重建。
- Logout：DEL 当前会话 key 并清理索引中的 ID，其他设备不受影响。
- 禁用：可信服务调用 member.Service.SetStatus(DISABLED)，在账号行锁保护下修改账号状态并删除该用户索引及全部会话 key；Redis 清理失败仍提交 DISABLED，返回 503。解禁前必须清理成功才能改回 ACTIVE，避免恢复旧会话。不得直接 SQL 改状态；不提供业务封禁白名单、前台公开封禁接口或后台管理 UI。
- 已进入业务处理中的请求不会被强行中断；后续鉴权请求拒绝。
- 账号创建使用可信服务 member.CreateAccount 或交互式管理命令，不提供公开注册。登录按 IP/用户名限流。

## 后台

- 保留现有 admin_sessions、auth_version、revoked_at、登录与操作审计。
- ExpiresAt 固定在首次登录 + ADMIN_JWT_REFRESH_TTL，另按 CreatedAt 限制既有会话，避免升级后旧 7 天记录绕开新策略。
- 真实认证 API 请求使用现有 last_seen_at 记录活动，刷新接口不更新 last_seen_at，也不延长绝对到期时间。任务中心的定时轮询和恢复补查通过 X-Request-Mode 标记 background，继续校验身份及到期时间，跳过活跃时间更新。
- Access/Refresh 均检查数据库账号及会话和 Redis 会话；Refresh 在数据库会话行锁下原子轮换摘要，不延长会话；若有效会话收到不匹配的 Refresh 摘要，或并发轮换导致旧摘要已变化，会尝试撤销该设备会话，成功则返回 401，撤销/缓存清理失败则返回 503。正常轮换后旧 Access 在原 JWT 有效期内且会话仍有效时可用。主动退出设置 revoked_at、删除 Redis key；禁用/密码/角色变更保留既有数据库 auth_version/会话失效逻辑。数据库拒绝旧 token 即使缓存清理失败，Redis key 自然到期。
- 首次登录或管理员重置密码后的账号必须先修改密码。后端根据数据库中的 must_change_password 状态，对其他认证管理/业务 API 返回 403 / MUST_CHANGE_PASSWORD；仅允许读取本人及菜单（用于改密页面）、改密、退出。刷新不会解除限制；成功改密按原机制使旧会话失效。前台会员不受此规则影响。
- 在线列表与账号安全页按实际闲置及绝对时限过滤数据库记录。

## 客户端

- React/Vue 是后台管理 UI，不改为前台会员 UI；两端均在需要请求且收到 401 后，单次并发刷新并重试。晚到的旧 token 401 直接复用已刷新的 token；支持 Web Locks 的浏览器协调同一记忆会话的多个标签页；不支持时仅保证单标签页内并发控制。两端凭证存 localStorage（记住登录）或 sessionStorage（不记住），不是 HttpOnly Cookie。
- Refresh 401 清除当前会话，503、5xx、超时和网络故障保留本地凭证。不要无限重试，也不要无业务请求时后台刷新。网络中断若恰好发生在服务器成功轮换之后、客户端收到新 token 之前，旧 refresh 已失效，可能需重新登录（不放宽重放检查）。
- 未来 iOS / Android / App Web 使用 /api/app/v1 接口实现相同单次刷新规则，移动端凭证存系统安全存储。Web 生产环境应使用 HTTPS；避免 XSS。

## 部署与升级

1. 对照 .env.example 更新环境（必须设置独立的 ADMIN_JWT_SECRET 与 MEMBER_JWT_SECRET，后台旧 168h 需改为 24h）。
2. 按原流程执行 migrate up，新增 app_members 表。
3. 如需创建测试会员，在已配置的测试环境在后端目录使用 `make member-create USERNAME=testmember`（交互输入密码），或在 Compose 中执行 `docker compose run --rm api go run ./cmd/member create --username testmember`。
4. 重启 API 和前端，验证两个 Realm 独立登录。接口契约在 api/openapi/admin.yaml、app.yaml。
5. 测试使用隔离 Redis 地址 AUTH_TEST_REDIS_ADDR；不在生产数据上运行。常规命令：go test ./...，设置该地址后认证集成测试会运行。
