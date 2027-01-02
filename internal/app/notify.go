package app

// notify.go：邮件通知收件人解析（通知按「相关用户」投递，docs/domain/integrations.md）。
// 事件不再群发到一组固定邮箱，而是按事件语义解析相关成员：任务负责人、迭代创建人、
// 当前节点的合格评审人、产品 owner、评审升级兜底的 admin。收件地址取自成员设置里的
// 邮箱（users.email）。CHALKLINE_NOTIFY_EMAILS 只在解析不出任何相关用户时兜底。
// 依赖方向：notify.SMTP.Recipients 由 server 组装层注入本层解析结果（app 不 import integration）。

import (
	"context"
	"errors"
	"strings"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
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
	// Members 工作项的参与成员：任务 = 任务成员（含跟踪者）+ 所属迭代 PM；
	// 迭代 = 迭代全部成员（PM / dev / test / 跟踪者）。
	// 任务进展邮件只发任务级相关人 + 迭代 PM（2026-12 权限模型）。
	Members bool
	// ProductMembers 产品全体成员（owner / member / guest，启用状态）：
	// 仅用于迭代创建通知——新建迭代告知所有产品成员。
	ProductMembers bool
}

// notifyAudiences 是事件 → 相关用户映射（与 notify 包可发邮件的事件集合一致）。
// 每个事件都会通知工作项相关的全部成员（迭代成员与任务成员，含跟踪者）。
var notifyAudiences = map[string]notifyAudience{
	"iteration.created":     {ProductMembers: true},
	"node.started":          {Responsible: true, Members: true},
	"node.ready":            {Responsible: true, Members: true},
	"node.passed":           {Responsible: true, Owners: true, Members: true},
	"node.rejected":         {Responsible: true, Owners: true, Members: true},
	"gate.pending":          {Responsible: true, Reviewers: true, Members: true},
	"gate.overdue":          {Responsible: true, Reviewers: true, Members: true},
	"gate.escalated":        {Responsible: true, Reviewers: true, Owners: true, Admins: true, Members: true},
	"task.assigned":         {Responsible: true, Members: true},
	"task.cancel_requested": {Responsible: true, Owners: true, Members: true},
	"task.cancelled":        {Responsible: true, Owners: true, Members: true},
	"task.cancel_rejected":  {Responsible: true, Members: true},
	"iteration.closed":      {Responsible: true, Owners: true, IterationAssignees: true, Members: true},
	// 材料事件：节点新增 / 补挂 / 拷贝文档（提交节点携带材料、补挂材料）。
	"artifact.added": {Responsible: true, Reviewers: true, Members: true},
}

// NotifyRecipient 是解析出的邮件收件人：Email 为投递地址，UserID 为对应成员 id
// （用于按收件人个人时区渲染邮件时间）。
type NotifyRecipient struct {
	Email  string
	UserID string
}

