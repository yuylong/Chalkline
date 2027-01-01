package api

// handlers_preferences.go：个人界面偏好端点（docs/modules/console.md「显示形式」）。
// 只做协议转换：白名单校验与默认值都在 app 层。

import (
	"encoding/json"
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
	Locale                *string         `json:"locale"`
	Timezone              *string         `json:"timezone"`
	IterationNodeView     *string         `json:"iterationNodeView"`
	IterationTaskView     *string         `json:"iterationTaskView"`
	TaskNodeView          *string         `json:"taskNodeView"`
	TaskSubtaskView       *string         `json:"taskSubtaskView"`
	IterationNodeTaskView *string         `json:"iterationNodeTaskView"`
	RecentProductIDs      *[]string       `json:"recentProductIds"`
	RecentIterationIDs    *[]string       `json:"recentIterationIds"`
	EmailEventTypes       json.RawMessage `json:"emailEventTypes"`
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
	in := app.UserPreferencesInput{
		Locale:                req.Locale,
		Timezone:              req.Timezone,
		IterationNodeView:     req.IterationNodeView,
		IterationTaskView:     req.IterationTaskView,
		TaskNodeView:          req.TaskNodeView,
		TaskSubtaskView:       req.TaskSubtaskView,
		IterationNodeTaskView: req.IterationNodeTaskView,
		RecentProductIDs:      req.RecentProductIDs,
		RecentIterationIDs:    req.RecentIterationIDs,
	}
	if req.EmailEventTypes != nil {
		// 显式 null = 恢复默认（接收全部）；数组 = 显式白名单（空数组 = 不接收任何事件邮件）。
		var types []string
		if string(req.EmailEventTypes) != "null" {
			if err := json.Unmarshal(req.EmailEventTypes, &types); err != nil {
				writeAppError(w, app.Invalid("emailEventTypes 须为字符串数组或 null"))
				return
			}
		}
		in.EmailEventTypes = &types
	}
	view, err := h.svc().UpdateUserPreferences(r.Context(), actor, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
