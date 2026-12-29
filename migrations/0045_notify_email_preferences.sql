-- 个人邮件通知偏好（Issue #46，docs/modules/identity.md）：
-- user_preferences.email_event_types 存用户希望接收邮件的事件类型白名单；
-- NULL（未设置）= 接收全部事件邮件，显式列表 = 仅接收列表内类型（空数组 = 不接收任何事件邮件）。
-- 事件类型白名单校验在 app 层（INVALID_PARAMETER），列表值随事件演进故不加 CHECK。

-- +goose Up
ALTER TABLE user_preferences
    ADD COLUMN email_event_types TEXT[];

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
