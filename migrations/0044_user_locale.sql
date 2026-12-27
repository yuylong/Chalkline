-- 控制台界面语言偏好（docs/modules/console.md「界面语言」）：
-- 语言是用户属性，按人保存在 user_preferences.locale，跨设备生效、用户之间互不影响。
-- 首批支持 zh-CN / en-US，默认 zh-CN；列值由 app 层白名单校验（INVALID_PARAMETER），
-- 这里的 CHECK 只做兜底，防止绕过用例层写入非法值。

-- +goose Up
ALTER TABLE user_preferences
    ADD COLUMN locale TEXT NOT NULL DEFAULT 'zh-CN',
    ADD CONSTRAINT user_preferences_locale_check
        CHECK (locale IN ('zh-CN', 'en-US'));

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
