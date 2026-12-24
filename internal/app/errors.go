// Package app 是用例编排层：事务边界、跨聚合操作、权限判定（docs/structure.md）。
// 本文件定义对外错误类型：api/mcp 只做错误码转换，不重复判定。
package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// Error 是对外错误的统一形态，携带 mcp.md 错误码与 HTTP 状态。
type Error struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *Error) Error() string { return e.Message }

// Details 兜底空 map。
func (e *Error) GetDetails() map[string]any {
	if e.Details == nil {
		return map[string]any{}
	}
	return e.Details
}

// 常用构造器。
func NotFound(format string, args ...any) *Error {
	return &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: fmt.Sprintf(format, args...)}
}
func RoleRequired(format string, args ...any) *Error {
	return &Error{Status: http.StatusForbidden, Code: "ROLE_REQUIRED", Message: fmt.Sprintf(format, args...)}
}
func Unauthorized(format string, args ...any) *Error {
	return &Error{Status: http.StatusUnauthorized, Code: "UNAUTHORIZED", Message: fmt.Sprintf(format, args...)}
}
func Invalid(format string, args ...any) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "INVALID_PARAMETER", Message: fmt.Sprintf(format, args...)}
}

// MCPApproveForbidden 表示 MCP 网关不允许直接评审通过：通过前必须完成线下讨论评议，
// 通过只能在控制台界面由评审人点击确认；MCP 仅开放驳回并填写理由。
func MCPApproveForbidden() *Error {
	return &Error{Status: http.StatusForbidden, Code: "MCP_APPROVE_FORBIDDEN",
		Message: "MCP 不支持评审通过：评审通过只能在控制台界面由评审人点击确认（线下讨论评议后）；MCP 仅支持驳回并填写理由"}
}
func StageNotAllowedTask(node, stage string, kind planning.TaskKind) *Error {
	return &Error{Status: http.StatusConflict, Code: "STAGE_NOT_ALLOW_TASK",
		Message: fmt.Sprintf("当前阶段 %s（节点 %s）不允许创建 %s 类型任务，模板未在 allows_task_kinds 中声明该类型", stage, node, kind)}
}
func TaskNotDeletable(format string, args ...any) *Error {
	return &Error{Status: http.StatusConflict, Code: "TASK_NOT_DELETABLE", Message: fmt.Sprintf(format, args...)}
}

// CancelRequestPending 表示该任务已有待审批的中止请求（同一任务同时至多一条）。
func CancelRequestPending(format string, args ...any) *Error {
	return &Error{Status: http.StatusConflict, Code: "CANCEL_REQUEST_PENDING", Message: fmt.Sprintf(format, args...)}
}

// ProvidersLocked 表示迭代 provider 绑定已冻结（已提交成果物或迭代终态，不变量 22）。
func ProvidersLocked(format string, args ...any) *Error {
	return &Error{Status: http.StatusConflict, Code: "PROVIDERS_LOCKED", Message: fmt.Sprintf(format, args...)}
}

// WorkflowInUse 表示模板仍被产品当作默认模板引用：归档会让这些产品新建迭代 / 任务失败。
func WorkflowInUse(refs []string) *Error {
	return &Error{Status: http.StatusConflict, Code: "WORKFLOW_IN_USE",
		Message: fmt.Sprintf("模板仍被 %d 个产品作为默认模板引用：%s；归档会让它们无法新建迭代 / 任务，请先在产品详情里改用其他模板",
			len(refs), strings.Join(refs, "；")),
		Details: map[string]any{"products": refs}}
}
func TreeDepthExceeded(what string, depth, max int) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "TREE_DEPTH_EXCEEDED",
		Message: fmt.Sprintf("%s深度 %d 超过上限 %d", what, depth, max)}
}

// InvalidArtifactRef 表示材料引用非法（不变量 14）。
func InvalidArtifactRef(err error) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "INVALID_ARTIFACT_REF", Message: err.Error()}
}

// FileTooLarge 表示上传文件超过单文件大小上限（不变量 25，422）。
func FileTooLarge(max int64) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "FILE_TOO_LARGE",
		Message: fmt.Sprintf("文件超过大小上限 %d 字节", max)}
}

// LLMNotConfigured 表示平台 BYOK 大模型未配置：AI 摘要 / AI 预评审等能力不可用。
// 消息直接引导到管理员配置，避免调用方误判为参数错误。
func LLMNotConfigured() *Error {
	return &Error{Status: http.StatusServiceUnavailable, Code: "LLM_NOT_CONFIGURED",
		Message: "平台尚未配置大模型（BYOK）：请先由管理员在控制台「大模型配置」页完成配置（或设置 CHALKLINE_LLM_* 环境变量）后重试"}
}

// LLMCallFailed 表示大模型调用失败（上游错误，502；消息可展示给用户）。
func LLMCallFailed(err error) *Error {
	return &Error{Status: http.StatusBadGateway, Code: "LLM_CALL_FAILED",
		Message: "大模型调用失败：" + err.Error()}
}
func Internal(err error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: "INTERNAL_ERROR", Message: "服务内部错误"}
}
func stateConflict() *Error {
	return &Error{Status: http.StatusConflict, Code: "STATE_CONFLICT", Message: workflow.ErrStateConflict.Error()}
}

// AsError 解包 *Error；非本层错误统一 INTERNAL_ERROR（不泄露内部细节）。
func AsError(err error) *Error {
	var aerr *Error
	if errors.As(err, &aerr) {
		return aerr
	}
	return Internal(err)
}

// wrapNotFound 把存储 ErrNotFound 翻译为 404（上下文由调用方补齐）。
func wrapNotFound(err error, notFoundMsg string) error {
	if errors.Is(err, store.ErrNotFound) {
		return NotFound("%s", notFoundMsg)
	}
	return err
}

// MapError 把领域/引擎错误翻译为对外错误（mcp.md 错误码表）。
func MapError(err error) *Error {
	var aerr *Error
	if errors.As(err, &aerr) {
		return aerr
	}
	switch {
	case errors.Is(err, workflow.ErrNotReady):
		return &Error{Status: http.StatusConflict, Code: "NOT_READY", Message: err.Error()}
	case errors.Is(err, workflow.ErrGateBlocked):
		return &Error{Status: http.StatusConflict, Code: "GATE_BLOCKED", Message: err.Error()}
	case errors.Is(err, workflow.ErrInvalidTransition):
		return &Error{Status: http.StatusConflict, Code: "INVALID_TRANSITION", Message: err.Error()}
	case errors.Is(err, workflow.ErrStateConflict):
		return stateConflict()
	case errors.Is(err, workflow.ErrArtifactMissing):
		return &Error{Status: http.StatusUnprocessableEntity, Code: "ARTIFACT_MISSING", Message: err.Error()}
	case errors.Is(err, workflow.ErrNodeNotFound):
		return NotFound("%s", err.Error())
	case errors.Is(err, workflow.ErrInvalidDefinition):
		return Invalid("%s", err.Error())
	case errors.Is(err, identity.ErrValidation),
		errors.Is(err, product.ErrValidation),
		errors.Is(err, planning.ErrValidation):
		return Invalid("%s", err.Error())
	default:
		return Internal(err)
	}
}
