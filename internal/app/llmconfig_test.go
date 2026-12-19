package app

// llmconfig_test.go：大模型配置的纯函数测试——视图合并（环境变量默认值 +
// 库内覆盖）、入参校验、运行时解析。Key 永不回显由视图结构保证（无 Key 字段）。

import (
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

func llmTestService() *Service {
	return &Service{LLMDefaults: LLMEnvDefaults{
		Enabled: true, Provider: "openai", BaseURL: "https://env.example/v1",
		Model: "env-model", APIKey: "env-key",
		Temperature: 0.5, MaxTokens: 1000, TimeoutSeconds: 30,
	}}
}

func TestLLMViewEnvDefaults(t *testing.T) {
	s := llmTestService()
	v := s.llmConfigView(store.LLMConfigRow{}, false)
	if !v.Enabled {
		t.Fatal("环境变量启用时应展示启用")
	}
	if v.Provider != "openai" || v.BaseURL != "https://env.example/v1" ||
		v.Model != "env-model" || v.Temperature != 0.5 || v.TimeoutSeconds != 30 {
		t.Fatalf("应展示环境变量默认值: %+v", v)
	}
	if !v.APIKeyConfigured {
		t.Fatal("环境变量 Key 已配置应报 true")
	}
	if v.UpdatedAt != "" || v.UpdatedBy != "" {
		t.Fatal("未保存过不应有更新人/时间")
	}
}

func TestLLMViewRowOverrides(t *testing.T) {
	s := llmTestService()
	row := store.LLMConfigRow{
		Enabled: false, Provider: "custom", BaseURL: "https://console.example/v1",
		Model: "console-model", APIKeyEnc: "enc:v1:xxx",
		Temperature: 0.1, MaxTokens: 2000, TimeoutSeconds: 90,
		UpdatedBy: "usr_1", UpdatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	v := s.llmConfigView(row, true)
	if v.Enabled {
		t.Fatal("库内 enabled 应覆盖默认")
	}
	if v.Provider != "custom" || v.BaseURL != "https://console.example/v1" ||
		v.Model != "console-model" || v.Temperature != 0.1 ||
		v.MaxTokens != 2000 || v.TimeoutSeconds != 90 {
		t.Fatalf("库内非空字段应覆盖环境变量: %+v", v)
	}
	if !v.APIKeyConfigured {
		t.Fatal("库内密文存在应报已配置")
	}
	if v.EnvBaseURL != "https://env.example/v1" {
		t.Fatal("环境变量默认值应保留为只读提示")
	}
}

func TestLLMViewRowEmptyFallsBackToEnv(t *testing.T) {
	s := llmTestService()
	s.LLMDefaults.TLSSkipVerify = true
	v := s.llmConfigView(store.LLMConfigRow{Enabled: true}, true) // 全部留空 = 沿用环境变量
	if v.BaseURL != "https://env.example/v1" || v.Model != "env-model" {
		t.Fatalf("空字段应回退环境变量: %+v", v)
	}
	if !v.APIKeyConfigured {
		t.Fatal("库内无密文但环境变量有 Key 应报已配置")
	}
	if !v.TLSSkipVerify || !v.EnvTLSSkipVerify {
		t.Fatalf("tls_skip_verify 为空应回退环境变量: %+v", v)
	}
	off := false
	v = s.llmConfigView(store.LLMConfigRow{Enabled: true, TLSSkipVerify: &off}, true)
	if v.TLSSkipVerify {
		t.Fatal("库内显式 false 应覆盖环境变量 true")
	}
}

func TestLLMViewNoEnvNoRow(t *testing.T) {
	s := &Service{}
	v := s.llmConfigView(store.LLMConfigRow{}, false)
	if v.Enabled {
		t.Fatal("无配置时默认不启用")
	}
	if v.APIKeyConfigured {
		t.Fatal("无任何 Key 来源应报未配置")
	}
	if v.Temperature != llmDefaultTemperature || v.TimeoutSeconds != llmDefaultTimeout {
		t.Fatalf("缺省应回退内置默认值: %+v", v)
	}
}

func TestValidateLLMInput(t *testing.T) {
	if err := validateLLMInput(LLMConfigInput{}); err == nil {
		t.Fatal("空入参应报错")
	}
	str := func(v string) *string { return &v }
	num := func(v int) *int { return &v }
	flt := func(v float64) *float64 { return &v }

	if err := validateLLMInput(LLMConfigInput{BaseURL: str("api.openai.com")}); err == nil {
		t.Fatal("缺协议的 baseUrl 应报错")
	}
	if err := validateLLMInput(LLMConfigInput{BaseURL: str("https://u:p@api.example/v1")}); err == nil {
		t.Fatal("内嵌凭据的 baseUrl 应报错")
	}
	if err := validateLLMInput(LLMConfigInput{BaseURL: str("https://api.openai.com/v1")}); err != nil {
		t.Fatalf("合法 baseUrl 应通过: %v", err)
	}
	if err := validateLLMInput(LLMConfigInput{BaseURL: str("")}); err != nil {
		t.Fatalf("空 baseUrl（回退环境变量）应通过: %v", err)
	}
	if err := validateLLMInput(LLMConfigInput{Model: str("gpt 4o")}); err == nil {
		t.Fatal("含空白的 model 应报错")
	}
	if err := validateLLMInput(LLMConfigInput{Temperature: flt(2.5)}); err == nil {
		t.Fatal("越界 temperature 应报错")
	}
	if err := validateLLMInput(LLMConfigInput{Temperature: flt(0)}); err != nil {
		t.Fatalf("0 温度应通过: %v", err)
	}
	if err := validateLLMInput(LLMConfigInput{MaxTokens: num(-1)}); err == nil {
		t.Fatal("负数 maxTokens 应报错")
	}
	if err := validateLLMInput(LLMConfigInput{TimeoutSeconds: num(601)}); err == nil {
		t.Fatal("越界 timeoutSeconds 应报错")
	}
	if err := validateLLMInput(LLMConfigInput{TimeoutSeconds: num(0)}); err != nil {
		t.Fatalf("0 超时（默认 60s）应通过: %v", err)
	}
}

func TestParseLLMHeadersStrict(t *testing.T) {
	// 空串 = 沿用环境变量；'{}' = 显式清空。
	if hs, err := parseLLMHeadersStrict(""); err != nil || hs != nil {
		t.Fatalf("空串应合法且返回 nil: %v %v", hs, err)
	}
	if hs, err := parseLLMHeadersStrict("{}"); err != nil || len(hs) != 0 {
		t.Fatalf("'{}' 应合法且为空: %v %v", hs, err)
	}
	// 合法头（含 OpenCode 类网关常见的 X- 前缀字段）。
	hs, err := parseLLMHeadersStrict(`{"X-Org-Id":"acme","X-Client-Version":"1.2"}`)
	if err != nil || hs["X-Org-Id"] != "acme" || hs["X-Client-Version"] != "1.2" {
		t.Fatalf("合法头应解析成功: %v %v", hs, err)
	}
	// 非法场景。
	for name, raw := range map[string]string{
		"非对象":             `["a"]`,
		"非字符串值":           `{"X-N":123}`,
		"非法头名":            `{"X Bad":"v"}`,
		"覆盖鉴权头":           `{"Authorization":"Bearer x"}`,
		"覆盖 Content-Type": `{"Content-Type":"text/plain"}`,
		"换行注入":            "{\"X-N\":\"a\\nb\"}",
		"疑似凭据":            `{"X-Key":"sk-123456"}`,
		"疑似 Bearer":       `{"X-Auth":"Bearer abc"}`,
	} {
		if _, err := parseLLMHeadersStrict(raw); err == nil {
			t.Errorf("%s 应报错，实际通过: %s", name, raw)
		}
	}
}

func TestLLMHeaderNames(t *testing.T) {
	names := llmHeaderNames(`{"X-B":"2","X-A":"1"}`)
	if len(names) != 2 || names[0] != "X-A" || names[1] != "X-B" {
		t.Fatalf("头名应排序返回: %v", names)
	}
	if len(llmHeaderNames("")) != 0 {
		t.Fatal("空配置应无头名")
	}
}

func TestLLMRuntimeHelpers(t *testing.T) {
	rt := LLMRuntime{Enabled: true, BaseURL: "https://x/v1", Model: "m", APIKey: "k"}
	if !rt.Ready() {
		t.Fatal("要素齐全应 Ready")
	}
	if rt.Timeout().Seconds() != llmDefaultTimeout {
		t.Fatalf("超时缺省应为 %ds", llmDefaultTimeout)
	}
	rt.APIKey = ""
	if rt.Ready() {
		t.Fatal("缺 Key 不应 Ready")
	}
	rt.APIKey, rt.Enabled = "k", false
	if rt.Ready() {
		t.Fatal("未启用不应 Ready")
	}
}
