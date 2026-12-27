package app

// llmconfig.go：大语言模型（BYOK）配置用例（docs/domain/integrations.md「大语言模型配置」）。
// 管理台维护「自带 Key」的模型接入（OpenAI 兼容协议）；本文件只做配置的读写与生效解析，
// 不含任何调用逻辑——将来的自动化能力（规格草稿、材料摘要、评审预检）从这里取运行时配置。
// 安全：API Key 经 platform.Seal 加密落库（红线 8 的管理台例外，与 SMTP 密码同源），
// 视图永不回显，只报「是否已配置」；审计只记是否设置，绝不写 Key 本身。

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/platform"
	"github.com/yuylong/Chalkline/internal/store"
)

// llmDefaultTemperature / llmDefaultTimeout 是首次保存与空值回退的默认值。
const (
	llmDefaultTemperature = 0.2
	llmDefaultTimeout     = 60
)

// LLMEnvDefaults 是环境变量提供的模型接入默认值（server 组装层注入）。
// APIKey 只进内存用于运行时回退，绝不序列化或写日志。
type LLMEnvDefaults struct {
	Enabled        bool
	Provider       string
	BaseURL        string
	Model          string
	APIKey         string
	HeadersJSON    string // 自定义请求头 JSON 对象文本（非机密值）
	TLSSkipVerify  bool   // 跳过证书校验（内网自签场景）
	Temperature    float64
	MaxTokens      int
	TimeoutSeconds int
}

// LLMConfigView 是管理台看到的模型配置（合并环境变量默认值与库内覆盖）。
type LLMConfigView struct {
	Enabled          bool    `json:"enabled"`
	Provider         string  `json:"provider"`
	BaseURL          string  `json:"baseUrl"`
	Model            string  `json:"model"`
	Temperature      float64 `json:"temperature"`
	MaxTokens        int     `json:"maxTokens"`
	TimeoutSeconds   int     `json:"timeoutSeconds"`
	APIKeyConfigured bool    `json:"apiKeyConfigured"` // 库内密文或环境变量任一已配置
	// 自定义请求头（非机密值，明文可回显编辑）；'' = 沿用环境变量。
	HeadersJSON    string `json:"headersJson"`
	EnvHeadersJSON string `json:"envHeadersJson"`
	// TLSSkipVerify 跳过证书校验（内网自签场景）；未保存过 = 沿用环境变量。
	TLSSkipVerify bool `json:"tlsSkipVerify"`
	// 环境变量默认值（只读提示，字段留空即沿用）。
	EnvEnabled        bool    `json:"envEnabled"`
	EnvProvider       string  `json:"envProvider"`
	EnvBaseURL        string  `json:"envBaseUrl"`
	EnvModel          string  `json:"envModel"`
	EnvTemperature    float64 `json:"envTemperature"`
	EnvMaxTokens      int     `json:"envMaxTokens"`
	EnvTimeoutSeconds int     `json:"envTimeoutSeconds"`
	EnvTLSSkipVerify  bool    `json:"envTlsSkipVerify"`
	UpdatedBy         string  `json:"updatedBy,omitempty"`
	UpdatedAt         string  `json:"updatedAt,omitempty"`
}

// LLMConfigInput 是配置更新入参（nil 即不改；APIKey 空串 = 清除库内 Key，
// 回退环境变量；字符串字段空串 = 清除库内设置回退环境变量）。
type LLMConfigInput struct {
	Enabled  *bool
	Provider *string
	BaseURL  *string
	Model    *string
	APIKey   *string
	// HeadersJSON 为 JSON 对象文本（非机密值）；空串 = 清除库内设置回退环境变量，
	// '{}' = 显式清空（不发送自定义头）。
	HeadersJSON    *string
	TLSSkipVerify  *bool
	Temperature    *float64
	MaxTokens      *int
	TimeoutSeconds *int
}

// LLMRuntime 是调用方运行时解析出的生效配置（未来能力从这里取）。
type LLMRuntime struct {
	Enabled        bool
	Provider       string
	BaseURL        string
	Model          string
	APIKey         string
	Headers        map[string]string // 自定义请求头（非机密值）；nil = 无
	TLSSkipVerify  bool              // 跳过证书校验（内网自签场景）
	Temperature    float64
	MaxTokens      int
	TimeoutSeconds int
}

