-- 迭代与任务级人员设置（docs/domain/model.md「Iteration 成员」「Task 成员」）。
-- 迭代角色：pm（迭代 PM）/ dev（开发）/ test（测试）/ watcher（跟踪者，访客权限只读）。
-- 任务角色：member（协作成员）/ watcher（跟踪者，访客权限只读）。
-- 成员必须先是产品成员（产品隔离唯一依据不变量 16），加入产品由成员管理负责。

-- +goose Up
CREATE TABLE iteration_members (
    iteration_id TEXT        NOT NULL REFERENCES iterations(id) ON DELETE CASCADE,
    user_id      TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role         TEXT        NOT NULL CHECK (role IN ('pm', 'dev', 'test', 'watcher')),
    created_by   TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (iteration_id, user_id)
);

CREATE INDEX idx_iteration_members_user ON iteration_members(user_id);

CREATE TABLE task_members (
    task_id    TEXT        NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    user_id    TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       TEXT        NOT NULL CHECK (role IN ('member', 'watcher')),
    created_by TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (task_id, user_id)
);

CREATE INDEX idx_task_members_user ON task_members(user_id);

-- 任务计划起止日期（可空；单设一个也可，两个都设时要求 ends_on >= starts_on）。
ALTER TABLE tasks
    ADD COLUMN starts_on DATE,
    ADD COLUMN ends_on   DATE;

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
