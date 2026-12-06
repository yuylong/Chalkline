package api

// handlers_artifactkind.go：材料类型注册表端点（docs/domain/model.md Artifact）。
// 成员可读（提交表单下拉）；admin 维护自定义类型。删除受严格引用守卫，错误码见 app 层。

import (
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
)

func (h *handlers) listArtifactKinds(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	includeArchived := r.URL.Query().Get("includeArchived") == "true"
	items, err := h.svc().ListArtifactKinds(r.Context(), actor, includeArchived)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type createArtifactKindReq struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Providers   []string `json:"providers"`
	Multi       bool     `json:"multi"`
}

func (h *handlers) createArtifactKind(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req createArtifactKindReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().CreateArtifactKind(r.Context(), actor, app.ArtifactKindInput{
		Key: req.Key, Label: req.Label, Description: req.Description,
		Providers: req.Providers, Multi: req.Multi,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

type updateArtifactKindReq struct {
	Label       *string   `json:"label"`
	Description *string   `json:"description"`
	Providers   *[]string `json:"providers"`
	Archived    *bool     `json:"archived"`
}

func (h *handlers) updateArtifactKind(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updateArtifactKindReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().UpdateArtifactKind(r.Context(), actor, pathParam(r, "key"),
		app.ArtifactKindUpdateInput{
			Label: req.Label, Description: req.Description,
			Providers: req.Providers, Archived: req.Archived,
		})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *handlers) deleteArtifactKind(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().DeleteArtifactKind(r.Context(), actor, pathParam(r, "key")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
