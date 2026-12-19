package store

// llm_config.go：大语言模型（BYOK）配置（docs/domain/integrations.md「大语言模型配置」）。
// 单行配置（config_key='default'）；API Key 只存 AES-GCM 密文（platform.Seal），
// 明文与密钥都不经本层流转。未写入行 = 未配置（不启用任何模型能力）。

import (
	"context"
	"time"
)

// LLMConfigKey 是唯一配置行的键。
const LLMConfigKey = "default"

// LLMConfigRow 是 llm_configs 行。
type LLMConfigRow struct {
	Enabled        bool
	Provider       string
	BaseURL        string
	Model          string
	APIKeyEnc      string // AES-GCM 密文；空 = 未配置（回退环境变量）
	HeadersJSON    string // 自定义请求头 JSON 对象文本；'' = 沿用环境变量；'{}' = 清空
	TLSSkipVerify  *bool  // nil = 沿用环境变量
	Temperature    float64
	MaxTokens      int
	TimeoutSeconds int
	UpdatedBy      string
	UpdatedAt      time.Time
}

const llmConfigCols = `enabled, provider, base_url, model, api_key_enc, headers_json, tls_skip_verify,
	temperature, max_tokens, timeout_seconds, updated_by, updated_at`

func scanLLMConfig(row rowScanner) (LLMConfigRow, error) {
	var c LLMConfigRow
	err := row.Scan(&c.Enabled, &c.Provider, &c.BaseURL, &c.Model, &c.APIKeyEnc, &c.HeadersJSON,
		&c.TLSSkipVerify, &c.Temperature, &c.MaxTokens, &c.TimeoutSeconds, &c.UpdatedBy, &c.UpdatedAt)
	return c, err
}

// LLMConfig 取唯一配置行；ErrNotFound 表示尚未在管理台保存过（未配置）。
func LLMConfig(ctx context.Context, q Querier) (LLMConfigRow, error) {
	return scanLLMConfig(q.QueryRow(ctx,
		`SELECT `+llmConfigCols+` FROM llm_configs WHERE config_key = $1`, LLMConfigKey))
}

// UpsertLLMConfig 写入（或覆盖）配置行。
func UpsertLLMConfig(ctx context.Context, q Querier, row LLMConfigRow) error {
	_, err := q.Exec(ctx,
		`INSERT INTO llm_configs (config_key, enabled, provider, base_url, model, api_key_enc, headers_json,
		   tls_skip_verify, temperature, max_tokens, timeout_seconds, updated_by, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, now())
		 ON CONFLICT (config_key) DO UPDATE SET
		   enabled = EXCLUDED.enabled,
		   provider = EXCLUDED.provider,
		   base_url = EXCLUDED.base_url,
		   model = EXCLUDED.model,
		   api_key_enc = EXCLUDED.api_key_enc,
		   headers_json = EXCLUDED.headers_json,
		   tls_skip_verify = EXCLUDED.tls_skip_verify,
		   temperature = EXCLUDED.temperature,
		   max_tokens = EXCLUDED.max_tokens,
		   timeout_seconds = EXCLUDED.timeout_seconds,
		   updated_by = EXCLUDED.updated_by,
		   updated_at = now()`,
		LLMConfigKey, row.Enabled, row.Provider, row.BaseURL, row.Model,
		row.APIKeyEnc, row.HeadersJSON, row.TLSSkipVerify, row.Temperature, row.MaxTokens,
		row.TimeoutSeconds, row.UpdatedBy)
	return err
}
