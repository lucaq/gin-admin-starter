-- +goose Up
-- 定义由代码注册，重启只校验定义，不覆盖启停和进度。时间使用写库 Unix 微秒。
CREATE TABLE scheduled_tasks (
    name VARCHAR(96) NOT NULL,
    scope_key VARCHAR(191) NOT NULL,
    definition_hash BINARY(32) NOT NULL,
    schedule_spec VARCHAR(128) NOT NULL,
    timezone VARCHAR(96) NOT NULL,
    misfire VARCHAR(16) NOT NULL,
    conflicted BOOLEAN NOT NULL DEFAULT FALSE COMMENT '定义冲突时所有实例停调，需显式迁移恢复',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    last_at BIGINT NULL,
    next_at BIGINT NULL COMMENT '停用期间为空，恢复时从下一周期开始',
    PRIMARY KEY (name, scope_key),
    KEY ix_due_plan (enabled, next_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 触发与实际执行分开记录。合并补偿时保留覆盖区间。
CREATE TABLE scheduled_task_runs (
    name VARCHAR(96) NOT NULL,
    scope_key VARCHAR(191) NOT NULL,
    planned_at BIGINT NOT NULL,
    range_start BIGINT NOT NULL,
    triggered_at BIGINT NOT NULL,
    trigger_reason VARCHAR(24) NOT NULL,
    worker_id VARCHAR(40) NOT NULL,
    status VARCHAR(24) NOT NULL,
    operation_id VARCHAR(40) NULL,
    finished_at BIGINT NULL,
    PRIMARY KEY (name, scope_key, planned_at),
    KEY ix_run_time (triggered_at),
    FOREIGN KEY (name, scope_key) REFERENCES scheduled_tasks(name, scope_key),
    FOREIGN KEY (operation_id) REFERENCES job_operations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 每次启动一份心跳，离线判断仅用于观测，不授予执行权。
CREATE TABLE worker_instances (
    id VARCHAR(40) PRIMARY KEY,
    version VARCHAR(96) NOT NULL,
    capabilities JSON NOT NULL,
    scheduler_role VARCHAR(24) NOT NULL,
    concurrency INT UNSIGNED NOT NULL,
    active_slots INT UNSIGNED NOT NULL,
    wake_mode VARCHAR(16) NOT NULL,
    started_at BIGINT NOT NULL,
    heartbeat_at BIGINT NOT NULL,
    heartbeat_interval BIGINT NOT NULL,
    stopped_at BIGINT NULL,
    stale_at BIGINT GENERATED ALWAYS AS (heartbeat_at + 3 * heartbeat_interval) STORED,
    KEY ix_heartbeat (heartbeat_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- +goose Down
-- 仅限空白测试库回退。
DROP TABLE worker_instances;
DROP TABLE scheduled_task_runs;
DROP TABLE scheduled_tasks;
