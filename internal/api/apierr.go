package api

import (
	"encoding/json"
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
)

// 统一错误包络（docs/domain/mcp.md）：
//
//	{"error": {"code": "NOT_FOUND", "message": "任务不存在", "hint": "...", "details": {...}, "docs": "..."}}
//
// hint / details / docs 为可选字段。HTTP 层只负责映射与序列化；判定全部在服务端完成，客户端不承担业务规则。
type apiError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Hint    string         `json:"hint,omitempty"`
	Details map[string]any `json:"details,omitempty"`
	Docs    string         `json:"docs,omitempty"`
}

type errorEnvelope struct {
	Error apiError `json:"error"`
}

func writeAPIError(w http.ResponseWriter, status int, body apiError) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{Error: body})
}

// WriteError 按状态码与业务错误码输出统一包络。
func WriteError(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	writeAPIError(w, status, apiError{Code: code, Message: message, Details: details})
}

// WriteAppError 输出 app.Error 的完整包络（含 hint / docs）。
func WriteAppError(w http.ResponseWriter, aerr *app.Error) {
	writeAPIError(w, aerr.Status, apiError{Code: aerr.Code, Message: aerr.Message,
		Hint: aerr.Hint, Details: aerr.GetDetails(), Docs: aerr.Docs})
}

// WriteDomainError 输出领域/引擎错误的统一包络（经 app.MapError 补齐 hint / details / docs）。
func WriteDomainError(w http.ResponseWriter, err error) {
	WriteAppError(w, app.MapError(err))
}
