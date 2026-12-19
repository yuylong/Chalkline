package api

// handlers_llm.go：大语言模型（BYOK）配置端点（admin）。
// API Key 只写不读：留空 = 不修改，空串 = 清除库内 Key（回退环境变量）。

import (
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
)

// getLLMConfig 读大模型配置视图（admin；Key 永不回显，只报是否已配置）。
func (h *handlers) getLLMConfig(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetLLMConfig(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type updateLLMConfigReq struct {
	Enabled  *bool   `json:"enabled"`
	Provider *string `json:"provider"`
	BaseURL  *string `json:"baseUrl"`
	Model    *string `json:"model"`
	// APIKey 只写不读：留空 = 不修改，空串 = 清除库内 Key（回退环境变量）。
	APIKey *string `json:"apiKey"`
	// HeadersJSON 为 JSON 对象文本（非机密值）；空串 = 清除库内设置回退环境变量，
	// '{}' = 显式清空（不发送自定义头）。
	HeadersJSON *string `json:"headersJson"`
	// TLSSkipVerify 跳过证书校验（内网自签场景）；nil = 不修改。
	TLSSkipVerify  *bool    `json:"tlsSkipVerify"`
	Temperature    *float64 `json:"temperature"`
	MaxTokens      *int     `json:"maxTokens"`
	TimeoutSeconds *int     `json:"timeoutSeconds"`
}

func (h *handlers) updateLLMConfig(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updateLLMConfigReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().UpdateLLMConfig(r.Context(), actor, app.LLMConfigInput{
		Enabled: req.Enabled, Provider: req.Provider, BaseURL: req.BaseURL, Model: req.Model,
		APIKey: req.APIKey, HeadersJSON: req.HeadersJSON, TLSSkipVerify: req.TLSSkipVerify,
		Temperature: req.Temperature, MaxTokens: req.MaxTokens, TimeoutSeconds: req.TimeoutSeconds,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// testLLMConfig 用当前生效配置做一次连通性探测（admin）。
func (h *handlers) testLLMConfig(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().TestLLMConfig(r.Context(), actor); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