// NotifyRecipients 按事件解析邮件收件人：nil 表示没有相关用户（SMTP 回退兜底收件人）；
// 非 nil 空列表表示相关用户存在但全部关闭了该类型邮件（不回退兜底，跳过发送）。
func (s *Service) NotifyRecipients(ctx context.Context, ev store.OutboxRow) ([]NotifyRecipient, error) {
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
	if aud.Members {
		list, err := s.notifyMemberIDs(ctx, q, wtype, ev.SubjectID)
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
	if aud.ProductMembers {
		list, err := store.ListProductMemberUserIDs(ctx, q, productID, []string{
			string(product.MemberOwner), string(product.MemberMember), string(product.MemberGuest),
		})
		if err != nil {
			return nil, err
		}
		ids = append(ids, list...)
	}
	users, err := store.RecipientsOfUsersForEvent(ctx, q, ids, ev.EventType)
	if err != nil {
		return nil, err
	}
	if len(users) > 0 {
		out := make([]NotifyRecipient, 0, len(users))
		for _, u := range users {
			out = append(out, NotifyRecipient{Email: u.Email, UserID: u.ID})
		}
		return out, nil
	}
	muted, err := store.AnyUserMutedEvent(ctx, q, ids, ev.EventType)
	if err != nil {
		return nil, err
	}
	if muted {
		// 相关用户存在但都主动关闭了该类型邮件：返回非 nil 空列表，
		// SMTP 通道据此跳过发送且不回退兜底收件人（CHALKLINE_NOTIFY_EMAILS）。
		return []NotifyRecipient{}, nil
	}
	return nil, nil
}

// EmailData 是一封事件邮件的动态信息（app 层解析形态；notify 包有同名字段集，
// server 组装层做转换——依赖倒置：app 不 import integration）。
// 字段以显示名与业务编号为主；内部 ID 不用于展示（链接路径仍需内部 ID）。
type EmailData struct {
	ProductName     string
	ProductKey      string // 产品编号前缀（如 CHK），括号内展示
	ProductID       string
	IterationName   string // 所属迭代名（任务事件为所属迭代；迭代事件为迭代自身）
	IterationNumber string // 所属迭代编号（CHK-IT3）
	IterationID     string
	WorkItemTitle   string // 任务标题 / 迭代名
	WorkItemNumber  string // CHK-12 / CHK-IT3
	WorkItemType    string // task | iteration
	WorkItemID      string
	WorkItemSummary string // 任务描述 / 迭代目标（摘要原文；模板做三行预览）
	NodeName        string
	NodeID          string
	ActorName       string // 评审人 / 被指派人显示名
	ActorUsername   string // 评审人 / 被指派人登录名（括号内展示）
	ActorID         string
	OverdueHours    float64 // gate.overdue / gate.escalated 的超期时长
	IterationStatus string  // iteration.closed 的收尾状态
	// ReviewComment 是驳回意见原文：node.rejected 为评审意见，task.cancel_rejected 为驳回理由。
	ReviewComment string
	Artifacts     []EmailArtifactSummary
	// AddedArtifacts 是本次事件新增 / 补挂 / 拷贝的材料（artifact.added 展示用）。
	AddedArtifacts []EmailArtifactSummary
	// Locale 是收件语境语言（取主要操作人的界面语言偏好；空 = 中文）。
	Locale string
}

// EmailArtifactSummary 是节点当前材料的摘要信息（邮件正文展示用）。
type EmailArtifactSummary struct {
	ID      string
	Title   string
	Kind    string // 材料类型展示名
	Summary string // 摘要原文（为空时已回退正文）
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
		d.ProductName, d.ProductKey = p.Name, p.Key
	}
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, ev.SubjectID)
		if err != nil {
			return EmailData{}, false
		}
		d.WorkItemTitle, d.WorkItemNumber = t.Title, t.Number
		d.WorkItemSummary = t.Description
		d.IterationID = t.IterationID
		if it, ierr := store.IterationByID(ctx, q, t.IterationID); ierr == nil {
			d.IterationName, d.IterationNumber = it.Name, it.Number
		}
	case workitem.ScopeIteration:
		it, err := store.IterationByID(ctx, q, ev.SubjectID)
		if err != nil {
			return EmailData{}, false
		}
		d.WorkItemTitle, d.WorkItemNumber = it.Name, it.Number
		d.WorkItemSummary = it.Goal
		d.IterationStatus = payloadString(ev.Payload, "status")
		d.IterationID, d.IterationName, d.IterationNumber = it.ID, it.Name, it.Number
	}
	if nodeID := payloadString(ev.Payload, "node"); nodeID != "" {
		d.NodeID = nodeID
		d.NodeName = s.nodeNameOfSubject(ctx, q, wtype, ev.SubjectID, nodeID)
		d.Artifacts = s.notifyNodeArtifacts(ctx, q, wtype, ev.SubjectID, nodeID)
	}
	actorID := payloadString(ev.Payload, "reviewer")
	if ev.EventType == "task.assigned" {
		actorID = payloadString(ev.Payload, "assignee")
	}
	// node.started：事件载荷是 starter（开始推进的人），同样作为操作者展示。
	if ev.EventType == "node.started" {
		actorID = payloadString(ev.Payload, "starter")
	}
	// task.cancel_requested：载荷 requester 为发起中止请求的人。
	if ev.EventType == "task.cancel_requested" {
		actorID = payloadString(ev.Payload, "requester")
	}
	// artifact.added：载荷 actor 为提交 / 补挂 / 拷贝文档的操作者，artifacts 为本次新增材料。
	if ev.EventType == "artifact.added" {
		actorID = payloadString(ev.Payload, "actor")
		d.AddedArtifacts = payloadAddedArtifacts(ev.Payload)
		if len(d.AddedArtifacts) > 0 {
			cat := workitem.BuiltinKindCatalog()
			if loaded, err := s.kindCatalog(ctx, q); err == nil {
				cat = loaded
			}
			for i := range d.AddedArtifacts {
				if spec, ok := cat.Spec(workitem.ArtifactKind(d.AddedArtifacts[i].Kind)); ok && spec.Label != "" {
					d.AddedArtifacts[i].Kind = spec.Label
				}
				if strings.TrimSpace(d.AddedArtifacts[i].Title) == "" {
					d.AddedArtifacts[i].Title = d.AddedArtifacts[i].Kind
				}
			}
		}
	}
	if actorID != "" {
		d.ActorID = actorID
		if u, err := store.UserByID(ctx, q, actorID); err == nil {
			d.ActorName, d.ActorUsername = u.DisplayName, u.Username
		}
		// 邮件语言取主要操作人的界面语言偏好（无操作人事件回退中文）。
		if prefs, err := store.UserPreferencesOf(ctx, q, actorID); err == nil {
			d.Locale = prefs.Locale
		}
	}
	if hours, ok := payloadFloat(ev.Payload, "hours_overdue"); ok {
		d.OverdueHours = hours
	}
	// 驳回类事件把意见原文带入邮件正文（node.rejected 的评审意见 / task.cancel_rejected 的驳回理由）。
	if ev.EventType == "node.rejected" || ev.EventType == "task.cancel_rejected" {
		d.ReviewComment = payloadString(ev.Payload, "comment")
	}
	return d, true
}

