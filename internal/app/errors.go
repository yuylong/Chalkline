// Package app 是用例编排层：事务边界、跨聚合操作、权限判定（docs/structure.md）。
// 本文件定义对外错误类型：api/mcp 只做错误码转换，不重复判定。
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// 错误 docs 字段指向的仓库文档锚点（便于人查阅规则出处）。
const (
	docsWorkflowAllowsTaskKinds = "docs/domain/workflow.md#allows_task_kinds"
	docsWorkflowGate            = "docs/domain/workflow.md#gate"
	docsModelArtifactRef        = "docs/domain/model.md#artifact-ref"
	docsModelPermissions        = "docs/domain/model.md#permissions"
)

// Error 是对外错误的统一形态，携带 mcp.md 错误码与 HTTP 状态。
// Hint / Docs 是可选字段：hint 可直接转述给人，docs 指向仓库内规则说明锚点。
type Error struct {
	Status  int
	Code    string
	Message string
	Hint    string
	Details map[string]any
	Docs    string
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
	return &Error{Status: http.StatusForbidden, Code: "ROLE_REQUIRED",
		Message: fmt.Sprintf(format, args...),
		Hint:    "当前账号缺少所需角色：请联系管理员或相应的角色持有者授权后再试",
		Docs:    docsModelPermissions}
}

// RoleRequiredFor 构造 403 ROLE_REQUIRED：details 给出缺失角色与当前全局角色，
// 让 Agent 不必猜测即可告诉用户该找谁授权。
func RoleRequiredFor(actor Actor, missingRole, format string, args ...any) *Error {
	e := RoleRequired(format, args...)
	if missingRole != "" {
		e.Hint = fmt.Sprintf("当前账号缺少所需角色（%s）：请联系管理员或相应的角色持有者授权后再试，不要重复调用", missingRole)
		e.Details = map[string]any{
			"missingRole":  missingRole,
			"currentRoles": roleNames(actor.Roles),
		}
	}
	return e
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
		Message: "MCP 不支持评审通过：评审通过只能在控制台界面由评审人点击确认（线下讨论评议后）；MCP 仅支持驳回并填写理由",
		Hint:    "请由评审人在控制台界面点击确认通过；MCP 仅支持驳回并填写理由",
		Docs:    docsWorkflowGate}
}

// StageNotAllowedTask 构造 409 STAGE_NOT_ALLOW_TASK：details 带当前阶段允许的任务类型与解锁节点。
func StageNotAllowedTask(node, stage string, kind planning.TaskKind, allowedKinds []string, unlocksAt string) *Error {
	if allowedKinds == nil {
		allowedKinds = []string{}
	}
	details := map[string]any{
		"node": node, "stage": stage, "kind": string(kind), "allowedKinds": allowedKinds,
	}
	if unlocksAt != "" {
		details["unlocksAt"] = unlocksAt
	}
	return &Error{
		Status:  http.StatusConflict,
		Code:    "STAGE_NOT_ALLOW_TASK",
		Message: fmt.Sprintf("当前阶段 %s（节点 %s）不允许创建 %s 类型任务，模板未在 allows_task_kinds 中声明该类型", stage, node, kind),
		Hint:    stageNotAllowedHint(node, stage, kind, allowedKinds, unlocksAt),
		Details: details,
		Docs:    docsWorkflowAllowsTaskKinds,
	}
}