// Timeout 归一化超时（0 或负值按默认 60s）。
func (r LLMRuntime) Timeout() time.Duration {
	sec := r.TimeoutSeconds
	if sec <= 0 {
		sec = llmDefaultTimeout
	}
	return time.Duration(sec) * time.Second
}

// Ready 报告是否「可用」：已启用且要素齐全（baseUrl + model + key）。
func (r LLMRuntime) Ready() bool {
	return r.Enabled && r.BaseURL != "" && r.Model != "" && r.APIKey != ""
}

// GetLLMConfig 读配置视图（admin）。
func (s *Service) GetLLMConfig(ctx context.Context, actor Actor) (LLMConfigView, error) {
	if !actor.IsAdmin {
		return LLMConfigView{}, RoleRequiredFor(actor, "admin", "需要 admin 管理大模型配置")
	}
	row, err := store.LLMConfig(ctx, s.DB.Q())
	stored := true
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			return LLMConfigView{}, err
		}
		stored = false
	}
	return s.llmConfigView(row, stored), nil
}

// UpdateLLMConfig 保存模型配置（admin，写审计；Key 只落密文，审计只记是否设置）。
func (s *Service) UpdateLLMConfig(ctx context.Context, actor Actor, in LLMConfigInput) (LLMConfigView, error) {
	if !actor.IsAdmin {
		return LLMConfigView{}, RoleRequiredFor(actor, "admin", "需要 admin 管理大模型配置")
	}
	if err := validateLLMInput(in); err != nil {
		return LLMConfigView{}, err
	}
	var apiKeyEnc string
	if in.APIKey != nil && strings.TrimSpace(*in.APIKey) != "" {
		enc, err := platform.Seal(s.SecretKey, *in.APIKey)
		if err != nil {
			return LLMConfigView{}, Invalid("API Key 加密失败：请设置 CHALKLINE_SECRET_KEY（或 CHALKLINE_JWT_SECRET）后重试")
		}
		apiKeyEnc = enc
	}
	var row store.LLMConfigRow
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		cur, err := store.LLMConfig(ctx, q)
		switch {
		case err == nil:
			row = cur
		case errors.Is(err, store.ErrNotFound):
			// 首次保存：环境变量默认值打底，缺省项用内置默认。
			env := s.LLMDefaults
			row = store.LLMConfigRow{
				Enabled: env.Enabled, Provider: env.Provider, BaseURL: env.BaseURL,
				Model: env.Model, HeadersJSON: env.HeadersJSON,
				Temperature: env.Temperature, MaxTokens: env.MaxTokens,
				TimeoutSeconds: env.TimeoutSeconds,
			}
			if row.Temperature <= 0 {
				row.Temperature = llmDefaultTemperature
			}
			if row.TimeoutSeconds <= 0 {
				row.TimeoutSeconds = llmDefaultTimeout
			}
		default:
			return err
		}
		if in.Enabled != nil {
			row.Enabled = *in.Enabled
		}
		if in.Provider != nil {
			row.Provider = strings.TrimSpace(*in.Provider)
		}
		if in.BaseURL != nil {
			row.BaseURL = strings.TrimRight(strings.TrimSpace(*in.BaseURL), "/")
		}
		if in.Model != nil {
			row.Model = strings.TrimSpace(*in.Model)
		}
		if in.APIKey != nil {
			if strings.TrimSpace(*in.APIKey) == "" {
				row.APIKeyEnc = "" // 清除（含纯空白）：回退环境变量 Key
			} else {
				row.APIKeyEnc = apiKeyEnc
			}
		}
		if in.HeadersJSON != nil {
			row.HeadersJSON = strings.TrimSpace(*in.HeadersJSON)
		}
		if in.TLSSkipVerify != nil {
			row.TLSSkipVerify = in.TLSSkipVerify
		}
		if in.Temperature != nil {
			row.Temperature = *in.Temperature
		}
		if in.MaxTokens != nil {
			row.MaxTokens = *in.MaxTokens
		}
		if in.TimeoutSeconds != nil {
			row.TimeoutSeconds = *in.TimeoutSeconds
		}
		row.UpdatedBy = actor.UserID
		if err := store.UpsertLLMConfig(ctx, q, row); err != nil {
			return err
		}
		// 审计只记接入要素与「是否更换 Key」，绝不写 Key 本身。
		return audit(ctx, q, actor, "integration.llm.update", "llm", store.LLMConfigKey, map[string]any{
			"enabled": row.Enabled, "provider": row.Provider, "base_url": row.BaseURL,
			"model": row.Model, "temperature": row.Temperature,
			"max_tokens": row.MaxTokens, "timeout_seconds": row.TimeoutSeconds,
			"tls_skip_verify": llmSkipVerify(row.TLSSkipVerify),
			"api_key_set":     row.APIKeyEnc != "",
			// 自定义头按非机密处理，审计只记数量与名称（不记值）。
			"headers_count": len(parseLLMHeaders(row.HeadersJSON)),
			"headers_names": llmHeaderNames(row.HeadersJSON),
		})
	})
	if err != nil {
		return LLMConfigView{}, err
	}
	row.UpdatedAt = s.Now().UTC()
	return s.llmConfigView(row, true), nil
}

