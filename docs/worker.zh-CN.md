# 异步任务与分布式定时调度

[English](worker.md) · [环境准备](getting-started.zh-CN.md) · [处理器与调度示例](../gin-admin-api/internal/bootstrap/tasks.go)

API 负责提交，Worker 独立执行。两者使用同一 MySQL 写库、Redis DB 和应用专属的 Redis 前缀。常规启动默认不开 Worker。在[任务中心](task-center.zh-CN.md)可查看任务、计划、回执和实例状态。

## 本地试用

先按使用指南完成独立测试环境的初始化。已有库先备份并执行增量迁移。空白模板默认没有业务处理器，显式开启示例后再启动。以下命令在根目录执行，使用相同的 Compose 项目和环境文件。

~~~sh
WORKER_EXAMPLES_ENABLED=true SCHEDULER_ENABLED=true make up WEB=both WORKER=1
docker compose exec worker /tmp/worker submit sample-1
docker compose exec worker /tmp/worker status sample-1
WORKER_EXAMPLES_ENABLED=true SCHEDULER_ENABLED=true make worker-up REPLICAS=3
make worker-logs
make worker-down
~~~

重复提交相同的示例键返回同一操作。稍后查到 succeeded 与合成报表引用，每个完成事件产生两份本地回执。示例定时计划每分钟触发一次。可选能力 `example:reports` 额外注册按范围触发的计划。示例无需真实用户和外部服务。先停示例调度、等待积压处理完，再关闭示例处理器。命令前的变量只对本次启动生效。

组合启动的 `WORKER=1` 同时开启 API 提交。单独的 `make worker-up` 使用 [独立编排文件](../compose.worker.yaml)，需已有可用且已迁移的写库。独立配置只需数据库、Redis 和 Worker 参数，无需 JWT 密钥。使用相同环境文件运行 `docker compose -f compose.worker.yaml exec worker /tmp/worker status sample-1`。独立生产者需设 `JOBS_ENABLED=true`。使用外部服务时先迁移，再加 `EXTERNAL=1`。原生启动可在独立后端环境文件中设置连接与开关，执行 `make -C gin-admin-api run-worker ENV_FILE=/absolute/path/to/worker.env`。开启示例后也可在同样的进程环境中运行 `go run ./cmd/worker submit sample-1` 和 `status` 子命令。

## 业务接入

在 [API 装配](../gin-admin-api/internal/bootstrap/app.go) 中把 queue 注入对应业务服务。先核权，使用稳定身份域、主体、动作和业务键。单任务可用以下方式提交。

~~~go
req := jobs.Request{Domain: "admin", Subject: actorID, Action: "report",
    Key: originalKey, Target: reportID, Version: revision, Params: normalizedInput}
task := jobs.Task{Kind: "report.generate", Format: 1}
op, created, err := queue.Submit(ctx, req, task)
~~~

已有业务写入时，使用最外层事务同时提交，所有错误都必须返回。以下示例中 saveReport 只使用传入事务。对批量和延迟任务，业务方应把影响语义的分项、范围及计划时间纳入请求摘要。

~~~go
err := queue.Transaction(ctx, func(tx *gorm.DB) error {
    op, first, err := jobs.Accept(tx, req)
    if err != nil || !first {
        return err
    }
    if err := saveReport(tx, op.ID); err != nil {
        return err
    }
    _, err = jobs.Enqueue(tx, op.ID, jobs.Task{
        Kind: "report.generate", Target: req.Target, Version: req.Version,
        AvailableAt: &plannedTime,
    })
    return err
})
~~~

相同键不同参数返回冲突。单任务提交回包丢失用 `queue.Lookup(ctx, req, task)`，显式受理用 `jobs.Lookup(db, req)`。保持绝对计划时间等字段不变。查询错误表示结果未知，不能自动换键重做。操作号不授予读取权限。只保存稳定业务引用，敏感原文、凭据和临时地址不要放入任务或日志。

在 [registerTasks](../gin-admin-api/internal/bootstrap/tasks.go) 注册版本化处理器，在事务外执行耗时工作。处理器响应 ctx 取消，通过最终事务回调重新核权、锁定对象、检查修订并持久化结果。

~~~go
w.Handle("report.generate", 1, func(ctx context.Context, j jobs.Work) jobs.Outcome {
    ref, err := buildReport(ctx, j.Target, j.Version)
    if err != nil {
        return jobs.Outcome{Status: jobs.Retry, Reason: "report_unavailable"}
    }
    return jobs.Outcome{Status: jobs.Succeeded, Result: ref,
        Apply: func(tx *gorm.DB) error { return saveResult(tx, j, ref) }}
})
~~~