func stageNotAllowedHint(node, stage string, kind planning.TaskKind, allowedKinds []string, unlocksAt string) string {
	unlock := fmt.Sprintf("后续节点也不会开放 %s 类型任务，请检查模板允许的任务类型或改用其他类型", kind)
	if unlocksAt != "" {
		unlock = fmt.Sprintf("任务创建将在节点 %s 开放；可先推进当前节点，或先用 chalkline_create_task(draft=true) 建草稿任务、到该阶段再用 chalkline_promote_task 转正", unlocksAt)
	}
	if len(allowedKinds) > 0 {
		return fmt.Sprintf("当前阶段「%s」（节点 %s）只允许创建 %s 类型任务；要创建 %s 类型任务，%s",
			stage, node, strings.Join(allowedKinds, " / "), kind, unlock)
	}
	return fmt.Sprintf("当前阶段「%s」（节点 %s）未开放任务创建（未声明 allows_task_kinds）；要创建 %s 类型任务，%s",
		stage, node, kind, unlock)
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
	return &Error{Status: http.StatusUnprocessableEntity, Code: "INVALID_ARTIFACT_REF",
		Message: err.Error(),
		Hint:    "材料引用的类型/来源或格式非法：请检查材料类型允许的来源与 URL 格式后重试",
		Docs:    docsModelArtifactRef}
}

// invalidArtifactRefError 组装 INVALID_ARTIFACT_REF：details 给出当前 kind 允许的来源与迭代绑定模式。
func invalidArtifactRefError(cat workitem.KindCatalog, bindings []workitem.ProviderBinding,
	mode, kind, provider, message string) *Error {
	if cat == nil {
		cat = workitem.BuiltinKindCatalog()
	}
	allowed := workitem.AllowedArtifactProviders(cat, bindings, workitem.ArtifactKind(kind))
	allowedNames := make([]string, 0, len(allowed))
	for _, p := range allowed {
		allowedNames = append(allowedNames, string(p))
	}
	details := map[string]any{
		"kind": kind, "provider": provider, "allowedProviders": allowedNames,
	}
	if mode != "" {
		details["bindingMode"] = mode
	}
	return &Error{
		Status:  http.StatusUnprocessableEntity,
		Code:    "INVALID_ARTIFACT_REF",
		Message: message,
		Hint:    invalidArtifactRefHint(cat, kind, allowedNames, mode),
		Details: details,
		Docs:    docsModelArtifactRef,
	}
}

func invalidArtifactRefHint(cat workitem.KindCatalog, kind string, allowed []string, mode string) string {
	if _, ok := cat.Spec(workitem.ArtifactKind(kind)); !ok {
		return fmt.Sprintf("未知材料类型 %q：请使用材料类型注册表中已定义的类型", kind)
	}
	srcs := strings.Join(allowed, " / ")
	if srcs == "" {
		return fmt.Sprintf("材料类型 %s 在当前迭代绑定下没有允许的来源，请检查迭代 provider 绑定", kind)
	}
	base := fmt.Sprintf("材料类型 %s 允许的来源为 %s；请改用允许的来源后重试", kind, srcs)
	switch mode {
	case workitem.BindingModeBound:
		base += "（当前迭代已绑定成果物 provider：外部来源须与绑定一致，inline 始终可用）"
	case workitem.BindingModeUnboundFrozen:
		base += "（当前迭代未绑定 provider 且成果物已冻结，按默认来源校验）"
	case workitem.BindingModeUnboundOpen:
		base += "（当前迭代未绑定 provider，无绑定一致性限制）"
	}
	return base
}

// wrapInvalidArtifactRef 把材料校验/绑定错误包装为 INVALID_ARTIFACT_REF，
// 并带上 kind 的允许来源与当前迭代绑定模式；已是其他业务错误时原样返回。
func (s *Service) wrapInvalidArtifactRef(ctx context.Context, q store.Querier,
	wtype workitem.Scope, workItemID string, cat workitem.KindCatalog,
	kind, provider string, err error) error {
	var existing *Error
	if errors.As(err, &existing) && existing.Code != "INVALID_ARTIFACT_REF" {
		return err
	}
	msg := err.Error()
	if existing != nil {
		msg = existing.Message
	}
	bindings, mode := s.artifactBindingContext(ctx, q, wtype, workItemID)
	return invalidArtifactRefError(cat, bindings, mode, kind, provider, msg)
}

