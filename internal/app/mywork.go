package app

// mywork.go：我的工作项聚合（chalkline_list_my_work_items，issue #31）。
// 可见性边界为可见产品（product_members，含 guest）；关系优先级：
// assignee > submitter > reviewer > member。

import (
	"context"
	"sort"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
)

// MyWorkItemsQuery 是「我的工作项」聚合查询参数。
type MyWorkItemsQuery struct {
	ProductID string // 可选；省略时按可见产品聚合
	Scope     string // iteration | task | all（空 = all）
	Status    string // open | all（空 = open）
}

// MyWorkItemView 是「我的工作项」条目。
type MyWorkItemView struct {
	Type         string          `json:"type"` // iteration | task
	ID           string          `json:"id"`
	ProductID    string          `json:"productId"`
	Number       string          `json:"number,omitempty"`
	Name         string          `json:"name,omitempty"`
	Title        string          `json:"title,omitempty"`
	Status       string          `json:"status"`
	IterationID  string          `json:"iterationId,omitempty"`
	CurrentNodes []NodeStateView `json:"currentNodes,omitempty"`
	MyRole       string          `json:"myRole"`
	LastActedAt  string          `json:"lastActedAt,omitempty"`
}

// 关系角色取值（myRole）。
const (
	MyWorkRoleAssignee  = "assignee"
	MyWorkRoleSubmitter = "submitter"
	MyWorkRoleReviewer  = "reviewer"
	MyWorkRoleMember    = "member"
)

// parseMyWorkScope 解析 scope，空默认 all。
func parseMyWorkScope(s string) (wantIter, wantTask bool, err error) {
	switch s {
	case "", "all":
		return true, true, nil
	case "iteration":
		return true, false, nil
	case "task":
		return false, true, nil
	}
	return false, false, Invalid("scope %q 非法，应为 iteration / task / all", s)
}

// parseMyWorkStatus 解析 status，空默认 open；返回是否只保留非终态。
func parseMyWorkStatus(s string) (openOnly bool, err error) {
	switch s {
	case "", "open":
		return true, nil
	case "all":
		return false, nil
	}
	return false, Invalid("status %q 非法，应为 open / all", s)
}

// myWorkRelation 是操作者与某工作项的关系集合。
type myWorkRelation struct {
	Assignee  bool
	Submitter bool
	Reviewer  bool
}

// myWorkRole 选最高优先级关系；无显式关系时为可见成员 member。
func myWorkRole(rel myWorkRelation) string {
	switch {
	case rel.Assignee:
		return MyWorkRoleAssignee
	case rel.Submitter:
		return MyWorkRoleSubmitter
	case rel.Reviewer:
		return MyWorkRoleReviewer
	default:
		return MyWorkRoleMember
	}
}

func myWorkRoleRank(role string) int {
	switch role {
	case MyWorkRoleAssignee:
		return 4
	case MyWorkRoleSubmitter:
		return 3
	case MyWorkRoleReviewer:
		return 2
	}
	return 1
}

// sortMyWorkItems 排序：最近动作在前；同时间按关系优先级、类型、编号。
func sortMyWorkItems(items []MyWorkItemView) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.LastActedAt != b.LastActedAt {
			if a.LastActedAt == "" {
				return false
			}
			if b.LastActedAt == "" {
				return true
			}
			return a.LastActedAt > b.LastActedAt
		}
		if ra, rb := myWorkRoleRank(a.MyRole), myWorkRoleRank(b.MyRole); ra != rb {
			return ra > rb
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Number != b.Number {
			return a.Number < b.Number
		}
		return a.ID < b.ID
	})
}

