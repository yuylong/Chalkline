-- 节点详情页「归属任务」展示形式偏好（Issue #51，docs/modules/console.md「显示形式」）：
-- 列表 / 卡片两种展示方式，按用户保存、跨设备生效；默认纵向列表。
-- 列值由 app 层白名单校验（INVALID_PARAMETER），CHECK 兜底。

-- +goose Up
ALTER TABLE user_preferences
    ADD COLUMN iteration_node_task_view TEXT NOT NULL DEFAULT 'list',
    ADD CONSTRAINT user_preferences_iteration_node_task_view_check
        CHECK (iteration_node_task_view IN ('card', 'list'));

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
