package app

// preferences.go：个人界面偏好（docs/modules/console.md「显示形式」）。
// 迭代阶段节点列表与任务列表的展示形式按人独立保存、跨设备生效；
// 该偏好只影响展示，不参与任何业务判定。

import (
	"context"
	"strings"
	"time"
	_ "time/tzdata" // 非容器 / 精简环境兜底 IANA 时区数据（time.LoadLocation）

	"github.com/yuylong/Chalkline/internal/store"
)

// 展示形式白名单：card（卡片 / 看板）| list（纵向列表）。
const (
	DisplayCard = "card"
	DisplayList = "list"
)

// 界面语言白名单：zh-CN（简体中文）| en-US（English）。语言是用户属性，按人保存、互不影响。
const (
	LocaleZhCN = "zh-CN"
	LocaleEnUS = "en-US"
)

// MaxRecentViews 是最近查看列表的保留上限（产品与迭代各自计算）。
const MaxRecentViews = 20

// UserPreferencesView 是个人界面偏好视图。
type UserPreferencesView struct {
	Locale                string   `json:"locale"`
	Timezone              string   `json:"timezone"` // IANA 时区；空串 = 跟随系统默认时区
	IterationNodeView     string   `json:"iterationNodeView"`
	IterationTaskView     string   `json:"iterationTaskView"`
	TaskNodeView          string   `json:"taskNodeView"`
	TaskSubtaskView       string   `json:"taskSubtaskView"`
	IterationNodeTaskView string   `json:"iterationNodeTaskView"`
	RecentProductIDs      []string `json:"recentProductIds"`
	RecentIterationIDs    []string `json:"recentIterationIds"`
	// EmailEventTypes 是希望接收邮件的事件类型白名单：nil（JSON null）= 接收全部，
	// 显式列表（可为空数组）= 仅接收列表内类型。
	EmailEventTypes []string `json:"emailEventTypes"`
}

// UserPreferencesInput 是增量更新入参：nil 表示该字段保持不变。
type UserPreferencesInput struct {
	Locale                *string
	Timezone              *string
	IterationNodeView     *string
	IterationTaskView     *string
	TaskNodeView          *string
	TaskSubtaskView       *string
	IterationNodeTaskView *string
	RecentProductIDs      *[]string
	RecentIterationIDs    *[]string
	// EmailEventTypes：nil = 不修改；指向 nil 切片 = 恢复默认（接收全部）；
	// 指向列表 = 显式白名单（空列表 = 不接收任何事件邮件）。
	EmailEventTypes *[]string
}

func validDisplayMode(mode string) bool {
	return mode == DisplayCard || mode == DisplayList
}

func validLocale(locale string) bool {
	return locale == LocaleZhCN || locale == LocaleEnUS
}

// normalizeTimezone 校验个人时区：空串表示未设置（跟随系统默认 TZ），
// 其余须为 time.LoadLocation 可识别的 IANA 时区名；拒绝 Local 与文件路径，避免加载任意文件。
func normalizeTimezone(tz string) (string, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return "", nil
	}
	if strings.EqualFold(tz, "Local") || strings.HasPrefix(tz, "/") ||
		strings.HasPrefix(tz, "\\") || strings.Contains(tz, "..") {
		return "", Invalid("timezone %q 非法（须为 IANA 时区，如 Asia/Shanghai）", tz)
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "", Invalid("timezone %q 非法（须为 IANA 时区，如 Asia/Shanghai）", tz)
	}
	return tz, nil
}

// normalizeRecentIDs 校验最近查看 id 列表：拒绝空项，去重保序，截断到 MaxRecentViews。
func normalizeRecentIDs(ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, Invalid("最近查看 id 不能为空")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) == MaxRecentViews {
			break
		}
	}
	return out, nil
}

// GetUserPreferences 返回 actor 的个人界面偏好；未保存时返回默认值（卡片）。
func (s *Service) GetUserPreferences(ctx context.Context, actor Actor) (UserPreferencesView, error) {
	prefs, err := store.UserPreferencesOf(ctx, s.DB.Q(), actor.UserID)
	if err != nil {
		return UserPreferencesView{}, err
	}
	return toUserPreferencesView(prefs), nil
}

// UserTimezone 读取指定用户的个人时区偏好（空串 = 未设置/跟随系统默认）。
func (s *Service) UserTimezone(ctx context.Context, userID string) (string, error) {
	if userID == "" {
		return "", nil
	}
	prefs, err := store.UserPreferencesOf(ctx, s.DB.Q(), userID)
	if err != nil {
		return "", err
	}
	return prefs.Timezone, nil
}

