package store

// preferences.go：个人界面偏好（docs/modules/console.md「显示形式」）。
// 每人至多一条记录；未保存时读取返回默认值（阶段卡片 / 任务纵向列表）。

import (
	"context"
	"errors"
)

// UserPreferences 是个人界面偏好：控制台界面语言、迭代节点、迭代任务、任务节点与任务子任务的展示形式，
// 最近查看的产品 / 迭代 id（按最后查看时间倒序）、邮件通知事件类型白名单，以及个人 IANA 时区。
type UserPreferences struct {
	Locale            string
	Timezone          string // IANA 时区名；空串 = 未设置，跟随系统默认时区
	IterationNodeView string
	IterationTaskView string
	TaskNodeView      string
	TaskSubtaskView   string
	// IterationNodeTaskView 是迭代节点详情页「归属任务」展示形式（card / list）。
	IterationNodeTaskView string
	RecentProductIDs      []string
	RecentIterationIDs    []string
	// EmailEventTypes 是希望接收邮件的事件类型白名单：nil = 接收全部（默认），
	// 非 nil（可为空）= 仅接收列表内类型。
	EmailEventTypes []string
}

// DefaultUserPreferences 与未保存时的前端默认值保持一致：
// 界面语言默认简体中文；阶段节点用放行的卡片；任务条目多，用纵向列表便于批量梳理；
// 邮件通知默认接收全部（EmailEventTypes 为 nil）。
var DefaultUserPreferences = UserPreferences{
	Locale:                "zh-CN",
	IterationNodeView:     "card",
	IterationTaskView:     "list",
	TaskNodeView:          "card",
	TaskSubtaskView:       "list",
	IterationNodeTaskView: "list",
	RecentProductIDs:      []string{},
	RecentIterationIDs:    []string{},
}

// UserLocaleTimezone 是成员的语言与时区偏好（管理台成员列表 / 编辑表单用）。
type UserLocaleTimezone struct {
	Locale   string
	Timezone string
}

// userLocaleTimezoneRow 是批量查询的扫描行。
type userLocaleTimezoneRow struct {
	UserID   string
	Locale   string
	Timezone string
}

// LocaleTimezonesOfUsers 批量取成员的语言与时区偏好；没有偏好行的成员不在 map 中
// （调用方按默认语言与空时区处理）。
func LocaleTimezonesOfUsers(ctx context.Context, q Querier, ids []string) (map[string]UserLocaleTimezone, error) {
	ids = compactIDs(ids)
	out := make(map[string]UserLocaleTimezone, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := scanAll(ctx, q,
		`SELECT user_id, locale, timezone FROM user_preferences WHERE user_id = ANY($1)`,
		func(row rowScanner) (userLocaleTimezoneRow, error) {
			var r userLocaleTimezoneRow
			err := row.Scan(&r.UserID, &r.Locale, &r.Timezone)
			return r, err
		}, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.UserID] = UserLocaleTimezone{Locale: r.Locale, Timezone: r.Timezone}
	}
	return out, nil
}

// UserPreferencesOf 读取个人界面偏好；未保存时返回默认值。
func UserPreferencesOf(ctx context.Context, q Querier, userID string) (UserPreferences, error) {
	prefs := DefaultUserPreferences
	err := q.QueryRow(ctx,
		`SELECT locale, timezone, iteration_node_view, iteration_task_view, task_node_view, task_subtask_view,
		        iteration_node_task_view, recent_product_ids, recent_iteration_ids, email_event_types
		   FROM user_preferences WHERE user_id = $1`,
		userID).Scan(&prefs.Locale, &prefs.Timezone, &prefs.IterationNodeView, &prefs.IterationTaskView,
		&prefs.TaskNodeView, &prefs.TaskSubtaskView, &prefs.IterationNodeTaskView,
		&prefs.RecentProductIDs, &prefs.RecentIterationIDs,
		&prefs.EmailEventTypes)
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
		     (user_id, locale, timezone, iteration_node_view, iteration_task_view, task_node_view, task_subtask_view,
		      iteration_node_task_view, recent_product_ids, recent_iteration_ids, email_event_types)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		 ON CONFLICT (user_id) DO UPDATE
		   SET locale = EXCLUDED.locale,
		       timezone = EXCLUDED.timezone,
		       iteration_node_view = EXCLUDED.iteration_node_view,
		       iteration_task_view = EXCLUDED.iteration_task_view,
		       task_node_view = EXCLUDED.task_node_view,
		       task_subtask_view = EXCLUDED.task_subtask_view,
		       iteration_node_task_view = EXCLUDED.iteration_node_task_view,
		       recent_product_ids = EXCLUDED.recent_product_ids,
		       recent_iteration_ids = EXCLUDED.recent_iteration_ids,
		       email_event_types = EXCLUDED.email_event_types,
		       updated_at = now()`,
		userID, prefs.Locale, prefs.Timezone, prefs.IterationNodeView, prefs.IterationTaskView, prefs.TaskNodeView,
		prefs.TaskSubtaskView, prefs.IterationNodeTaskView, nonNilIDs(prefs.RecentProductIDs),
		nonNilIDs(prefs.RecentIterationIDs), prefs.EmailEventTypes)
	return err
}

// nonNilIDs 避免把 nil 切片写成 SQL NULL（列为 NOT NULL）。
func nonNilIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}
