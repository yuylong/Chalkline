package app

// preferences.go：个人界面偏好（docs/modules/console.md「显示形式」）。
// 迭代阶段节点列表与任务列表的展示形式按人独立保存、跨设备生效；
// 该偏好只影响展示，不参与任何业务判定。

import (
	"context"

	"github.com/yuylong/Chalkline/internal/store"
)

// 展示形式白名单：card（卡片 / 看板）| list（纵向列表）。
const (
	DisplayCard = "card"
	DisplayList = "list"
)

// UserPreferencesView 是个人界面偏好视图。
type UserPreferencesView struct {
	IterationNodeView string `json:"iterationNodeView"`
	IterationTaskView string `json:"iterationTaskView"`
	TaskNodeView      string `json:"taskNodeView"`
	TaskSubtaskView   string `json:"taskSubtaskView"`
}

// UserPreferencesInput 是增量更新入参：nil 表示该字段保持不变。
type UserPreferencesInput struct {
	IterationNodeView *string
	IterationTaskView *string
	TaskNodeView      *string
	TaskSubtaskView   *string
}

func validDisplayMode(mode string) bool {
	return mode == DisplayCard || mode == DisplayList
}

// GetUserPreferences 返回 actor 的个人界面偏好；未保存时返回默认值（卡片）。
func (s *Service) GetUserPreferences(ctx context.Context, actor Actor) (UserPreferencesView, error) {
	prefs, err := store.UserPreferencesOf(ctx, s.DB.Q(), actor.UserID)
	if err != nil {
		return UserPreferencesView{}, err
	}
	return toUserPreferencesView(prefs), nil
}

// UpdateUserPreferences 增量更新个人界面偏好；未传字段保持库内现值。
func (s *Service) UpdateUserPreferences(ctx context.Context, actor Actor, in UserPreferencesInput) (UserPreferencesView, error) {
	if in.IterationNodeView == nil && in.IterationTaskView == nil &&
		in.TaskNodeView == nil && in.TaskSubtaskView == nil {
		return s.GetUserPreferences(ctx, actor)
	}
	var out UserPreferencesView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		prefs, err := store.UserPreferencesOf(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		if in.IterationNodeView != nil {
			prefs.IterationNodeView = *in.IterationNodeView
		}
		if in.IterationTaskView != nil {
			prefs.IterationTaskView = *in.IterationTaskView
		}
		if in.TaskNodeView != nil {
			prefs.TaskNodeView = *in.TaskNodeView
		}
		if in.TaskSubtaskView != nil {
			prefs.TaskSubtaskView = *in.TaskSubtaskView
		}
		if !validDisplayMode(prefs.IterationNodeView) {
			return Invalid("iterationNodeView 展示形式 %q 非法（支持 card / list）", prefs.IterationNodeView)
		}
		if !validDisplayMode(prefs.IterationTaskView) {
			return Invalid("iterationTaskView 展示形式 %q 非法（支持 card / list）", prefs.IterationTaskView)
		}
		if !validDisplayMode(prefs.TaskNodeView) {
			return Invalid("taskNodeView 展示形式 %q 非法（支持 card / list）", prefs.TaskNodeView)
		}
		if !validDisplayMode(prefs.TaskSubtaskView) {
			return Invalid("taskSubtaskView 展示形式 %q 非法（支持 card / list）", prefs.TaskSubtaskView)
		}
		if err := store.UpsertUserPreferences(ctx, q, actor.UserID, prefs); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "user.update_preferences", "user", actor.UserID,
			map[string]any{
				"iterationNodeView": prefs.IterationNodeView,
				"iterationTaskView": prefs.IterationTaskView,
				"taskNodeView":      prefs.TaskNodeView,
				"taskSubtaskView":   prefs.TaskSubtaskView,
			}); err != nil {
			return err
		}
		out = toUserPreferencesView(prefs)
		return nil
	})
	return out, err
}

func toUserPreferencesView(prefs store.UserPreferences) UserPreferencesView {
	return UserPreferencesView{
		IterationNodeView: prefs.IterationNodeView,
		IterationTaskView: prefs.IterationTaskView,
		TaskNodeView:      prefs.TaskNodeView,
		TaskSubtaskView:   prefs.TaskSubtaskView,
	}
}