// EffectiveLLM 解析当前生效的模型配置（未来能力调用前解析；管理台保存后立即生效）。
// 密钥不符导致解密失败时按「Key 未配置」降级并告警，不阻断调用方。
func (s *Service) EffectiveLLM(ctx context.Context) (LLMRuntime, error) {
	row, err := store.LLMConfig(ctx, s.DB.Q())
	stored := true
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			return LLMRuntime{}, err
		}
		stored = false
	}
	env := s.LLMDefaults
	rt := LLMRuntime{
		Enabled: env.Enabled, Provider: env.Provider, BaseURL: env.BaseURL,
		Model: env.Model, APIKey: env.APIKey,
		Headers:       parseLLMHeaders(env.HeadersJSON),
		TLSSkipVerify: env.TLSSkipVerify,
		Temperature:   env.Temperature, MaxTokens: env.MaxTokens,
		TimeoutSeconds: env.TimeoutSeconds,
	}
	if rt.Temperature <= 0 {
		rt.Temperature = llmDefaultTemperature
	}
	if rt.TimeoutSeconds <= 0 {
		rt.TimeoutSeconds = llmDefaultTimeout
	}
	if stored {
		rt.Enabled = row.Enabled
		if row.Provider != "" {
			rt.Provider = row.Provider
		}
		if row.BaseURL != "" {
			rt.BaseURL = row.BaseURL
		}
		if row.Model != "" {
			rt.Model = row.Model
		}
		if row.HeadersJSON != "" {
			rt.Headers = parseLLMHeaders(row.HeadersJSON)
		}
		if row.TLSSkipVerify != nil {
			rt.TLSSkipVerify = *row.TLSSkipVerify
		}
		if row.Temperature > 0 {
			rt.Temperature = row.Temperature
		}
		rt.MaxTokens = row.MaxTokens
		if row.TimeoutSeconds > 0 {
			rt.TimeoutSeconds = row.TimeoutSeconds
		}
		if row.APIKeyEnc != "" {
			key, err := platform.Open(s.SecretKey, row.APIKeyEnc)
			if err != nil {
				s.Log.Warn("大模型 API Key 解密失败，按未配置降级（检查 CHALKLINE_SECRET_KEY 是否变更）")
				rt.APIKey = ""
			} else {
				rt.APIKey = key
			}
		}
	}
	return rt, nil
}

// TestLLMConfig 用当前生效配置做一次连通性探测（admin；写审计）。
// 探测实现经依赖倒置注入（server 组装层用 integration 的 LLM 客户端），
// 失败返回 LLM_TEST_FAILED（502），错误信息可直接展示给管理台。
func (s *Service) TestLLMConfig(ctx context.Context, actor Actor) error {
	if !actor.IsAdmin {
		return RoleRequiredFor(actor, "admin", "需要 admin 测试大模型配置")
	}
	if s.LLMTest == nil {
		return Internal(errors.New("大模型探测通道未装配"))
	}
	rt, err := s.EffectiveLLM(ctx)
	if err != nil {
		return err
	}
	if !rt.Ready() {
		return Invalid("大模型未启用或配置不完整（需要 baseUrl / model / API Key），请补全并保存后重试")
	}
	if err := s.LLMTest(ctx, rt); err != nil {
		return &Error{Status: http.StatusBadGateway, Code: "LLM_TEST_FAILED",
			Message: "大模型测试失败：" + err.Error()}
	}
	return audit(ctx, s.DB.Q(), actor, "integration.llm.test", "llm", store.LLMConfigKey,
		map[string]any{"provider": rt.Provider, "base_url": rt.BaseURL, "model": rt.Model})
}

