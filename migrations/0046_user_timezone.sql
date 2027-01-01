-- 个人时区偏好（Issue #45，docs/modules/console.md「个人时区」）：
-- user_preferences.timezone 存 IANA 时区名（如 Asia/Shanghai、America/New_York、UTC）；
-- 空串 = 未设置，跟随系统默认时区（TZ，容器默认 Asia/Shanghai）。
-- 合法性由 app 层 time.LoadLocation 校验（INVALID_PARAMETER），这里不加 CHECK。

-- +goose Up
ALTER TABLE user_preferences
    ADD COLUMN timezone TEXT NOT NULL DEFAULT '';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
