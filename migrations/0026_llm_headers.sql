-- 大语言模型（BYOK）自定义请求头（docs/domain/integrations.md「大语言模型配置」）：
-- 部分网关（如 OpenCode 类服务）除 Authorization 外还要求额外请求头字段。
-- headers_json 存 JSON 对象文本（{"X-Org-Id":"acme", ...}），值按**非机密**处理：
-- 明文保存、管理台可回显编辑；需要保密的鉴权信息仍走 api_key_enc（Bearer）。
-- 空串 = 沿用环境变量 CHALKLINE_LLM_HEADERS；'{}' = 显式清空（不发送自定义头）。

-- +goose Up
ALTER TABLE llm_configs
    ADD COLUMN headers_json TEXT NOT NULL DEFAULT ''; -- '' = 沿用环境变量；'{}' = 清空

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