// nodeNameOfSubject 解析事件主体当前实例里某节点的显示名；解析不到时返回空串
// （不向收件人展示内部节点 ID，由模板退化为「当前节点」）。
func (s *Service) nodeNameOfSubject(ctx context.Context, q store.Querier,
	wtype workitem.Scope, workItemID, nodeID string) string {
	row, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return ""
	}
	def, err := workflow.ParseJSON(row.DefinitionJSON)
	if err != nil {
		return ""
	}
	if n, ok := def.Node(nodeID); ok && strings.TrimSpace(n.Name) != "" {
		return n.Name
	}
	return ""
}

// notifyNodeArtifacts 收集节点当前材料的摘要（节点进展与门禁类事件）。
// 评审驳回封存后当前单份材料已归档；若没有进行中的单份材料（含仅有台账条目），
// 回退补充最近一轮归档的单份文档。
func (s *Service) notifyNodeArtifacts(ctx context.Context, q store.Querier,
	wtype workitem.Scope, workItemID, nodeID string) []EmailArtifactSummary {
	inst, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return nil
	}
	var refs []notifyArtifactRef
	maxActiveRound := 0
	rows, err := store.ListArtifacts(ctx, q, inst.ID)
	if err == nil {
		for _, r := range rows {
			if r.Ref.NodeID == nodeID {
				refs = append(refs, notifyArtifactRef{ID: r.ID, Ref: r.Ref})
				if r.RoundNo > maxActiveRound {
					maxActiveRound = r.RoundNo
				}
			}
		}
	}
	if maxActiveRound == 0 {
		// 当前没有进行中的单份材料（评审驳回已封存或仅有台账条目）：补最近封存轮次的文档。
		versions, err := store.ListArtifactVersions(ctx, q, inst.ID)
		if err == nil {
			if archived := latestArchivedNodeRefs(versions, nodeID); len(archived) > 0 {
				refs = append(archived, refs...)
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	cat := workitem.BuiltinKindCatalog()
	if loaded, err := s.kindCatalog(ctx, q); err == nil {
		cat = loaded
	}
	out := make([]EmailArtifactSummary, 0, len(refs))
	for _, ref := range refs {
		kindLabel := string(ref.Ref.Kind)
		if spec, ok := cat.Spec(ref.Ref.Kind); ok && spec.Label != "" {
			kindLabel = spec.Label
		}
		title := strings.TrimSpace(ref.Ref.Title)
		summary := strings.TrimSpace(ref.Ref.Summary)
		if summary == "" {
			summary = strings.TrimSpace(ref.Ref.Content)
		}
		if title == "" && summary == "" {
			continue
		}
		out = append(out, EmailArtifactSummary{ID: ref.ID, Title: title, Kind: kindLabel, Summary: summary})
	}
	return out
}

// notifyArtifactRef 是节点材料引用及其行 ID（行 ID 用于生成文档全屏页面链接）。
type notifyArtifactRef struct {
	ID  string
	Ref workitem.ArtifactRef
}

// latestArchivedNodeRefs 从归档版本里取节点最近一轮的材料引用（按评审轮次；旧数据按替换时间）。
func latestArchivedNodeRefs(versions []store.ArtifactVersionRow, nodeID string) []notifyArtifactRef {
	filtered := make([]store.ArtifactVersionRow, 0, len(versions))
	for _, v := range versions {
		if v.Ref.NodeID == nodeID {
			filtered = append(filtered, v)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	refs := make([]notifyArtifactRef, 0, len(filtered))
	maxRound := 0
	for _, v := range filtered {
		if v.RoundNo > maxRound {
			maxRound = v.RoundNo
		}
	}
	if maxRound > 0 {
		for _, v := range filtered {
			if v.RoundNo == maxRound {
				refs = append(refs, notifyArtifactRef{ID: v.ArtifactID, Ref: v.Ref})
			}
		}
		return refs
	}
	latest := filtered[0].ReplacedAt
	for _, v := range filtered {
		if v.ReplacedAt.Equal(latest) {
			refs = append(refs, notifyArtifactRef{ID: v.ArtifactID, Ref: v.Ref})
		}
	}
	return refs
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

// notifyMemberIDs 解析工作项的相关成员：
//   - 迭代：迭代全部成员（PM / dev / test / 跟踪者）；
//   - 任务：任务成员（含跟踪者，保证订阅邮件）+ 所属迭代 PM。
//
// 迭代 dev / test 若不是任务成员则不收任务邮件（页面只读，邮件也不打扰）；
// 负责人由 Responsible 受众单独覆盖。
func (s *Service) notifyMemberIDs(ctx context.Context, q store.Querier,
	wtype workitem.Scope, workItemID string) ([]string, error) {
	switch wtype {
	case workitem.ScopeIteration:
		return store.ListIterationMemberUserIDs(ctx, q, workItemID, nil)
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, workItemID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, nil
			}
			return nil, err
		}
		var ids []string
		taskMembers, err := store.ListTaskMemberUserIDs(ctx, q, workItemID, nil)
		if err != nil {
			return nil, err
		}
		ids = append(ids, taskMembers...)
		iterPMs, err := store.ListIterationMemberUserIDs(ctx, q, t.IterationID,
			[]string{string(planning.IterationRolePM), string(planning.IterationRoleTM)})
		if err != nil {
			return nil, err
		}
		ids = append(ids, iterPMs...)
		return ids, nil
	}
	return nil, nil
}

// payloadAddedArtifacts 读取 artifact.added 载荷里的新增材料条目（id / 类型 / 标题）。
// 载荷由事件写入时生成，只带标识与标题，不携带正文。
func payloadAddedArtifacts(payload map[string]any) []EmailArtifactSummary {
	raw, ok := payload["artifacts"]
	if !ok {
		return nil
	}
	var items []map[string]any
	switch list := raw.(type) {
	case []any:
		items = make([]map[string]any, 0, len(list))
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				items = append(items, m)
			}
		}
	case []map[string]any:
		items = list
	default:
		return nil
	}
	if len(items) == 0 {
		return nil
	}
	out := make([]EmailArtifactSummary, 0, len(items))
	for _, m := range items {
		out = append(out, EmailArtifactSummary{
			ID:    payloadString(m, "id"),
			Kind:  payloadString(m, "kind"),
			Title: strings.TrimSpace(payloadString(m, "title")),
		})
	}
	return out
}

// payloadString 读 outbox 载荷里的字符串字段（JSON 解出为 string）。
func payloadString(payload map[string]any, key string) string {
	v, ok := payload[key].(string)
	if !ok {
		return ""
	}
	return v
}