- 处理函数可能运行多次。写库校验持有人、代次、租约与整体截止。不同业务键的防重、撤权及过期补偿由业务层负责。普通任务最多执行三次，默认约 2 秒、10 秒加抖动退避。耗尽进入待核对。仅安全可重复的清理义务可声明 Durable。
- 调用外部服务前先成功提交 `j.MarkExternal(ctx, stableID)`。登记失败不发送。有 `j.ExternalID` 时只查原单。无法确认时返回 `jobs.Reconciling`，需要继续查单可指定正数 RetryAfter。取消无法撤回已经发出的请求。
- 用 `jobs.Emit` 在事务内写事件并固定消费者列表。消费回调只做短事务本地写入，和回执一起提交。连续五次失败标记 needs_review。业务负责忽略旧修订、缺口回查。远程操作另入队。

## 时间规则与恢复

注册稳定的计划名称。使用五段式 `scheduler.Cron("0 2 * * *")` 或 `scheduler.Every(30*time.Second)`。间隔至少一秒，精度为微秒。按配置时区计算，UTC 持久化。夏令时缺失时刻跳过，重复时刻分开记录。计划摘要冲突时所有实例暂停该定义并告警，改规则需显式迁移或使用新名称。

| 模式 | 行为 |
| --- | --- |
| Singleton | 主实例触发。可靠任务由任一兼容实例执行 |
| PerInstance | 每个进程独立执行本地短回调，同一计划不重叠 |
| Capability | 实例须具备指定能力和资源范围。可靠任务按范围共享触发，本机回调按实例区分 |

可靠计划填写 JobKind，在同一事务创建触发、任务和计划进度。名称、作用域和 UTC 计划时刻唯一。不同周期可能并行，串行需求用类型限额或业务互斥。Run 回调只用于短时、可重入、可按业务状态补扫的工作。Skip 跳过错过的周期，FireOnce 合并到最近一次，CatchUp 仅限可靠计划，按最多 50 条一批逐期补齐。首次注册从下一时刻开始。启停已登记计划使用内部 Registry.SetEnabled，同一事务更新启用状态和下次触发时间，直接改 enabled 字段不能安全表达停用窗口。进程级计划重启后使用新作用域。未提交结果等待过租接管。

## 配置和排障

| 配置 | 默认值 | 用途 |
| --- | --- | --- |
| JOBS_ENABLED / SCHEDULER_ENABLED / WORKER_EXAMPLES_ENABLED | false | 队列、定时、示例开关 |
| TASK_CENTER_WRITES | false | API 管理写入开关。还需启用 JOBS_ENABLED，并满足相应权限与业务策略 |
| WORKER_CONCURRENCY | 2 | 每实例执行槽，任务与事件共用 |
| WORKER_IDLE_INTERVAL / WORKER_POLL_INTERVAL | 30s / 500ms | 空闲补查上限及故障轮询 |
| WORKER_LEASE_TTL / WORKER_TASK_TIMEOUT | 30s / 5m | 执行租约及单次处理超时，每三分之一租期续约 |
| WORKER_HEARTBEAT_INTERVAL / WORKER_SHUTDOWN_TIMEOUT | 15s / 30s | 心跳及停机等待上限 |
| WORKER_CAPABILITIES | 空 | 逗号分隔的精确范围标识，需在注册处校验适配器 |
| SCHEDULER_TIMEZONE | UTC | 可选 Asia/Shanghai 等 IANA 时区 |
| SCHEDULER_LEASE_TTL / SCHEDULER_RENEW_INTERVAL | 9s / 1500ms | 选主令牌及复核间隔，建议沿用默认组合 |

共享限额在 job_limits，空类型初值 8。类型暂停阻止普通新受理，已有任务继续。排障时按 job_operations → jobs → job_attempts 查询，再核对 outbox_events、event_deliveries、event_receipts。scheduled_task_runs 的 queued 只代表成功触发，按 operation_id 查执行结果。worker_instances 中 stopped_at 有值表示已停止，未停止且写库 Unix 微秒达到 stale_at 为疑似离线，不能据此释放租约。历史默认保留，按业务规划容量。

Redis Stream 只传唤醒提示。通知失败不回滚业务。Worker 在 Redis 不可用时可冷启动，短轮询后自动恢复。API 保留既有认证及就绪保护。正常与降级全局调度都需同一写库的 GET_LOCK，另用一条专用连接。要求支持会话锁、会话空闲超时、Redis Stream、Lua 和过期键。连接复用代理、多主和自动切库需另验。

生产环境在后端目录分别构建 `docker build --target api -t admin-api:local .` 和 `docker build --target worker -t admin-worker:local .`。使用独立生产凭据，Worker 无需 JWT 密钥，容器停止宽限期应超过 Worker 等待上限。先迁移并部署兼容新旧格式的消费者，再启用新生产者。回退前暂停新触发与提交，保留兼容消费者和在途数据。

根目录 `make test-worker` 需非 root Unix 用户、本机 Go、MySQL 服务端和客户端及 redis-server。测试使用临时套接字和隔离数据运行多进程故障回归。未使用专项入口时，部分集成测试会跳过。
