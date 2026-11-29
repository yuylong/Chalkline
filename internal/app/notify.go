package app

// notify.go：邮件通知收件人解析（通知按「相关用户」投递，docs/domain/integrations.md）。
// 事件不再群发到一组固定邮箱，而是按事件语义解析相关成员：任务负责人、迭代创建人、
// 当前节点的合格评审人、产品 owner、评审升级兜底的 admin。收件地址取自成员设置里的
// 邮箱（users.email）。CHALKLINE_NOTIFY_EMAILS 只在解析不出任何相关用户时兜底。
// 依赖方向：notify.SMTP.Recipients 由 server 组装层注入本层解析结果（app 不 import integration）。

import (
	"context"
	"errors"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// notifyAudience 描述某类事件的相关用户群体（多选，结果按成员去重）。
type notifyAudience struct {
	// Responsible 工作项责任人：任务负责人（指派事件优先取事件里的 assignee）、迭代创建人。
	Responsible bool
	// Reviewers 当前节点的合格评审人（按实例模板的 gate.roles 解析）。
	Reviewers bool
	// Owners 产品 owner。
	Owners bool
	// Admins 平台 admin（评审升级的兜底受众）。
	Admins bool
	// IterationAssignees 迭代内全部任务的负责人（迭代收尾时通知参与者）。
	IterationAssignees bool
}

// notifyAudiences 是事件 → 相关用户映射（与 notify 包可发邮件的事件集合一致）。
var notifyAudiences = map[string]notifyAudience{
	"node.ready":            {Responsible: true},
	"node.passed":           {Responsible: true, Owners: true},
	"node.rejected":          {Responsible: true, Owners: true},
	"gate.pending":           {Responsible: true, Reviewers: true},
	"gate.overdue":           {Responsible: true, Reviewers: true},
	"gate.escalated":         {Responsible: true, Reviewers: true, Owners: true, Admins: true},
	"task.assigned":          {Responsible: true},
	"task.cancel_requested":  {Responsible: true, Owners: true},
	"task.cancelled":         {Responsible: true, Owners: true},
	"task.cancel_rejected":   {Responsible: true},
	"iteration.closed":       {Responsible: true, Owners: true, IterationAssignees: true},
}

// NotifyRecipients 按事件解析邮件收件人邮箱；空结果表示没有相关用户。
func (s *Service) NotifyRecipients(ctx context.Context, ev store.OutboxRow) ([]string, error) {
	aud, ok := notifyAudiences[ev.EventType]
	if !ok {
		return nil, nil
	}
	wtype := workitem.Scope(ev.SubjectType)
	if wtype != workitem.ScopeTask && wtype != workitem.ScopeIteration {
		return nil, nil
	}
	q := s.DB.Q()
	productID, err := store.ProductIDOfSubject(ctx, q, ev.SubjectType, ev.SubjectID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil // 工作项已删除：事件不再有相关用户
		}
		return nil, err
	}

	var ids []string
	if aud.Responsible {
		list, err := s.notifyResponsibleIDs(ctx, q, wtype, ev)
		if err != nil {
			return nil, err
		}
		ids = append(ids, list...)
	}
	if aud.IterationAssignees && wtype == workitem.ScopeIteration {
		list, err := store.ListIterationAssigneeIDs(ctx, q, ev.SubjectID)
		if err != nil {
			return nil, err
		}
		ids = append(ids, list...)
	}
	if aud.Reviewers {
		list, err := s.notifyReviewerIDs(ctx, q, wtype, ev, productID)
		if err != nil {
			return nil, err
		}
		ids = append(ids, list...)
	}
	if aud.Owners {
		list, err := store.ListProductMemberUserIDs(ctx, q, productID,
			[]string{string(product.MemberOwner)})
		if err != nil {
			return nil, err
		}
		ids = append(ids, list...)
	}
	if aud.Admins {
		list, err := store.ListUserIDsWithRole(ctx, q, identity.RoleAdmin)
		if err != nil {
			return nil, err
		}
		ids = append(ids, list...)
	}
	return store.EmailsOfUsers(ctx, q, ids)
}

// EmailData 是一封事件邮件的动态信息（app 层解析形态；notify 包有同名字段集，
// server 组装层做转换——依赖倒置：app 不 import integration）。
// 字段以显示名为主；内部 ID 由 notify 模板拼进括号展示。
type EmailData struct {
	ProductName     string
	ProductID       string
	WorkItemTitle   string // 任务标题 / 迭代名
	WorkItemNumber  string // CHK-12 / CHK-IT3
	WorkItemType    string // task | iteration
	WorkItemID      string
	NodeName        string
	NodeID          string
	ActorName       string // 评审人 / 被指派人显示名
	ActorID         string
	OverdueHours    float64 // gate.overdue / gate.escalated 的超期时长
	IterationStatus string  // iteration.closed 的收尾状态
}

