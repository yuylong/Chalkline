package mcp

import (
	"context"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// detail=summary|full（docs/domain/mcp.md「返回契约」）：默认 summary，只回节点/门禁/下一步，
// 避免完整 InstanceView（含材料正文与审批历史）撑爆客户端；full 保持原有全量结构。
const (
	detailSummary = "summary"
	detailFull    = "full"
)

type detailArg struct {
	Detail string `json:"detail,omitempty"`
}

func (a detailArg) resolve() (string, error) { return a.resolveDefault(detailSummary) }

func (a detailArg) resolveDefault(def string) (string, error) {
	switch a.Detail {
	case "":
		return def, nil
	case detailSummary, detailFull:
		return a.Detail, nil
	}
	return "", app.Invalid("detail %q 非法，应为 summary / full", a.Detail)
}

type detailNode struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
}

type detailGate struct {
	Passed               bool     `json:"passed"`
	Approvals            int      `json:"approvals"`
	ApprovalsNeeded      int      `json:"approvalsNeeded"`
	PendingRejects       []string `json:"pendingRejects,omitempty"`
	MissingArtifacts     []string `json:"missingArtifacts,omitempty"`
	ChildrenBlocked      bool     `json:"childrenBlocked,omitempty"`
	IterationBlocked     bool     `json:"iterationBlocked,omitempty"`
	AssignedTasksBlocked bool     `json:"assignedTasksBlocked,omitempty"`
	AssignedTasksOpen    int      `json:"assignedTasksOpen,omitempty"`
}

// nodeOpSummary 是节点写工具的 summary 返回体：不含 instance 全量节点、材料正文与历史。
type nodeOpSummary struct {
	Node           detailNode            `json:"node"`
	Gate           *detailGate           `json:"gate,omitempty"`
	NextActions    []workflow.ActionView `json:"nextActions"`
	ApprovalsReset bool                  `json:"approvalsReset"`
	ResetScope     string                `json:"resetScope,omitempty"`
}

// instanceSummary 是 InstanceView 的摘要投影：只留当前节点与进度，不含全量节点/材料/审批。
type instanceSummary struct {
	WorkflowID   string                     `json:"workflowId"`
	Scope        string                     `json:"scope"`
	Status       string                     `json:"status,omitempty"`
	Terminal     string                     `json:"terminal,omitempty"`
	ProgressPct  int                        `json:"progressPct"`
	CurrentNodes []workflow.CurrentNodeView `json:"currentNodes"`
}

// taskSummary 是 get_task 的 summary 返回体：任务基础字段 + 工作流摘要 + 下一步。
type taskSummary struct {
	app.TaskView
	Workflow      *instanceSummary           `json:"workflow,omitempty"`
	NextActions   []workflow.ActionView      `json:"nextActions"`
	CancelRequest *app.TaskCancelRequestView `json:"cancelRequest,omitempty"`
	Ticket        *app.ProcessTicketView     `json:"ticket,omitempty"`
	Permissions   app.WorkItemPermissions    `json:"permissions"`
}

// iterationSummary 是 get_iteration 的 summary 返回体：迭代基础字段 + 当前节点 + 工作流摘要 + 下一步。
type iterationSummary struct {
	app.IterationView
	CurrentNodes []workflow.CurrentNodeView `json:"currentNodes"`
	ProgressPct  int                        `json:"progressPct"`
	OpenTasks    int64                      `json:"openTasks"`
	WorkflowName string                     `json:"workflowName"`
	Workflow     *instanceSummary           `json:"workflow,omitempty"`
	NextActions  []workflow.ActionView      `json:"nextActions"`
	Permissions  app.WorkItemPermissions    `json:"permissions"`
}

