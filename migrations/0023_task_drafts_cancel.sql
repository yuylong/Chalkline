-- 任务草稿与实例级中止（docs/domain/model.md 不变量 5 / 23 / 24）。
-- 草稿：任意阶段可建，不占编号（number 存 draft:<id> 占位，转正时更新为正式编号）、
-- 不实例化任务流；转正后才受「不可删除、只能中止」约束。
-- 中止：workflow_instances.cancelled_at 由引擎在审批通过后置位（红线 1：状态只能经引擎修改）；
-- task_cancel_requests 记录中止请求与审批留痕。

-- +goose Up
ALTER TABLE tasks ADD COLUMN is_draft BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE workflow_instances ADD COLUMN cancelled_at TIMESTAMPTZ;

CREATE TABLE task_cancel_requests (
    id           TEXT        PRIMARY KEY,                  -- tcr_ 前缀
    task_id      TEXT        NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    reason       TEXT        NOT NULL,
    requested_by TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    decided_by   TEXT        NOT NULL DEFAULT '',
    comment      TEXT        NOT NULL DEFAULT '',           -- 驳回必填
    decided_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_task_cancel_requests_task ON task_cancel_requests(task_id);
CREATE INDEX idx_task_cancel_requests_pending ON task_cancel_requests(status) WHERE status = 'pending';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