// NotifyEmailData 按事件解析邮件动态信息（产品名、工作项标题、节点名、
// 操作者显示名等），供投递器发送前填入 HTML 模板。ok=false 表示主体已删除
// 或非工作项事件：投递器回退通用模板，不阻断投递。
func (s *Service) NotifyEmailData(ctx context.Context, ev store.OutboxRow) (EmailData, bool) {
	wtype := workitem.Scope(ev.SubjectType)
	if wtype != workitem.ScopeTask && wtype != workitem.ScopeIteration {
		return EmailData{}, false
	}
	q := s.DB.Q()
	productID, err := store.ProductIDOfSubject(ctx, q, ev.SubjectType, ev.SubjectID)
	if err != nil {
		return EmailData{}, false // 主体已删除或数据库异常：回退通用模板
	}
	d := EmailData{ProductID: productID, WorkItemType: ev.SubjectType, WorkItemID: ev.SubjectID}
	if p, err := store.ProductByID(ctx, q, productID); err == nil {
		d.ProductName = p.Name
	}
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, ev.SubjectID)
		if err != nil {
			return EmailData{}, false
		}
		d.WorkItemTitle, d.WorkItemNumber = t.Title, t.Number
	case workitem.ScopeIteration:
		it, err := store.IterationByID(ctx, q, ev.SubjectID)
		if err != nil {
			return EmailData{}, false
		}
		d.WorkItemTitle, d.WorkItemNumber = it.Name, it.Number
		d.IterationStatus = payloadString(ev.Payload, "status")
	}
	if nodeID := payloadString(ev.Payload, "node"); nodeID != "" {
		d.NodeID = nodeID
		d.NodeName = s.nodeNameOfSubject(ctx, q, wtype, ev.SubjectID, nodeID)
	}
	actorID := payloadString(ev.Payload, "reviewer")
	if ev.EventType == "task.assigned" {
		actorID = payloadString(ev.Payload, "assignee")
	}
	if actorID != "" {
		d.ActorID = actorID
		if u, err := store.UserByID(ctx, q, actorID); err == nil {
			d.ActorName = u.DisplayName
		}
	}
	if hours, ok := payloadFloat(ev.Payload, "hours_overdue"); ok {
		d.OverdueHours = hours
	}
	return d, true
}

// nodeNameOfSubject 解析事件主体当前实例里某节点的显示名（缺失退化为节点 id）。
func (s *Service) nodeNameOfSubject(ctx context.Context, q store.Querier,
	wtype workitem.Scope, workItemID, nodeID string) string {
	row, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return nodeID
	}
	def, err := workflow.ParseJSON(row.DefinitionJSON)
	if err != nil {
		return nodeID
	}
	if n, ok := def.Node(nodeID); ok && n.Name != "" {
		return n.Name
	}
	return nodeID
}

// payloadFloat 读 outbox 载荷里的数值字段（JSON 解出为 float64）。
func payloadFloat(payload map[string]any, key string) (float64, bool) {
	v, ok := payload[key].(float64)
	return v, ok
}

// notifyResponsibleIDs 取工作项责任人：任务 = 负责人（指派事件用事件里的被指派人），
// 迭代 = 创建人（迭代无「负责人」字段，创建人即推进者）。
func (s *Service) notifyResponsibleIDs(ctx context.Context, q store.Querier,
	wtype workitem.Scope, ev store.OutboxRow) ([]string, error) {
	switch wtype {
	case workitem.ScopeTask:
		if ev.EventType == "task.assigned" {
			if id := payloadString(ev.Payload, "assignee"); id != "" {
				return []string{id}, nil
			}
		}
		t, err := store.TaskByID(ctx, q, ev.SubjectID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, nil
			}
			return nil, err
		}
		return []string{t.AssigneeID}, nil
	case workitem.ScopeIteration:
		it, err := store.IterationByID(ctx, q, ev.SubjectID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, nil
			}
			return nil, err
		}
		return []string{it.CreatedBy}, nil
	}
	return nil, nil
}

// notifyReviewerIDs 按实例模板解析当前节点的合格评审人（gate.roles ∩ 产品非 guest 成员）。
func (s *Service) notifyReviewerIDs(ctx context.Context, q store.Querier,
	wtype workitem.Scope, ev store.OutboxRow, productID string) ([]string, error) {
	nodeID := payloadString(ev.Payload, "node")
	if nodeID == "" {
		return nil, nil
	}
	row, err := store.InstanceByWorkItem(ctx, q, wtype, ev.SubjectID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil // 无实例（工作项未建流程）：无评审人可通知
		}
		return nil, err
	}
	def, err := workflow.ParseJSON(row.DefinitionJSON)
	if err != nil {
		return nil, nil // 定义损坏：不影响其余受众
	}
	node, ok := def.Node(nodeID)
	if !ok || node.Gate == nil || len(node.Gate.Roles) == 0 {
		return nil, nil
	}
	candidates, err := store.ListEligibleReviewers(ctx, q, productID, roleNames(node.Gate.Roles))
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.UserID)
	}
	return out, nil
}

// payloadString 读 outbox 载荷里的字符串字段（JSON 解出为 string）。
func payloadString(payload map[string]any, key string) string {
	v, ok := payload[key].(string)
	if !ok {
		return ""
	}
	return v
}