func (d Deps) nodeOpOut(ctx context.Context, svc app.API, actor app.Actor, scope workitem.Scope, workItemID, detail string, out app.NodeOpResult) any {
	if detail == detailFull {
		return out
	}
	sum := nodeOpSummary{
		Node: detailNode{ID: out.Node.ID, Name: out.Node.Name,
			Status: out.Node.Status, Version: out.Node.Version},
		NextActions:    []workflow.ActionView{},
		ApprovalsReset: out.ApprovalsReset,
		ResetScope:     out.ResetScope,
	}
	if out.Gate != nil {
		sum.Gate = &detailGate{
			Passed:               out.Gate.Passed,
			Approvals:            out.Gate.Approvals,
			ApprovalsNeeded:      out.Gate.ApprovalsNeeded,
			PendingRejects:       out.Gate.PendingRejects,
			MissingArtifacts:     out.Gate.MissingArtifacts,
			ChildrenBlocked:      out.Gate.ChildrenBlocked,
			IterationBlocked:     out.Gate.IterationBlocked,
			AssignedTasksBlocked: out.Gate.AssignedTasksBlocked,
			AssignedTasksOpen:    out.Gate.AssignedTasksOpen,
		}
	}
	if report, err := svc.GetNextAction(ctx, actor, scope, workItemID); err == nil {
		sum.NextActions = nextActionsOf(report)
	}
	return sum
}

func (d Deps) taskDetailOut(ctx context.Context, svc app.API, actor app.Actor, detail string, out app.TaskDetail) any {
	if detail == detailFull {
		return out
	}
	sum := taskSummary{
		TaskView:      out.TaskView,
		Workflow:      instanceSummaryOf(out.Workflow),
		NextActions:   []workflow.ActionView{},
		CancelRequest: out.CancelRequest,
		Ticket:        out.Ticket,
		Permissions:   out.Permissions,
	}
	// 草稿任务没有工作流实例，取不到下一步。
	if out.Workflow != nil {
		if report, err := svc.GetNextAction(ctx, actor, workitem.ScopeTask, out.ID); err == nil {
			sum.Workflow.applyNextAction(report)
			sum.NextActions = nextActionsOf(report)
		}
	}
	return sum
}

func (d Deps) iterationDetailOut(ctx context.Context, svc app.API, actor app.Actor, detail string, out app.IterationDetail) any {
	if detail == detailFull {
		return out
	}
	sum := iterationSummary{
		IterationView: out.IterationView,
		CurrentNodes:  currentNodesOf(out.CurrentNodes),
		ProgressPct:   out.ProgressPct,
		OpenTasks:     out.OpenTasks,
		WorkflowName:  out.WorkflowName,
		Workflow:      instanceSummaryOf(out.Workflow),
		NextActions:   []workflow.ActionView{},
		Permissions:   out.Permissions,
	}
	if out.Workflow != nil {
		if report, err := svc.GetNextAction(ctx, actor, workitem.ScopeIteration, out.ID); err == nil {
			sum.Workflow.applyNextAction(report)
			sum.CurrentNodes = sum.Workflow.CurrentNodes
			sum.NextActions = nextActionsOf(report)
		}
	}
	return sum
}

// artifactOut 的 summary 只去正文与提交时快照，保留引用元数据。
func artifactOut(v app.ArtifactView, detail string) any {
	if detail == detailFull {
		return v
	}
	v.Content = ""
	v.Snapshot = nil
	return v
}

func instanceSummaryOf(iv *app.InstanceView) *instanceSummary {
	if iv == nil {
		return nil
	}
	return &instanceSummary{
		WorkflowID:   iv.WorkflowID,
		Scope:        iv.Scope,
		Terminal:     iv.Terminal,
		ProgressPct:  iv.ProgressPct,
		CurrentNodes: currentNodesOf(iv.Nodes),
	}
}

func (s *instanceSummary) applyNextAction(report workflow.NextActionReport) {
	if s == nil {
		return
	}
	s.Status = report.Status
	if report.CurrentNodes != nil {
		s.CurrentNodes = report.CurrentNodes
	}
}

func currentNodesOf(nodes []app.NodeStateView) []workflow.CurrentNodeView {
	out := make([]workflow.CurrentNodeView, 0)
	for _, n := range nodes {
		switch n.Status {
		case string(workitem.StatusReady), string(workitem.StatusInProgress),
			string(workitem.StatusAwaitingReview), string(workitem.StatusRejected):
			out = append(out, workflow.CurrentNodeView{ID: n.ID, Name: n.Name,
				Status: workitem.NodeStatus(n.Status)})
		}
	}
	return out
}

func nextActionsOf(report workflow.NextActionReport) []workflow.ActionView {
	if report.NextActions == nil {
		return []workflow.ActionView{}
	}
	return report.NextActions
}
