-- 大语言模型（BYOK）跳过 TLS 证书校验（docs/domain/integrations.md「大语言模型配置」）：
-- 内网自签 / 自建 OpenAI 兼容网关场景可显式开启；公网必须校验。
-- tls_skip_verify：NULL = 沿用环境变量 CHALKLINE_LLM_TLS_SKIP_VERIFY；
-- true = 跳过证书校验；false = 强制校验。

-- +goose Up
ALTER TABLE llm_configs
    ADD COLUMN tls_skip_verify BOOLEAN; -- NULL = 沿用环境变量

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
