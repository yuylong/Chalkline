package api

// handlers_preferences.go：个人界面偏好端点（docs/modules/console.md「显示形式」）。
// 只做协议转换：白名单校验与默认值都在 app 层。

import (
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
)

func (h *handlers) getPreferences(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetUserPreferences(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type updatePreferencesReq struct {
	Locale             *string   `json:"locale"`
	IterationNodeView  *string   `json:"iterationNodeView"`
	IterationTaskView  *string   `json:"iterationTaskView"`
	TaskNodeView       *string   `json:"taskNodeView"`
	TaskSubtaskView    *string   `json:"taskSubtaskView"`
	RecentProductIDs   *[]string `json:"recentProductIds"`
	RecentIterationIDs *[]string `json:"recentIterationIds"`
}

func (h *handlers) patchPreferences(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updatePreferencesReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().UpdateUserPreferences(r.Context(), actor, app.UserPreferencesInput{
		Locale:             req.Locale,
		IterationNodeView:  req.IterationNodeView,
		IterationTaskView:  req.IterationTaskView,
		TaskNodeView:       req.TaskNodeView,
		TaskSubtaskView:    req.TaskSubtaskView,
		RecentProductIDs:   req.RecentProductIDs,
		RecentIterationIDs: req.RecentIterationIDs,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