// ListMyWorkItems 汇总我提交/我负责/待我审批/我参与的工作项（chalkline_list_my_work_items）。
func (s *Service) ListMyWorkItems(ctx context.Context, actor Actor, in MyWorkItemsQuery) ([]MyWorkItemView, error) {
	wantIter, wantTask, err := parseMyWorkScope(in.Scope)
	if err != nil {
		return nil, err
	}
	openOnly, err := parseMyWorkStatus(in.Status)
	if err != nil {
		return nil, err
	}
	q := s.DB.Q()

	var products []store.ProductRow
	if in.ProductID != "" {
		if _, err := s.mustView(ctx, q, actor, in.ProductID); err != nil {
			return nil, err
		}
		p, err := store.ProductByID(ctx, q, in.ProductID)
		if err != nil {
			return nil, wrapNotFound(err, "产品不存在或不可见")
		}
		products = []store.ProductRow{p}
	} else {
		products, err = store.ListVisibleProducts(ctx, q, actor.UserID, actor.IsAdmin)
		if err != nil {
			return nil, err
		}
	}
	if len(products) == 0 {
		return []MyWorkItemView{}, nil
	}

	// 迭代与任务（仅可见产品；按 scope/status 过滤）。
	var iters []store.IterationRow
	var tasks []store.TaskRow
	for _, p := range products {
		if wantIter {
			rows, err := store.ListIterationsByProduct(ctx, q, p.ID, nil)
			if err != nil {
				return nil, err
			}
			for _, it := range rows {
				if openOnly && it.Status.Terminal() {
					continue
				}
				iters = append(iters, it)
			}
		}
		if wantTask {
			rows, err := store.ListTasksByProduct(ctx, q, p.ID)
			if err != nil {
				return nil, err
			}
			tasks = append(tasks, rows...)
		}
	}

	// 任务状态投影：草稿为 draft，其余由实例终态推导。
	taskStatus := make(map[string]planning.TaskStatus, len(tasks))
	var nonDraftTaskIDs []string
	for _, t := range tasks {
		if t.IsDraft {
			taskStatus[t.ID] = planning.TaskStatusDraft
			continue
		}
		nonDraftTaskIDs = append(nonDraftTaskIDs, t.ID)
	}
	terminals, err := store.ListTaskTerminals(ctx, q, nonDraftTaskIDs)
	if err != nil {
		return nil, err
	}
	for _, tr := range terminals {
		taskStatus[tr.WorkItemID] = taskStatusOf(tr.TerminalNodeID, tr.DefinitionJSON, tr.Cancelled)
	}
	if openOnly {
		kept := tasks[:0]
		for _, t := range tasks {
			if st, ok := taskStatus[t.ID]; ok && st.Terminal() {
				continue
			}
			kept = append(kept, t)
		}
		tasks = kept
	}

	iterIDs := make([]string, 0, len(iters))
	for _, it := range iters {
		iterIDs = append(iterIDs, it.ID)
	}
	taskIDs := make([]string, 0, len(tasks))
	for _, t := range tasks {
		taskIDs = append(taskIDs, t.ID)
	}

	iterAudits, err := store.ListActorWorkSummaries(ctx, q, actor.UserID, string(workitem.ScopeIteration), iterIDs)
	if err != nil {
		return nil, err
	}
	taskAudits, err := store.ListActorWorkSummaries(ctx, q, actor.UserID, string(workitem.ScopeTask), taskIDs)
	if err != nil {
		return nil, err
	}
	iterReviewed, err := store.ListReviewedSubjects(ctx, q, actor.UserID, string(workitem.ScopeIteration), iterIDs)
	if err != nil {
		return nil, err
	}
	taskReviewed, err := store.ListReviewedSubjects(ctx, q, actor.UserID, string(workitem.ScopeTask), taskIDs)
	if err != nil {
		return nil, err
	}

	// 待我审批的门禁同样视为 reviewer 关系（与 get_pending_reviews 同源）。
	pending, err := s.ListPendingReviews(ctx, actor)
	if err != nil {
		return nil, err
	}
	pendingSet := make(map[string]bool, len(pending))
	for _, p := range pending {
		pendingSet[p.WorkItemType+":"+p.WorkItemID] = true
	}

	items := make([]MyWorkItemView, 0, len(iters)+len(tasks))
	for _, it := range iters {
		summary := iterAudits[it.ID]
		role := myWorkRole(myWorkRelation{
			Submitter: summary.Submitted,
			Reviewer: !iterReviewed[it.ID].IsZero() ||
				pendingSet[string(workitem.ScopeIteration)+":"+it.ID],
		})
		v := MyWorkItemView{
			Type: "iteration", ID: it.ID, ProductID: it.ProductID, Number: it.Number,
			Name: it.Name, Status: string(it.Status), MyRole: role,
		}
		if !summary.LastActedAt.IsZero() {
			v.LastActedAt = summary.LastActedAt.UTC().Format(time.RFC3339)
		}
		v.CurrentNodes = s.iterationCurrentNodes(ctx, q, it.ID)
		items = append(items, v)
	}
	for _, t := range tasks {
		summary := taskAudits[t.ID]
		role := myWorkRole(myWorkRelation{
			Assignee:  t.AssigneeID != "" && t.AssigneeID == actor.UserID,
			Submitter: summary.Submitted,
			Reviewer: !taskReviewed[t.ID].IsZero() ||
				pendingSet[string(workitem.ScopeTask)+":"+t.ID],
		})
		number := t.Number
		if t.IsDraft {
			number = ""
		}
		st := taskStatus[t.ID]
		if st == "" {
			st = planning.TaskOpen
		}
		v := MyWorkItemView{
			Type: "task", ID: t.ID, ProductID: t.ProductID, IterationID: t.IterationID,
			Number: number, Title: t.Title, Status: string(st), MyRole: role,
		}
		if !summary.LastActedAt.IsZero() {
			v.LastActedAt = summary.LastActedAt.UTC().Format(time.RFC3339)
		}
		items = append(items, v)
	}
	sortMyWorkItems(items)
	return items, nil
}

// iterationCurrentNodes 取迭代实例当前节点（供 list_my_work_items 条目展示）；无实例时返回空。
func (s *Service) iterationCurrentNodes(ctx context.Context, q store.Querier, iterationID string) []NodeStateView {
	instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeIteration, iterationID)
	if err != nil {
		return nil
	}
	states, err := store.ListNodeStates(ctx, q, instRow.ID)
	if err != nil {
		return nil
	}
	inst, err := store.RowsToInstance(instRow, states)
	if err != nil {
		return nil
	}
	return currentNodesView(inst)
}
