-- 材料轮次（submission_id / round_no）与分轮审批归档。
--
-- 每次材料写入（submit_step / attach_artifact）归入一个提交轮次：
--   - 新落库的 artifacts 带本轮 submission_id 与 round_no；
--   - 被替换的旧行连同原轮次字段复制到 artifact_versions（历史轮次按轮分组）。
-- 换版作废的 gate_approvals 不再直接 DELETE，先整条归档到 approval_history
-- （保留其被评审轮次的 submission_id / round_no），节点详情页与任务详情页
-- 可按轮次容器同时回看该轮材料与评审意见。
--
-- 既有数据保持 round_no = 0 / submission_id = ''：控制台对旧数据回退到按
-- replaced_at 粗分组（同一事务内 now() 一致）。
-- +goose Up
ALTER TABLE artifacts
    ADD COLUMN submission_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN round_no      INT  NOT NULL DEFAULT 0;

ALTER TABLE artifact_versions
    ADD COLUMN submission_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN round_no      INT  NOT NULL DEFAULT 0;

ALTER TABLE gate_approvals
    ADD COLUMN submission_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN round_no      INT  NOT NULL DEFAULT 0;

CREATE TABLE approval_history (
    id            TEXT        PRIMARY KEY,                          -- apvh_ 前缀
    instance_id   TEXT        NOT NULL REFERENCES workflow_instances(id) ON DELETE CASCADE,
    node_id       TEXT        NOT NULL,
    reviewer_id   TEXT        NOT NULL,
    decision      TEXT        NOT NULL CHECK (decision IN ('approve', 'reject')),
    comment       TEXT        NOT NULL DEFAULT '',
    roles         TEXT[]      NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL,                             -- 原评审时间
    submission_id TEXT        NOT NULL DEFAULT '',                  -- 被评审的提交轮次
    round_no      INT         NOT NULL DEFAULT 0,
    archived_at   TIMESTAMPTZ NOT NULL DEFAULT now(),               -- 被换版作废时间
    archived_by   TEXT        NOT NULL DEFAULT ''                   -- 触发换版的提交人
);

CREATE INDEX idx_approval_history_node ON approval_history(instance_id, node_id, round_no DESC, created_at);

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