// llmConfigView 合并环境变量默认值与库内覆盖（Key 只报布尔，永不回显）。
func (s *Service) llmConfigView(row store.LLMConfigRow, stored bool) LLMConfigView {
	env := s.LLMDefaults
	v := LLMConfigView{
		Enabled: env.Enabled, Provider: env.Provider, BaseURL: env.BaseURL, Model: env.Model,
		Temperature: env.Temperature, MaxTokens: env.MaxTokens, TimeoutSeconds: env.TimeoutSeconds,
		HeadersJSON: env.HeadersJSON, EnvHeadersJSON: env.HeadersJSON,
		TLSSkipVerify: env.TLSSkipVerify,
		EnvEnabled:    env.Enabled, EnvProvider: env.Provider, EnvBaseURL: env.BaseURL,
		EnvModel: env.Model, EnvTemperature: env.Temperature, EnvMaxTokens: env.MaxTokens,
		EnvTimeoutSeconds: env.TimeoutSeconds, EnvTLSSkipVerify: env.TLSSkipVerify,
	}
	if v.Temperature <= 0 {
		v.Temperature = llmDefaultTemperature
	}
	if v.EnvTemperature <= 0 {
		v.EnvTemperature = llmDefaultTemperature
	}
	if v.TimeoutSeconds <= 0 {
		v.TimeoutSeconds = llmDefaultTimeout
	}
	if v.EnvTimeoutSeconds <= 0 {
		v.EnvTimeoutSeconds = llmDefaultTimeout
	}
	v.APIKeyConfigured = env.APIKey != ""
	if stored {
		v.Enabled = row.Enabled
		if row.Provider != "" {
			v.Provider = row.Provider
		}
		if row.BaseURL != "" {
			v.BaseURL = row.BaseURL
		}
		if row.Model != "" {
			v.Model = row.Model
		}
		if row.HeadersJSON != "" {
			v.HeadersJSON = row.HeadersJSON
		}
		if row.TLSSkipVerify != nil {
			v.TLSSkipVerify = *row.TLSSkipVerify
		}
		if row.Temperature > 0 {
			v.Temperature = row.Temperature
		}
		v.MaxTokens = row.MaxTokens
		if row.TimeoutSeconds > 0 {
			v.TimeoutSeconds = row.TimeoutSeconds
		}
		v.APIKeyConfigured = row.APIKeyEnc != "" || env.APIKey != ""
		v.UpdatedBy = row.UpdatedBy
		if !row.UpdatedAt.IsZero() {
			v.UpdatedAt = row.UpdatedAt.UTC().Format(time.RFC3339)
		}
	}
	return v
}

// validateLLMInput 校验更新入参：baseUrl 为 http(s) 绝对地址且不内嵌凭据、
// temperature ∈ [0, 2]、maxTokens ≥ 0、timeoutSeconds ∈ [0, 600]。
// 空串表示清除库内设置回退环境变量，因此字符串字段允许为空。
func validateLLMInput(in LLMConfigInput) error {
	if in.Enabled == nil && in.Provider == nil && in.BaseURL == nil && in.Model == nil &&
		in.APIKey == nil && in.HeadersJSON == nil && in.TLSSkipVerify == nil &&
		in.Temperature == nil && in.MaxTokens == nil && in.TimeoutSeconds == nil {
		return Invalid("至少提供一个配置字段")
	}
	if in.HeadersJSON != nil {
		if _, err := parseLLMHeadersStrict(*in.HeadersJSON); err != nil {
			return err
		}
	}
	if in.BaseURL != nil {
		if _, err := normalizeBaseURL(*in.BaseURL); err != nil {
			return err
		}
	}
	if in.Model != nil {
		m := strings.TrimSpace(*in.Model)
		if strings.ContainsAny(m, " \t\r\n") {
			return Invalid("model %q 非法，不应包含空白字符", m)
		}
	}
	if in.Temperature != nil && (*in.Temperature < 0 || *in.Temperature > 2) {
		return Invalid("temperature %.2f 非法，应在 0–2", *in.Temperature)
	}
	if in.MaxTokens != nil && *in.MaxTokens < 0 {
		return Invalid("maxTokens %d 非法，应不小于 0（0 = 使用模型默认）", *in.MaxTokens)
	}
	if in.TimeoutSeconds != nil && (*in.TimeoutSeconds < 0 || *in.TimeoutSeconds > 600) {
		return Invalid("timeoutSeconds %d 非法，应在 0–600（0 = 默认 60s）", *in.TimeoutSeconds)
	}
	return nil
}

