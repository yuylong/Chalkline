-- 个人界面偏好默认值修正（docs/modules/console.md「显示形式」）：
-- 任务梳理条目多，纵向列表比卡片看板更利于批量浏览，故任务列表默认改为 list；
-- 阶段节点默认仍为 card（放行的卡片形态）。0028 已发布且只增不改，此处只改列默认值，
-- 已有记录代表用户显式保存过的选择，保持不变。

-- +goose Up
ALTER TABLE user_preferences
    ALTER COLUMN iteration_task_view SET DEFAULT 'list';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
