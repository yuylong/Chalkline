-- 大语言模型（BYOK）配置（docs/domain/integrations.md「大语言模型配置」）：
-- 管理台维护「自带 Key」的大模型接入（OpenAI 兼容协议），未来用于自动化能力
--（如规格草稿、材料摘要、评审预检）。本迁移只做配置存储，不接入任何调用逻辑。
-- API Key 以 AES-GCM 密文落库（platform.Seal，密钥 CHALKLINE_SECRET_KEY），
-- 与 SMTP 密码 / LDAP 绑定密码同属红线 8「凭据不落库」的管理台例外，API 永不回显。
-- 未写入行 = 未配置（不启用任何模型能力）。

-- +goose Up
CREATE TABLE llm_configs (
    config_key      TEXT        PRIMARY KEY,             -- 单行 'default'
    enabled         BOOLEAN     NOT NULL DEFAULT FALSE,  -- false = 不启用大模型能力
    provider        TEXT        NOT NULL DEFAULT '',      -- 展示用标识（openai / azure / ollama / 自建）
    base_url        TEXT        NOT NULL DEFAULT '',      -- API 根地址（OpenAI 兼容，如 https://api.openai.com/v1）
    model           TEXT        NOT NULL DEFAULT '',      -- 默认模型名，如 gpt-4o-mini / qwen2.5:7b
    api_key_enc     TEXT        NOT NULL DEFAULT '',      -- AES-GCM 密文；空 = 未配置（回退环境变量）
    temperature     REAL        NOT NULL DEFAULT 0.2,     -- 采样温度（0–2）
    max_tokens      INT         NOT NULL DEFAULT 0,       -- 单次回复上限；0 = 由服务端 / 模型默认
    timeout_seconds INT         NOT NULL DEFAULT 60,      -- 单次调用超时
    updated_by      TEXT        NOT NULL DEFAULT '',
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
