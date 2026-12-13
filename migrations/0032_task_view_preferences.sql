-- 个人界面偏好扩展（docs/modules/console.md「展示形式切换」）：
-- 任务详情页「流程节点」与「子任务」各支持卡片 / 列表两种展示形式，
-- 与迭代页偏好同表保存，每人一条、跨设备生效。列值由 app 层白名单校验
-- （INVALID_PARAMETER），CHECK 只做兜底。默认值：节点卡片（放行形态）、
-- 子任务纵向列表（条目多，逐行扫读更高效）。

-- +goose Up
ALTER TABLE user_preferences
    ADD COLUMN task_node_view    TEXT NOT NULL DEFAULT 'card',
    ADD COLUMN task_subtask_view TEXT NOT NULL DEFAULT 'list',
    ADD CONSTRAINT user_preferences_task_node_view_check
        CHECK (task_node_view IN ('card', 'list')),
    ADD CONSTRAINT user_preferences_task_subtask_view_check
        CHECK (task_subtask_view IN ('card', 'list'));

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
