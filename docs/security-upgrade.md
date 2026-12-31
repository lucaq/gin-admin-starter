# v0.4 authorization and rollout · 授权与升级

## Production checklist

1. Back up and rehearse a restore on an isolated copy. Compare staff, role assignments, enabled actions, session expiry, pending operations and receipts. Migration stops before permanent DDL if a disabled permission node has an enabled child. Review affected grants and explicitly disable the affected subtree on the isolated source before retrying. Check custom menu paths and redirects for external schemes. Keep the upstream migration history. Derived applications must allocate their own next unused version and adapt custom projections.
2. Drain **all old API instances**, bootstrap jobs and direct permission writers. Disable automatic restarts. An older process rewrites shared policy on startup. Apply Goose `00011` using `make -C gin-admin-api migrate-up ENV_FILE=/absolute/path/to/verified.env` against the intended database. MySQL DDL commits in stages. Verify one positive revision, all source-to-policy relationships and the Goose version. If interrupted before traffic, restore the clean backup into a separate database and retry. Never forge a migration row.
3. Start the new API against the same MySQL primary and Redis. Check `/healthz` for liveness and `/readyz` for shared dependencies, which is what Compose checks. Route staff traffic only to instances passing `/readyz/admin`. A policy failure returns `503 AUTHORIZATION_UNAVAILABLE` and does not disable a healthy member API. The first protected request and a five-second monitor both recheck the revision. Keep probes internal.
4. Switch the selected clients together. Old staff forms without a version receive 400. Preserve unsaved drafts for comparison. Check ordinary staff access, super administrator, revocation on another instance, one controlled edit and its audit. After new writes, isolate a faulty instance and roll forward. Never restore an older backup over committed work or roll back to the old writer. Exercise Down only on disposable data. Workers require no policy loader.

## Write contract

Staff records carry `edit_revision` as a positive decimal string. Capture it once when opening an editor. Send it as `expected_revision` in PUT, status PATCH and reset-password POST bodies and in the DELETE query. Creation needs no revision. A conflict returns `409 USER_REVISION_CONFLICT`. Reload the record and review the original draft before submitting again. Do not retry automatically. Authentication versions invalidate sessions, while the separate global revision orders authorization changes. Profile edits, passwords and login counters do not republish policies.

Register protected modules under the admin router. Within the system repository, use `authority` for grant writes, `protected` for sensitive writes and the trusted CLI bootstrap for initialization. Carry the original request context, including the server-read revision and audit identity. Use `LockRevision` before any other reads or locks in a custom command transaction. Revalidate mutable resources, permissions and sessions after waits. A mismatched authorization decision returns `409 AUTHORIZATION_CHANGED`. Never edit permission tables outside the publisher. Every authorization writer serializes on one row and republishes the full projection. Size and benchmark this cost before high-volume imports. Policy snapshots come from the primary, with a three-second load budget and up to three attempts.

Critical successes for bootstrap, staff, password, forced logout, roles, permission nodes and departments commit with the mutation. A missing audit rolls back the transaction. Task commands retain their own idempotent ledger. Failed attempts and ordinary HTTP audits are best effort. On `COMMIT_UNKNOWN` or loss of the response, verify current state and audit before deciding to resubmit. On a force-logout response with `X-Session-Cleanup: pending` the MySQL revocation is effective. The residual Redis entry expires by TTL. Check the request ID and Redis health.

## Browser and proxy

Set `ADMIN_AUTH_PASSWORD_MIN_LENGTH` and `VITE_AUTH_PASSWORD_MIN_LENGTH` consistently (10 by default, range 10–72). New passwords need an ASCII letter and digit, the minimum Unicode code point count and at most 72 UTF-8 bytes. Preserve whitespace. Existing passwords are checked against their stored hash. Login and refresh bodies are limited to 8 KiB, task commands to 4 KiB and other JSON to 1 MiB. The API returns 413 before consuming an oversized command. Configure future upload routes separately.

Forward `X-Request-Mode: background` for automatic polling and visibility/network recovery. This only suppresses session activity. Authentication, permissions, idle and absolute deadlines still apply. Ordinary requests and unknown values keep normal activity semantics. Refresh rotates credentials without extending either limit. The member realm ignores the header.

Remembered logins use localStorage, temporary logins use sessionStorage. Both can be read by same-origin scripts. Isolate origins, keep deployment prefixes distinct and serve production builds over TLS. Start with the [Nginx sample](admin-nginx.conf) in report-only mode. Inspect both clients and enforce after review. Use same-origin API and avatar paths. The inline style exception supports both component libraries. Data images support the CAPTCHA. Keep scripts same-origin, avoid HTML injection and allow only reviewed connection origins. Keep query strings, request bodies and credentials out of proxy logs. A gateway may return its own 413.

## Verification

Run `make test-env`, `make check WEB=both`, `make test-authz` and `make test-worker`. The isolated suites require Go, MySQL 8+ utilities and Redis, with a non-root user. The authorization suite also needs OpenSSL. It creates disposable Unix sockets, migrates an empty database and checks four independent API processes. For optional browser tests build both clients, make `playwright-core` available to `scripts/authz-browser.mjs` in a disposable checkout and install Chrome. Run `GIN_AUTHZ_BROWSER=1 make test-authz`. Browser sessions are synthetic and passed on stdin. Use the ordinary single-client checks in a pruned downstream project.

## 中文操作要点

先对备份做还原与升级演练，确认角色关系、动作、旧会话、在途任务和回执。如有父节点停用、子节点仍启用，迁移会在永久结构变更前中止。先核对授权并停用受影响的子树，再重试。检查自定义菜单跳转与头像，使用站内路径。停止旧 API、初始化和所有授权写入，禁止自动重启，再执行 Goose 00011。MySQL DDL 分段提交，中断时保持后台隔离，从干净副本重新演练，不手改迁移版本。公共流量检查 `/readyz`，后台另查 `/readyz/admin`。授权修订只读主库，首个请求主动追赶，五秒自检负责恢复。同步切换管理端，有新写入后采用前滚恢复，禁止新旧写进程混用。

员工编辑、状态和重置在请求体携带打开表单时的字符串版本 `expected_revision`，删除放在查询参数中。旧客户端缺版本返回 400。冲突返回 409，保留有权查看的非敏感草稿并重新核对。权限变更、会话失效、投影发布与关键成功审计同事务。响应中断或结果未知先查事实和审计。强退后缓存清理延迟会返回 `X-Session-Cleanup: pending`，数据库已撤销会话。任务命令继续使用独立幂等账本。

自动轮询和恢复补查传 `X-Request-Mode: background`，不能绕过认证或延长闲置时间。登录和刷新限 8 KiB，任务命令限 4 KiB，普通 JSON 限 1 MiB。新密码默认至少 10 个 Unicode 码点，含 ASCII 字母和数字，最多 72 个 UTF-8 字节。前后端配置保持一致。记住登录与临时登录分别存入 localStorage 和 sessionStorage，同源脚本都可读取。生产环境用 HTTPS，按代理样例先观察 CSP 再强制，保留组件内联样式和验证码图片所需例外。
