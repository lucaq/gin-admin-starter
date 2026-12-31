-- +goose Up
-- 时间为 Unix 微秒，比较一律使用 MySQL 主库时钟。身份域隔离，标识与业务键区分大小写。
CREATE TABLE job_operations (
    id VARCHAR(40) PRIMARY KEY,
    domain VARCHAR(64) NOT NULL,
    subject VARCHAR(191) NOT NULL,
    action VARCHAR(64) NOT NULL,
    key_hash BINARY(32) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    rules_version SMALLINT UNSIGNED NOT NULL,
    request_id VARCHAR(128) NOT NULL,
    target VARCHAR(191) NOT NULL,
    version VARCHAR(191) NOT NULL,
    status VARCHAR(24) NOT NULL,
    result VARCHAR(191) NOT NULL DEFAULT '',
    accepted_at BIGINT NOT NULL,
    deadline BIGINT NULL,
    finished_at BIGINT NULL,
    UNIQUE KEY uq_operation (domain, subject, action, key_hash),
    KEY ix_target (domain, subject, target, accepted_at),
    KEY ix_deadline (finished_at, deadline),
    KEY ix_trace (request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 空类型为共享总并发预算。可按具体类型追加限额、暂停新受理，已受理义务继续处理。
CREATE TABLE job_limits (
    kind VARCHAR(64) PRIMARY KEY,
    concurrency INT UNSIGNED NOT NULL,
    paused BOOLEAN NOT NULL DEFAULT FALSE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
INSERT INTO job_limits (kind, concurrency) VALUES ('', 8);

-- 可领任务与当前租约。
CREATE TABLE jobs (
    id VARCHAR(40) PRIMARY KEY,
    operation_id VARCHAR(40) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    format INT UNSIGNED NOT NULL,
    target VARCHAR(191) NOT NULL,
    version VARCHAR(191) NOT NULL,
    capability VARCHAR(128) NOT NULL DEFAULT '' COMMENT '能力及资源范围，空值为通用任务',
    durable BOOLEAN NOT NULL,
    status VARCHAR(24) NOT NULL,
    result VARCHAR(191) NOT NULL DEFAULT '',
    reason VARCHAR(64) NOT NULL DEFAULT '',
    ready_at BIGINT NULL COMMENT '下一次可领时间，执行中为租约截止，暂停和终态为空',
    holder VARCHAR(40) NOT NULL DEFAULT '',
    generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    executions INT UNSIGNED NOT NULL DEFAULT 0,
    external_id VARCHAR(191) NULL COMMENT '可能已外发，只能按此标识查单',
    UNIQUE KEY uq_work (operation_id, kind, target),
    KEY ix_schedule (kind, format, capability, ready_at, id),
    KEY ix_running (status, ready_at, kind),
    CONSTRAINT fk_job_operation FOREIGN KEY (operation_id) REFERENCES job_operations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 每次领取单独保留执行和外发证据。
CREATE TABLE job_attempts (
    job_id VARCHAR(40) NOT NULL,
    generation BIGINT UNSIGNED NOT NULL,
    holder VARCHAR(40) NOT NULL,
    started_at BIGINT NOT NULL,
    execution_at BIGINT NULL COMMENT '仅实际执行占用预算，查单和空领取不计',
    intent_at BIGINT NULL,
    external_id VARCHAR(191) NULL,
    finished_at BIGINT NULL,
    outcome VARCHAR(24) NOT NULL,
    reason VARCHAR(64) NOT NULL DEFAULT '',
    PRIMARY KEY (job_id, generation),
    KEY ix_external (external_id),
    CONSTRAINT fk_attempt_job FOREIGN KEY (job_id) REFERENCES jobs(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 同事务写入的事实事件。
CREATE TABLE outbox_events (
    id VARCHAR(40) PRIMARY KEY,
    operation_id VARCHAR(40) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    format INT UNSIGNED NOT NULL,
    target VARCHAR(191) NOT NULL,
    revision BIGINT UNSIGNED NOT NULL,
    occurred_at BIGINT NOT NULL,
    UNIQUE KEY uq_fact (kind, target, revision),
    CONSTRAINT fk_event_operation FOREIGN KEY (operation_id) REFERENCES job_operations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 每个接收者独立排期，消费时短事务锁行，回滚或断开后自动释放。
CREATE TABLE event_deliveries (
    event_id VARCHAR(40) NOT NULL,
    consumer VARCHAR(64) NOT NULL,
    attempts INT UNSIGNED NOT NULL DEFAULT 0,
    ready_at BIGINT NULL,
    reason VARCHAR(64) NOT NULL DEFAULT '',
    PRIMARY KEY (event_id, consumer),
    KEY ix_delivery (consumer, ready_at, event_id),
    CONSTRAINT fk_delivery_event FOREIGN KEY (event_id) REFERENCES outbox_events(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- 本地业务变更与去重回执一起提交。
CREATE TABLE event_receipts (
    event_id VARCHAR(40) NOT NULL,
    consumer VARCHAR(64) NOT NULL,
    processed_at BIGINT NOT NULL,
    PRIMARY KEY (event_id, consumer),
    CONSTRAINT fk_receipt_delivery FOREIGN KEY (event_id, consumer) REFERENCES event_deliveries(event_id, consumer)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- +goose Down
-- 仅供空白环境回退。已有业务数据时须保留历史与在途依据，回退应用应使用兼容版本。
DROP TABLE event_receipts;
DROP TABLE event_deliveries;
DROP TABLE outbox_events;
DROP TABLE job_attempts;
DROP TABLE jobs;
DROP TABLE job_limits;
DROP TABLE job_operations;
