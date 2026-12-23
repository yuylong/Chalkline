-- 最近查看排序（docs/modules/console.md「导航结构」）：左侧「产品」菜单展开后的产品与迭代列表
-- 按最后查看时间倒序排列。每人的最近查看 id 列表存服务端、跨设备生效；
-- 去重与截断（最多 20 项，见 app.MaxRecentViews）由 app 层处理。

-- +goose Up
ALTER TABLE user_preferences
    ADD COLUMN recent_product_ids   TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN recent_iteration_ids TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