// UpdateUserPreferences 增量更新个人界面偏好；未传字段保持库内现值。
func (s *Service) UpdateUserPreferences(ctx context.Context, actor Actor, in UserPreferencesInput) (UserPreferencesView, error) {
	if in.Locale == nil && in.Timezone == nil && in.IterationNodeView == nil && in.IterationTaskView == nil &&
		in.TaskNodeView == nil && in.TaskSubtaskView == nil && in.IterationNodeTaskView == nil &&
		in.RecentProductIDs == nil && in.RecentIterationIDs == nil && in.EmailEventTypes == nil {
		return s.GetUserPreferences(ctx, actor)
	}
	var out UserPreferencesView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		prefs, err := store.UserPreferencesOf(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		if in.Locale != nil {
			prefs.Locale = *in.Locale
		}
		if in.Timezone != nil {
			tz, err := normalizeTimezone(*in.Timezone)
			if err != nil {
				return err
			}
			prefs.Timezone = tz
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
		if in.IterationNodeTaskView != nil {
			prefs.IterationNodeTaskView = *in.IterationNodeTaskView
		}
		if in.RecentProductIDs != nil {
			ids, err := normalizeRecentIDs(*in.RecentProductIDs)
			if err != nil {
				return err
			}
			prefs.RecentProductIDs = ids
		}
		if in.RecentIterationIDs != nil {
			ids, err := normalizeRecentIDs(*in.RecentIterationIDs)
			if err != nil {
				return err
			}
			prefs.RecentIterationIDs = ids
		}
		if in.EmailEventTypes != nil {
			types, err := normalizeEmailEventTypes(*in.EmailEventTypes)
			if err != nil {
				return err
			}
			prefs.EmailEventTypes = types
		}
		if !validLocale(prefs.Locale) {
			return Invalid("locale 界面语言 %q 非法（支持 zh-CN / en-US）", prefs.Locale)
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
		if !validDisplayMode(prefs.IterationNodeTaskView) {
			return Invalid("iterationNodeTaskView 展示形式 %q 非法（支持 card / list）", prefs.IterationNodeTaskView)
		}
		if err := store.UpsertUserPreferences(ctx, q, actor.UserID, prefs); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "user.update_preferences", "user", actor.UserID,
			map[string]any{
				"locale":                prefs.Locale,
				"timezone":              prefs.Timezone,
				"iterationNodeView":     prefs.IterationNodeView,
				"iterationTaskView":     prefs.IterationTaskView,
				"taskNodeView":          prefs.TaskNodeView,
				"taskSubtaskView":       prefs.TaskSubtaskView,
				"iterationNodeTaskView": prefs.IterationNodeTaskView,
				"recentProductIds":      prefs.RecentProductIDs,
				"recentIterationIds":    prefs.RecentIterationIDs,
				"emailEventTypes":       prefs.EmailEventTypes,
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
		Locale:                prefs.Locale,
		Timezone:              prefs.Timezone,
		IterationNodeView:     prefs.IterationNodeView,
		IterationTaskView:     prefs.IterationTaskView,
		TaskNodeView:          prefs.TaskNodeView,
		TaskSubtaskView:       prefs.TaskSubtaskView,
		IterationNodeTaskView: prefs.IterationNodeTaskView,
		RecentProductIDs:      nonNilIDs(prefs.RecentProductIDs),
		RecentIterationIDs:    nonNilIDs(prefs.RecentIterationIDs),
		EmailEventTypes:       prefs.EmailEventTypes, // nil 保留为 JSON null（接收全部）
	}
}

// normalizeEmailEventTypes 校验并归一化邮件通知事件类型白名单：
// nil 表示接收全部（恢复默认）；列表逐项校验（未知类型 422），去重保序。
// 空列表（非 nil）合法，表示不接收任何事件邮件。
func normalizeEmailEventTypes(types []string) ([]string, error) {
	if types == nil {
		return nil, nil
	}
	out := make([]string, 0, len(types))
	seen := make(map[string]struct{}, len(types))
	for _, t := range types {
		t = strings.TrimSpace(t)
		if _, ok := notifyAudiences[t]; !ok {
			return nil, Invalid("emailEventTypes 包含未知事件类型 %q", t)
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out, nil
}

// nonNilIDs 保证 JSON 输出为 [] 而非 null（前端按数组处理）。
func nonNilIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}
