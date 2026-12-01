package api

// handlers_ai.go：平台 BYOK 大模型的辅助能力端点（材料摘要、AI 预评审）。
// 只做参数转换与错误映射；模型是否可用、提示词与门禁语义全部在 app 层判定。
// 模型未配置时 app 层统一返回 503 LLM_NOT_CONFIGURED，前端据此引导管理员配置。

import (
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

// ---- AI 摘要 ----

type genSummaryReq struct {
	NodeID  string `json:"nodeId"`
	Kind    string `json:"kind,omitempty"`
	Title   string `json:"title,omitempty"`
	Content string `json:"content"`
}

type genSummaryResp struct {
	Summary string `json:"summary"`
}

func (h *handlers) taskGenArtifactSummary(w http.ResponseWriter, r *http.Request) {
	h.genArtifactSummary(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationGenArtifactSummary(w http.ResponseWriter, r *http.Request) {
	h.genArtifactSummary(w, r, workitem.ScopeIteration)
}

func (h *handlers) genArtifactSummary(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req genSummaryReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	summary, err := h.svc().GenerateArtifactSummary(r.Context(), actor, wtype,
		pathParam(r, "id"), req.NodeID, req.Kind, req.Title, req.Content)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, genSummaryResp{Summary: summary})
}

// ---- AI 预评审 ----

type genPreReviewReq struct {
	NodeID string `json:"nodeId"`
}

type genPreReviewResp struct {
	app.NodeOpResult
	// Content 是本次生成的 Markdown 原文（已同时作为 pre_review 材料挂到节点）。
	Content string `json:"content"`
}

func (h *handlers) taskGenPreReview(w http.ResponseWriter, r *http.Request) {
	h.genPreReview(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationGenPreReview(w http.ResponseWriter, r *http.Request) {
	h.genPreReview(w, r, workitem.ScopeIteration)
}

func (h *handlers) genPreReview(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req genPreReviewReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	res, content, err := h.svc().GeneratePreReview(r.Context(), actor, wtype, pathParam(r, "id"), req.NodeID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, genPreReviewResp{NodeOpResult: res, Content: content})
}