// artifactBindingContext 读取工作项所属迭代的绑定与绑定模式；读取失败时返回空值（不影响原始错误）。
func (s *Service) artifactBindingContext(ctx context.Context, q store.Querier,
	wtype workitem.Scope, workItemID string) ([]workitem.ProviderBinding, string) {
	iterationID, err := s.iterationIDOfWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return nil, ""
	}
	bindings, err := s.iterationBindings(ctx, q, iterationID)
	if err != nil {
		return nil, ""
	}
	it, err := store.IterationByID(ctx, q, iterationID)
	if err != nil {
		return bindings, ""
	}
	submitted, err := store.IterationArtifactsSubmitted(ctx, q, iterationID)
	if err != nil {
		return bindings, ""
	}
	return bindings, workitem.ArtifactBindingMode(bindings, submitted || it.Status.Terminal())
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

// gateBlockedError 把引擎 GATE_BLOCKED 翻译为对外错误，并给出下一步（hint / details / docs）。
func gateBlockedError(err error) *Error {
	e := &Error{Status: http.StatusConflict, Code: "GATE_BLOCKED", Message: err.Error(), Docs: docsWorkflowGate}
	var gb *workflow.GateBlockedError
	if errors.As(err, &gb) {
		d := map[string]any{"node": gb.NodeID}
		switch gb.Reason {
		case workflow.GateBlockedChildrenIncomplete:
			d["childrenBlocked"] = true
			e.Hint = fmt.Sprintf("节点「%s」需全部子任务完成（done 或 cancelled）后才能提交；先完成或中止剩余子任务再重试", gb.NodeID)
		case workflow.GateBlockedIterationTasksOpen:
			d["iterationBlocked"] = true
			e.Hint = fmt.Sprintf("节点「%s」需迭代下全部任务终结后才能提交；先完成或中止剩余任务再重试", gb.NodeID)
		case workflow.GateBlockedAssignedTasksIncomplete:
			d["assignedTasksBlocked"] = true
			d["openTasks"] = gb.OpenTasks
			e.Hint = fmt.Sprintf("节点「%s」还有 %d 个归属任务未终结；先完成或中止这些任务再重试（未归属任务不阻塞节点）",
				gb.NodeID, gb.OpenTasks)
		default:
			e.Hint = "节点门禁未满足，请查看当前节点状态与阻塞原因后再重试"
		}
		e.Details = d
		return e
	}
	e.Hint = "节点门禁未满足，请查看当前节点状态与阻塞原因后再重试"
	return e
}

// artifactMissingError 把引擎 ARTIFACT_MISSING 翻译为对外错误，并列出缺失材料与下一步。
func artifactMissingError(err error) *Error {
	e := &Error{Status: http.StatusUnprocessableEntity, Code: "ARTIFACT_MISSING", Message: err.Error(), Docs: docsWorkflowGate}
	var am *workflow.ArtifactMissingError
	if errors.As(err, &am) {
		missing := make([]string, 0, len(am.Missing))
		for _, m := range am.Missing {
			missing = append(missing, string(m))
		}
		e.Details = map[string]any{"node": am.NodeID, "missingArtifacts": missing}
		e.Hint = fmt.Sprintf("节点「%s」提交前需先挂齐材料：%s；请用 chalkline_attach_artifact 补充或用 chalkline_submit_step 的 artifacts 一并提交后重试",
			am.NodeID, strings.Join(missing, " / "))
		return e
	}
	e.Hint = "提交前先补齐门禁要求的必需材料，再重试 submit_step"
	return e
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
		return gateBlockedError(err)
	case errors.Is(err, workflow.ErrInvalidTransition):
		return &Error{Status: http.StatusConflict, Code: "INVALID_TRANSITION", Message: err.Error()}
	case errors.Is(err, workflow.ErrStateConflict):
		return stateConflict()
	case errors.Is(err, workflow.ErrArtifactMissing):
		return artifactMissingError(err)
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
