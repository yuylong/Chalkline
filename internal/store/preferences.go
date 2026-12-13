package store

// preferences.go：个人界面偏好（docs/modules/console.md「显示形式」）。
// 每人至多一条记录；未保存时读取返回默认值（阶段卡片 / 任务纵向列表）。

import (
	"context"
	"errors"
)

// UserPreferences 是个人界面偏好：迭代节点、迭代任务、任务节点与任务子任务的展示形式。
type UserPreferences struct {
	IterationNodeView string
	IterationTaskView string
	TaskNodeView      string
	TaskSubtaskView   string
}

// DefaultUserPreferences 与未保存时的前端默认值保持一致：
// 阶段节点用放行的卡片；任务条目多，用纵向列表便于批量梳理。
var DefaultUserPreferences = UserPreferences{
	IterationNodeView: "card",
	IterationTaskView: "list",
	TaskNodeView:      "card",
	TaskSubtaskView:   "list",
}

// UserPreferencesOf 读取个人界面偏好；未保存时返回默认值。
func UserPreferencesOf(ctx context.Context, q Querier, userID string) (UserPreferences, error) {
	prefs := DefaultUserPreferences
	err := q.QueryRow(ctx,
		`SELECT iteration_node_view, iteration_task_view, task_node_view, task_subtask_view
		   FROM user_preferences WHERE user_id = $1`,
		userID).Scan(&prefs.IterationNodeView, &prefs.IterationTaskView, &prefs.TaskNodeView, &prefs.TaskSubtaskView)
	if errors.Is(err, ErrNotFound) {
		return DefaultUserPreferences, nil
	}
	if err != nil {
		return UserPreferences{}, err
	}
	return prefs, nil
}

// UpsertUserPreferences 覆盖个人界面偏好（每人一条，冲突即更新）。
func UpsertUserPreferences(ctx context.Context, q Querier, userID string, prefs UserPreferences) error {
	_, err := q.Exec(ctx,
		`INSERT INTO user_preferences
		     (user_id, iteration_node_view, iteration_task_view, task_node_view, task_subtask_view)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id) DO UPDATE
		   SET iteration_node_view = EXCLUDED.iteration_node_view,
		       iteration_task_view = EXCLUDED.iteration_task_view,
		       task_node_view = EXCLUDED.task_node_view,
		       task_subtask_view = EXCLUDED.task_subtask_view,
		       updated_at = now()`,
		userID, prefs.IterationNodeView, prefs.IterationTaskView, prefs.TaskNodeView, prefs.TaskSubtaskView)
	return err
}