// llmReservedHeaders 是平台自己管理的头：不允许自定义覆盖，避免绕过鉴权语义。
var llmReservedHeaders = map[string]bool{
	"authorization": true, "content-type": true, "user-agent": true, "host": true,
}

// llmHeaderNameRE 是 RFC 7230 token（HTTP 头名合法字符集），避免引入 x/net 依赖。
var llmHeaderNameRE = regexp.MustCompile(`^[!#$%&'*+\-.^_` + "`" + `|~0-9A-Za-z]+$`)

func llmValidHeaderName(s string) bool { return llmHeaderNameRE.MatchString(s) }

// parseLLMHeadersStrict 严格解析并校验自定义头 JSON 对象：
//   - 空串 = 合法（沿用环境变量）；'{}' = 合法（显式清空）；
//   - 必须是 JSON 对象，键为合法 HTTP 头名，值为字符串；
//   - 禁止覆盖 Authorization / Content-Type / User-Agent / Host；
//   - 值不得含换行（防 HTTP 头注入），也不得内嵌凭据样式（sk- / Bearer 等）。
func parseLLMHeadersStrict(raw string) (map[string]string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(v), &obj); err != nil {
		return nil, Invalid("headersJson 必须是 JSON 对象（如 {\"X-Org-Id\":\"acme\"}）：%v", err)
	}
	out := make(map[string]string, len(obj))
	for k, val := range obj {
		name := strings.TrimSpace(k)
		if !llmValidHeaderName(name) {
			return nil, Invalid("自定义头名称 %q 非法", k)
		}
		if llmReservedHeaders[strings.ToLower(name)] {
			return nil, Invalid("自定义头 %q 由平台管理，不可覆盖（鉴权请用 apiKey）", name)
		}
		s, ok := val.(string)
		if !ok {
			return nil, Invalid("自定义头 %q 的值必须是字符串", name)
		}
		if strings.ContainsAny(s, "\r\n") {
			return nil, Invalid("自定义头 %q 的值不得包含换行", name)
		}
		if llmLooksLikeSecret(s) {
			return nil, Invalid("自定义头 %q 的值疑似凭据（sk- / Bearer / token 等）；机密请配置在 apiKey 中", name)
		}
		out[name] = s
	}
	return out, nil
}

// llmLooksLikeSecret 粗筛疑似凭据的值（自定义头按非机密处理，避免误存 Key）。
func llmLooksLikeSecret(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	for _, p := range []string{"sk-", "bearer ", "apikey:", "api_key:", "token:"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// parseLLMHeaders 宽松解析（运行时用）：非法内容按「无自定义头」处理并告警，
// 不阻断调用；严格校验已在保存时完成，这里只兜底环境变量的历史脏数据。
func parseLLMHeaders(raw string) map[string]string {
	hs, err := parseLLMHeadersStrict(raw)
	if err != nil {
		return nil
	}
	if len(hs) == 0 {
		return nil
	}
	return hs
}

// llmSkipVerify 解析库内可空布尔（nil = 沿用环境变量，审计记 false）。
func llmSkipVerify(v *bool) bool { return v != nil && *v }

// llmHeaderNames 取头名称列表（审计只记名称，不记值）。
func llmHeaderNames(raw string) []string {
	hs := parseLLMHeaders(raw)
	names := make([]string, 0, len(hs))
	for k := range hs {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
