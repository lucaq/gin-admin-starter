-- +goose Up
-- 保留既有任务与代次。缺少准确证据的历史时间不回填。
ALTER TABLE job_operations ADD KEY ix_accept_time (accepted_at,id);
ALTER TABLE jobs
 ADD COLUMN changed_at BIGINT NULL,
 ADD COLUMN finished_at BIGINT NULL,
 ADD KEY ix_job_finish (finished_at,id),
 ADD KEY ix_job_status_finish (status,finished_at),
 ADD KEY ix_job_kind_finish (kind,finished_at);
ALTER TABLE job_attempts
 ADD COLUMN claim_reason VARCHAR(24) NULL,
 ADD KEY ix_execution (execution_at,job_id),
 ADD KEY ix_attempt_start (started_at,job_id,generation),
 ADD KEY ix_holder_time (holder,started_at);
ALTER TABLE outbox_events ADD KEY ix_event_time (occurred_at,id);
ALTER TABLE scheduled_tasks
 ADD COLUMN mode VARCHAR(24) NULL,
 ADD COLUMN job_kind VARCHAR(64) NULL,
 ADD COLUMN capability VARCHAR(128) NULL,
 ADD COLUMN management_version BIGINT UNSIGNED NOT NULL DEFAULT 0;
ALTER TABLE scheduled_task_runs ADD KEY ix_run_operation (operation_id);
ALTER TABLE worker_instances ADD COLUMN runtime_info JSON NULL;
-- 类型没有独立上限时使用无符号整型最大值，旧版领取规则仍然适用。
ALTER TABLE job_limits ADD COLUMN management_version BIGINT UNSIGNED NOT NULL DEFAULT 0;

-- +goose Down
-- 仅用于空白测试库。
ALTER TABLE job_limits DROP COLUMN management_version;
ALTER TABLE worker_instances DROP COLUMN runtime_info;
ALTER TABLE scheduled_task_runs DROP KEY ix_run_operation;
ALTER TABLE scheduled_tasks DROP COLUMN mode,DROP COLUMN job_kind,DROP COLUMN capability,DROP COLUMN management_version;
ALTER TABLE outbox_events DROP KEY ix_event_time;
ALTER TABLE job_attempts DROP KEY ix_holder_time,DROP KEY ix_attempt_start,DROP KEY ix_execution,DROP COLUMN claim_reason;
ALTER TABLE job_operations DROP KEY ix_accept_time;
ALTER TABLE jobs DROP KEY ix_job_finish,DROP KEY ix_job_status_finish,DROP KEY ix_job_kind_finish,DROP COLUMN changed_at,DROP COLUMN finished_at;
