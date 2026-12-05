-- 邮件深层链接的控制台根地址（docs/modules/integration.md「M4 增量：邮箱配置」）：
-- 邮件正文把任务 / 迭代 / 节点 / 产品渲染成可点击链接，指向控制台对应页面，
-- 收件人点一下就跳到网页处理。console_url 存控制台对外地址（如 https://chalkline.example.com）；
-- '' = 沿用环境变量 CHALKLINE_CONSOLE_URL；两者皆空时正文只展示文字，不生成链接。

-- +goose Up
ALTER TABLE smtp_configs
    ADD COLUMN console_url TEXT NOT NULL DEFAULT '';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
