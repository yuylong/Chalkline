package api

// handlers_integration.go：SMTP 邮箱配置端点（admin）。
// 全局 provider 配置只有「服务器列表」（handlers_provider_endpoint.go 的 /integration/endpoints）；
// 没有「默认 provider」的启停与地址覆盖。凭据（token / API key）不经本接口读写（红线 8）。

import (
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
)

// getSMTPConfig 读邮箱配置视图（admin；密码永不回显，只报是否已配置）。
func (h *handlers) getSMTPConfig(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetSMTPConfig(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type updateSMTPConfigReq struct {
	Enabled  *bool   `json:"enabled"`
	Host     *string `json:"host"`
	Port     *int    `json:"port"`
	Username *string `json:"username"`
	From     *string `json:"from"`
	// Password 只写不读：留空 = 不修改，空串 = 清除库内密码（回退环境变量）。
	Password *string `json:"password"`
	// TLSMode：none / starttls / tls；空串 = 清除库内设置（回退环境变量）。
	TLSMode *string `json:"tlsMode"`
	// TLSSkipVerify：跳过证书校验（内网自签场景）。
	TLSSkipVerify *bool `json:"tlsSkipVerify"`
	// AuthMethod：auto / plain / login / cram-md5；空串 = 清除库内设置（回退环境变量）。
	AuthMethod *string `json:"authMethod"`
	// ConsoleURL：控制台对外地址（邮件深层链接的根）；空串 = 清除库内设置（回退环境变量）。
	ConsoleURL *string `json:"consoleUrl"`
}

func (h *handlers) updateSMTPConfig(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updateSMTPConfigReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().UpdateSMTPConfig(r.Context(), actor, app.SMTPConfigInput{
		Enabled: req.Enabled, Host: req.Host, Port: req.Port,
		Username: req.Username, From: req.From, Password: req.Password,
		TLSMode: req.TLSMode, TLSSkipVerify: req.TLSSkipVerify,
		AuthMethod: req.AuthMethod,
		ConsoleURL: req.ConsoleURL,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// testSMTPConfig 用当前生效配置向当前登录账号的邮箱发送一封测试邮件
// （admin）。失败返回可展示的错误信息。
func (h *handlers) testSMTPConfig(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().TestSMTPConfig(r.Context(), actor); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true})
}
