package app

// member.go：迭代与任务级人员设置（docs/domain/model.md「Iteration 成员」「Task 成员」）。
// 迭代角色 pm / dev / test / watcher（跟踪者，访客权限只读）；
// 任务角色 member / watcher。成员必须是该产品成员（不变量 16：产品隔离唯一依据），
// 且写操作一律在事务内携带 actor_id 写审计（不变量 13）。

import (
	"context"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
)

// IterationMemberView 是迭代成员视图。
type IterationMemberView struct {
	UserID      string `json:"userId"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	CreatedBy   string `json:"createdBy,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

// TaskMemberView 是任务成员视图。
type TaskMemberView struct {
	UserID      string `json:"userId"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	CreatedBy   string `json:"createdBy,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

// MemberAssignment 是成员列表整组替换的入参（userId + role）。
type MemberAssignment struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

func viewIterationMember(m store.IterationMemberRow) IterationMemberView {
	return IterationMemberView{
		UserID: m.UserID, Username: m.Username, DisplayName: m.DisplayName,
		Role: m.Role, CreatedBy: m.CreatedBy,
		CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func viewTaskMember(m store.TaskMemberRow) TaskMemberView {
	return TaskMemberView{
		UserID: m.UserID, Username: m.Username, DisplayName: m.DisplayName,
		Role: m.Role, CreatedBy: m.CreatedBy,
		CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// ListIterationMembers 列迭代成员：产品成员或 admin；非成员 404。
func (s *Service) ListIterationMembers(ctx context.Context, actor Actor, iterationID string) ([]IterationMemberView, error) {
	q := s.DB.Q()
	it, err := store.IterationByID(ctx, q, iterationID)
	if err != nil {
		return nil, wrapNotFound(err, "迭代不存在或不可见")
	}
	if _, err := s.mustView(ctx, q, actor, it.ProductID); err != nil {
		return nil, err
	}
	rows, err := store.ListIterationMembers(ctx, q, iterationID)
	if err != nil {
		return nil, err
	}
	out := make([]IterationMemberView, 0, len(rows))
	for _, m := range rows {
		out = append(out, viewIterationMember(m))
	}
	return out, nil
}

// canManageIterationMembers 迭代成员管理权限：admin、产品 owner、产品成员且持 pm，
// 或本迭代的 PM 成员（非 watcher）。
func (s *Service) canManageIterationMembers(ctx context.Context, q store.Querier, actor Actor,
	mc memberContext, iterationID string) error {
	if mc.IsAdmin {
		return nil
	}
	if mc.Role == product.MemberOwner {
		return nil
	}
	if mc.Role == product.MemberMember && actor.Roles.HasAny(identity.RolePM) {
		return nil
	}
	if mc.Role != "" {
		if role, ok, err := store.IterationMemberRoleOf(ctx, q, iterationID, actor.UserID); err == nil && ok && role == string(planning.IterationRolePM) {
			return nil
		}
	}
	return RoleRequired("管理迭代成员需要产品 owner、pm、迭代 PM 或 admin")
}

// validateMemberProduct 校验人员存在、启用且是产品成员（产品隔离唯一依据）。
func (s *Service) validateMemberProduct(ctx context.Context, q store.Querier, productID, userID string) error {
	u, err := store.UserByID(ctx, q, userID)
	if err != nil {
		return wrapNotFound(err, "成员不存在")
	}
	if u.Status != identity.UserActive {
		return Invalid("成员 %s 已禁用", u.Username)
	}
	if _, ok, err := store.MemberRoleOf(ctx, q, productID, userID); err != nil {
		return err
	} else if !ok {
		return Invalid("成员「%s」不是该产品成员，请先加入产品", u.DisplayName)
	}
	return nil
}

// validateTaskMemberIteration 校验任务成员须先是产品成员，且属于任务所属迭代。
func (s *Service) validateTaskMemberIteration(ctx context.Context, q store.Querier,
	productID, iterationID, userID string) error {
	if err := s.validateMemberProduct(ctx, q, productID, userID); err != nil {
		return err
	}
	if _, ok, err := store.IterationMemberRoleOf(ctx, q, iterationID, userID); err != nil {
		return err
	} else if !ok {
		return Invalid("所选成员不是该迭代成员，请先加入迭代")
	}
	return nil
}

// SetIterationMembers 整组替换迭代成员。
// 至少保留一位 PM；未提供 pm 时若创建人不是成员则自动补为 PM。
func (s *Service) SetIterationMembers(ctx context.Context, actor Actor, iterationID string,
	assignments []MemberAssignment) ([]IterationMemberView, error) {
	var out []IterationMemberView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		it, err := store.IterationByID(ctx, q, iterationID)
		if err != nil {
			return wrapNotFound(err, "迭代不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, it.ProductID)
		if err != nil {
			return err
		}
		if err := s.canManageIterationMembers(ctx, q, actor, mc, iterationID); err != nil {
			return err
		}
		dom := make([]planning.IterationMember, 0, len(assignments))
		for _, a := range assignments {
			dom = append(dom, planning.IterationMember{
				UserID: a.UserID, Role: planning.IterationMemberRole(a.Role),
			})
		}
		if err := planning.ValidateIterationMembers(dom); err != nil {
			return MapError(err)
		}
		if err := planning.EnsureIterationPMRetained(dom); err != nil {
			return MapError(err)
		}
		rows := make([]store.MemberAssignmentRow, 0, len(dom))
		for _, m := range dom {
			if err := s.validateMemberProduct(ctx, q, it.ProductID, m.UserID); err != nil {
				return err
			}
			rows = append(rows, store.MemberAssignmentRow{UserID: m.UserID, Role: string(m.Role)})
		}
		if err := store.ReplaceIterationMembers(ctx, q, iterationID, rows, actor.UserID); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "iteration.members.set", "iteration", iterationID,
			map[string]any{"members": len(rows)}); err != nil {
			return err
		}
		list, err := store.ListIterationMembers(ctx, q, iterationID)
		if err != nil {
			return err
		}
		out = make([]IterationMemberView, 0, len(list))
		for _, m := range list {
			out = append(out, viewIterationMember(m))
		}
		return nil
	})
	return out, err
}

// ListTaskMembers 列任务成员：产品成员或 admin；非成员 404。
func (s *Service) ListTaskMembers(ctx context.Context, actor Actor, taskID string) ([]TaskMemberView, error) {
	q := s.DB.Q()
	t, err := store.TaskByID(ctx, q, taskID)
	if err != nil {
		return nil, wrapNotFound(err, "任务不存在或不可见")
	}
	if _, err := s.mustView(ctx, q, actor, t.ProductID); err != nil {
		return nil, err
	}
	rows, err := store.ListTaskMembers(ctx, q, taskID)
	if err != nil {
		return nil, err
	}
	out := make([]TaskMemberView, 0, len(rows))
	for _, m := range rows {
		out = append(out, viewTaskMember(m))
	}
	return out, nil
}

// canManageTaskMembers 任务成员管理权限：任务负责人、产品 owner、产品成员持 pm、admin，
// 或所属迭代的 PM 成员。
func (s *Service) canManageTaskMembers(ctx context.Context, q store.Querier, actor Actor,
	mc memberContext, t store.TaskRow) error {
	if mc.IsAdmin {
		return nil
	}
	if t.AssigneeID != "" && t.AssigneeID == actor.UserID {
		return nil
	}
	if mc.Role == product.MemberOwner {
		return nil
	}
	if mc.Role == product.MemberMember && actor.Roles.HasAny(identity.RolePM) {
		return nil
	}
	if mc.Role != "" {
		if role, ok, err := store.IterationMemberRoleOf(ctx, q, t.IterationID, actor.UserID); err == nil && ok && role == string(planning.IterationRolePM) {
			return nil
		}
	}
	return RoleRequired("管理任务成员需要任务负责人、产品 owner、pm、迭代 PM 或 admin")
}

// SetTaskMembers 整组替换任务成员（user_id 列表，角色 member / watcher）。
func (s *Service) SetTaskMembers(ctx context.Context, actor Actor, taskID string,
	assignments []MemberAssignment) ([]TaskMemberView, error) {
	var out []TaskMemberView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		t, err := store.TaskByID(ctx, q, taskID)
		if err != nil {
			return wrapNotFound(err, "任务不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, t.ProductID)
		if err != nil {
			return err
		}
		if err := s.canManageTaskMembers(ctx, q, actor, mc, t); err != nil {
			return err
		}
		dom := make([]planning.TaskMember, 0, len(assignments))
		for _, a := range assignments {
			dom = append(dom, planning.TaskMember{
				UserID: a.UserID, Role: planning.TaskMemberRole(a.Role),
			})
		}
		if err := planning.ValidateTaskMembers(dom); err != nil {
			return MapError(err)
		}
		rows := make([]store.MemberAssignmentRow, 0, len(dom))
		for _, m := range dom {
			if t.AssigneeID != "" && m.UserID == t.AssigneeID {
				return Invalid("任务负责人已直接列为负责人，不能同时作为任务成员")
			}
			if err := s.validateTaskMemberIteration(ctx, q, t.ProductID, t.IterationID, m.UserID); err != nil {
				return err
			}
			rows = append(rows, store.MemberAssignmentRow{UserID: m.UserID, Role: string(m.Role)})
		}
		if err := store.ReplaceTaskMembers(ctx, q, taskID, rows, actor.UserID); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "task.members.set", "task", taskID,
			map[string]any{"members": len(rows)}); err != nil {
			return err
		}
		list, err := store.ListTaskMembers(ctx, q, taskID)
		if err != nil {
			return err
		}
		out = make([]TaskMemberView, 0, len(list))
		for _, m := range list {
			out = append(out, viewTaskMember(m))
		}
		return nil
	})
	return out, err
}

// ---- 成员身份对写权限的影响（watcher = 访客只读，普通成员可协作）----

// workItemMemberInfo 汇总 actor 在工作项上的成员身份（任务成员 / 迭代成员）。
type workItemMemberInfo struct {
	TaskRole      planning.TaskMemberRole      // 空 = 非任务成员
	IterationRole planning.IterationMemberRole // 空 = 非迭代成员
}

// isWatcher 报告是否任一层级为跟踪者（跟踪者只读、不可写、不可审批）。
func (i workItemMemberInfo) isWatcher() bool {
	return i.TaskRole == planning.TaskRoleWatcher || i.IterationRole == planning.IterationRoleWatcher
}

// isMember 报告是否为非跟踪者成员（可参与推进）。
func (i workItemMemberInfo) isMember() bool {
	if i.TaskRole == planning.TaskRoleMember {
		return true
	}
	return i.IterationRole != "" && i.IterationRole != planning.IterationRoleWatcher
}

// memberInfoOfTask 查 actor 在某任务上的任务成员与所属迭代成员身份。
func (s *Service) memberInfoOfTask(ctx context.Context, q store.Querier, actor Actor, t store.TaskRow) (workItemMemberInfo, error) {
	info := workItemMemberInfo{}
	if role, ok, err := store.TaskMemberRoleOf(ctx, q, t.ID, actor.UserID); err != nil {
		return info, err
	} else if ok {
		info.TaskRole = planning.TaskMemberRole(role)
	}
	if role, ok, err := store.IterationMemberRoleOf(ctx, q, t.IterationID, actor.UserID); err != nil {
		return info, err
	} else if ok {
		info.IterationRole = planning.IterationMemberRole(role)
	}
	return info, nil
}

// memberInfoOfIteration 查 actor 在某迭代上的成员身份。
func (s *Service) memberInfoOfIteration(ctx context.Context, q store.Querier, actor Actor, iterationID string) (workItemMemberInfo, error) {
	info := workItemMemberInfo{}
	if role, ok, err := store.IterationMemberRoleOf(ctx, q, iterationID, actor.UserID); err != nil {
		return info, err
	} else if ok {
		info.IterationRole = planning.IterationMemberRole(role)
	}
	return info, nil
}

// canWorkTaskIn 带成员身份的任务写权限判定：
//   - 跟踪者（任务或迭代 watcher）只读 → 403；
//   - 任务成员（member）或所属迭代成员（pm/dev/test）可写；
//   - 否则回退既有对象级权限（负责人 / 产品 owner / 产品成员+pm / admin）。
func (s *Service) canWorkTaskIn(ctx context.Context, q store.Querier, actor Actor,
	mc memberContext, t store.TaskRow) error {
	info, err := s.memberInfoOfTask(ctx, q, actor, t)
	if err != nil {
		return err
	}
	if info.isWatcher() {
		return RoleRequired("跟踪者（访客）只读，不可写或推进任务")
	}
	if info.isMember() {
		return nil
	}
	return canWorkTask(mc, actor, t.AssigneeID)
}

// canWorkIterationIn 带成员身份的迭代节点写权限判定：
//   - 迭代 watcher → 403 只读；
//   - 迭代成员（pm/dev/test）可写；
//   - 否则回退 canCreateInProduct（产品成员+pm / owner / admin）。
func (s *Service) canWorkIterationIn(ctx context.Context, q store.Querier, actor Actor,
	mc memberContext, iterationID string) error {
	info, err := s.memberInfoOfIteration(ctx, q, actor, iterationID)
	if err != nil {
		return err
	}
	if info.isWatcher() {
		return RoleRequired("跟踪者（访客）只读，不可写或推进迭代")
	}
	if info.isMember() {
		return nil
	}
	return canCreateInProduct(mc, actor)
}

// canManageIteration 迭代基本信息管理权限：迭代 PM 成员，或产品建权限（成员+pm / owner / admin）。
// 跟踪者（watcher）即使产品成员持 pm 也不可写。
func (s *Service) canManageIteration(ctx context.Context, q store.Querier, actor Actor,
	mc memberContext, iterationID string) error {
	info, err := s.memberInfoOfIteration(ctx, q, actor, iterationID)
	if err != nil {
		return err
	}
	if info.IterationRole == planning.IterationRoleWatcher {
		return RoleRequired("跟踪者（访客）只读，不可修改迭代")
	}
	if info.IterationRole == planning.IterationRolePM {
		return nil
	}
	return canCreateInProduct(mc, actor)
}

// canCreateTaskInIteration 在迭代下建顶层任务：迭代非跟踪者成员，或产品建权限。
func (s *Service) canCreateTaskInIteration(ctx context.Context, q store.Querier, actor Actor,
	mc memberContext, iterationID string) error {
	info, err := s.memberInfoOfIteration(ctx, q, actor, iterationID)
	if err != nil {
		return err
	}
	if info.IterationRole == planning.IterationRoleWatcher {
		return RoleRequired("跟踪者（访客）只读，不可创建任务")
	}
	if info.IterationRole != "" {
		return nil
	}
	return canCreateInProduct(mc, actor)
}

// ensureNotIterationWatcher 迭代跟踪者（访客只读）一律 403（用于不改变既有「产品成员+pm」
// 权限语义、但需排除 watcher 的写入口，如 provider 凭据轮换）。
func (s *Service) ensureNotIterationWatcher(ctx context.Context, q store.Querier, actor Actor, iterationID string) error {
	role, ok, err := store.IterationMemberRoleOf(ctx, q, iterationID, actor.UserID)
	if err != nil {
		return err
	}
	if ok && role == string(planning.IterationRoleWatcher) {
		return RoleRequired("跟踪者（访客）只读，不可修改迭代配置")
	}
	return nil
}

// isWatcherOfWorkItem 报告 actor 是否为该工作项的跟踪者（用于审批拦截等）。
func (s *Service) isWatcherOfWorkItem(ctx context.Context, q store.Querier, actor Actor,
	wtype workitem.Scope, workItemID string) (bool, error) {
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, workItemID)
		if err != nil {
			return false, nil
		}
		info, err := s.memberInfoOfTask(ctx, q, actor, t)
		return info.isWatcher(), err
	case workitem.ScopeIteration:
		info, err := s.memberInfoOfIteration(ctx, q, actor, workItemID)
		return info.isWatcher(), err
	}
	return false, nil
}
