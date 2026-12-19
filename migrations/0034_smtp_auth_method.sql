-- SMTP 认证方式（docs/modules/integration.md「M4 增量：邮箱配置」）：
-- auth_method：'' = 沿用环境变量 CHALKLINE_SMTP_AUTH_METHOD；auto（默认，按服务器声明选择）
-- / plain / login / cram-md5。

-- +goose Up
ALTER TABLE smtp_configs
    ADD COLUMN auth_method TEXT NOT NULL DEFAULT '';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
