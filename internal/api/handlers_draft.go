package api

// handlers_draft.go：节点材料暂存（草稿）端点。
// 只做协议转换——权限、校验与事务在 app 层（AGENT.md 红线 3）。
// 草稿按人私有：列表只回本人草稿，删除只删本人草稿。

import (
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

func (h *handlers) taskListArtifactDrafts(w http.ResponseWriter, r *http.Request) {
	h.listArtifactDrafts(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationListArtifactDrafts(w http.ResponseWriter, r *http.Request) {
	h.listArtifactDrafts(w, r, workitem.ScopeIteration)
}

func (h *handlers) listArtifactDrafts(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	items, err := h.svc().ListArtifactDrafts(r.Context(), actor, wtype, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type saveArtifactDraftReq struct {
	NodeID   string      `json:"nodeId"`
	Artifact artifactDTO `json:"artifact"`
}

func (h *handlers) taskSaveArtifactDraft(w http.ResponseWriter, r *http.Request) {
	h.saveArtifactDraft(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationSaveArtifactDraft(w http.ResponseWriter, r *http.Request) {
	h.saveArtifactDraft(w, r, workitem.ScopeIteration)
}

func (h *handlers) saveArtifactDraft(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req saveArtifactDraftReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().SaveArtifactDraft(r.Context(), actor, wtype, pathParam(r, "id"),
		req.NodeID, app.ArtifactDraftInput(req.Artifact))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *handlers) taskDeleteArtifactDraft(w http.ResponseWriter, r *http.Request) {
	h.deleteArtifactDraft(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationDeleteArtifactDraft(w http.ResponseWriter, r *http.Request) {
	h.deleteArtifactDraft(w, r, workitem.ScopeIteration)
}

// deleteArtifactDraft 删除本人草稿：nodeId 与 kind 经查询参数传递
// （kind 是稳定枚举，放路径会与 /steps 等既有层级混淆）。
func (h *handlers) deleteArtifactDraft(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	q := r.URL.Query()
	if err := h.svc().DeleteArtifactDraft(r.Context(), actor, wtype, pathParam(r, "id"),
		q.Get("nodeId"), q.Get("kind")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
