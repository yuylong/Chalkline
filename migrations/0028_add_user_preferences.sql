-- 个人界面偏好（docs/modules/console.md「显示形式」）：
-- 迭代阶段节点列表与任务列表各支持「卡片 / 纵向列表」两种展示形式，
-- 每人一条、跨设备生效。列值由 app 层白名单校验（INVALID_PARAMETER），
-- 这里的 CHECK 只做兜底，防止绕过用例层写入非法值。

-- +goose Up
CREATE TABLE user_preferences (
    user_id             TEXT        PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    iteration_node_view TEXT        NOT NULL DEFAULT 'card',
    iteration_task_view TEXT        NOT NULL DEFAULT 'card',
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT user_preferences_iteration_node_view_check
        CHECK (iteration_node_view IN ('card', 'list')),
    CONSTRAINT user_preferences_iteration_task_view_check
        CHECK (iteration_task_view IN ('card', 'list'))
);

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
