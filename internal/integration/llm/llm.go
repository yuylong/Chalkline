// Package llm 是大语言模型（BYOK）的出站客户端：OpenAI 兼容的
// POST {baseURL}/chat/completions。管理台配置的地址由 admin 显式指定，
// 属受信出站（与 Webhook 订阅同一信任模型），不走材料快照的白名单；
// 不跟随重定向 + 超时兜底。API Key 只在此处经请求头出站，绝不进日志。
//
// 当前只提供连通性探测（Ping）与最小可用的 Chat，供将来的自动化能力
// （规格草稿、材料摘要、评审预检）复用；本包不写任何领域状态。
package llm

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Message 是一条对话消息（role: system / user / assistant）。
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Config 是一次调用的生效参数（由 app.Service.EffectiveLLM 解析后传入）。
type Config struct {
	BaseURL       string            // 如 https://api.openai.com/v1（末尾斜杠可有可无）
	APIKey        string            // Bearer token；空 = 不带 Authorization 头（如本地 Ollama）
	Model         string            // 如 gpt-4o-mini / qwen2.5:7b
	Headers       map[string]string // 自定义请求头（非机密值；app 层已校验，禁止覆盖鉴权头）
	SkipTLSVerify bool              // 跳过 TLS 证书校验（仅内网自签场景）
	Temperature   float64           // 0–2
	MaxTokens     int               // 0 = 不指定（交给服务端 / 模型默认）
	Timeout       time.Duration     // 0 = 默认 60s
}

// Client 是出站客户端；零值可用。
type Client struct {
	// HTTP 可注入（单测）；nil 时使用默认客户端（不跟随重定向，超时由 Config 决定）。
	HTTP *http.Client
}

// NewClient 构造客户端。
func NewClient() *Client { return &Client{} }

type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// Ping 用一条极短的对话验证连通性（鉴权、地址、模型名）。
func (c *Client) Ping(ctx context.Context, cfg Config) error {
	ping := cfg
	if ping.MaxTokens == 0 {
		ping.MaxTokens = 1
	}
	_, err := c.Chat(ctx, ping, []Message{{Role: "user", Content: "ping"}})
	return err
}

// Chat 发起一次对话补全并返回首个候选的文本。
func (c *Client) Chat(ctx context.Context, cfg Config, messages []Message) (string, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return "", fmt.Errorf("baseUrl 未配置")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return "", fmt.Errorf("model 未配置")
	}
	body, err := json.Marshal(chatRequest{
		Model: cfg.Model, Messages: messages,
		Temperature: cfg.Temperature, MaxTokens: cfg.MaxTokens,
	})
	if err != nil {
		return "", err
	}
	url := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "chalkline-llm/1")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	// 自定义头（如 OpenCode 类网关要求的 X-Org-Id 等）在平台管理的头之后设置；
	// app 层已禁止覆盖 Authorization / Content-Type / User-Agent / Host，这里再兜底跳过。
	for k, v := range cfg.Headers {
		name := http.CanonicalHeaderKey(strings.TrimSpace(k))
		if name == "" || reservedHeader(name) {
			continue
		}
		req.Header.Set(name, v)
	}
	resp, err := c.client(cfg.Timeout, cfg.SkipTLSVerify).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	// 只读前 64KB：错误体足够定位问题，也避免异常大响应占内存。
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("响应状态 %d：%s", resp.StatusCode, errorDetail(raw))
	}
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("响应不是合法 JSON：%w", err)
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", fmt.Errorf("服务端返回错误：%s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("响应缺少 choices")
	}
	return out.Choices[0].Message.Content, nil
}

// reservedHeader 兜底跳过平台管理的头（app 层已校验，这里防历史脏数据/直接调用）。
func reservedHeader(canonical string) bool {
	switch canonical {
	case "Authorization", "Content-Type", "User-Agent", "Host":
		return true
	}
	return false
}

// client 返回出站客户端：不跟随重定向（防 SSRF 跳转），超时取 Config；
// skipVerify 仅用于内网自签证书场景，由管理台显式开启。
func (c *Client) client(timeout time.Duration, skipVerify bool) *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if skipVerify {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 内网自签场景由管理台显式开启
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// errorDetail 抽取错误响应的可读信息（OpenAI 风格 error.message；否则原文截断）。
func errorDetail(raw []byte) string {
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err == nil && out.Error != nil && out.Error.Message != "" {
		return out.Error.Message
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "（空响应体）"
	}
	if len([]rune(s)) > 200 {
		return string([]rune(s)[:200]) + "…"
	}
	return s
}
