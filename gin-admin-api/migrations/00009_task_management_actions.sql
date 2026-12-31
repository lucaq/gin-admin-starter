-- +goose Up
-- 管理命令、审计和人工触发历史。占位与最终结果在同一事务提交。
CREATE TABLE task_management_actions (
 id VARCHAR(40) PRIMARY KEY,
 operator_id BIGINT UNSIGNED NOT NULL,
 key_hash BINARY(32) NOT NULL,
 fingerprint BINARY(32) NOT NULL,
 rules_version INT NOT NULL DEFAULT 1,
 request_id VARCHAR(128) NOT NULL,
 action VARCHAR(32) NOT NULL,
 resource VARCHAR(32) NOT NULL,
 target_id VARCHAR(512) NOT NULL,
 reason VARCHAR(200) NOT NULL,
 before_state JSON NULL,
 after_state JSON NULL,
 source_job VARCHAR(40) NULL COMMENT '重新发起的原任务，只允许一个后继',
 operation_id VARCHAR(40) NULL,
 committed_at BIGINT NULL,
 UNIQUE KEY uq_actor_key (operator_id,key_hash),
 UNIQUE KEY uq_relaunch (source_job),
 KEY ix_action_target (resource,target_id,committed_at),
 KEY ix_action_time (committed_at,id),
 KEY ix_action_op (operation_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- +goose Down
-- 仅用于空白测试库。
DROP TABLE task_management_actions;
