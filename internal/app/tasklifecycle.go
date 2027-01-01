package app

// tasklifecycle.go：任务草稿转正与中止用例（docs/domain/model.md「任务草稿」「任务中止」）。
// 草稿 = 规划暂存：任意阶段可建，转正（当前阶段允许该类型，不变量 5）才取号、
// 实例化任务流、建票；转正后不可删除。中止 = 正式任务的唯一终止出口：
// 请求（理由必填）→ owner / pm / admin 审批 → 引擎 Cancel 置位，全程留痕。

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// PromoteTask 草稿转正：只能对草稿链顶端（父任务不是草稿）的草稿调用，
// 整棵草稿子树一并转正。当前迭代节点必须允许子树里出现的每种任务类型
// （不变量 5 对正式任务生效）。转正即取号（编号自此不可变，不变量 3）、
// 实例化任务流、建票、发指派通知；此后任务不可删除，终止只能走中止流程。
func (s *Service) PromoteTask(ctx context.Context, actor Actor, taskID string) ([]TaskView, error) {
	var out []TaskView
	var processActions []processAction
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		t, err := store.TaskByID(ctx, q, taskID)
		if err != nil {
			return wrapNotFound(err, "任务不存在或不可见")
		}
		if !t.IsDraft {
			return Invalid("任务 %s 不是草稿，无需转正", t.Number)
		}
		if t.ParentID != nil {
			p, err := store.TaskByID(ctx, q, *t.ParentID)
			if err != nil {
				return err
			}
			if p.IsDraft {
				return Invalid("请对草稿链顶端的任务转正：整棵草稿树会一并转正")
			}
		}
		mc, err := s.mustView(ctx, q, actor, t.ProductID)
		if err != nil {
			return err
		}
		it, err := store.IterationByID(ctx, q, t.IterationID)
		if err != nil {
			return wrapNotFound(err, "迭代不存在或不可见")
		}
		if err := s.canCreateTaskInIteration(ctx, q, actor, mc, it.ID); err != nil {
			return err
		}
		if it.ProductID != t.ProductID {
			return Invalid("任务与迭代产品不一致（不变量 2）")
		}
		p, err := store.ProductByID(ctx, q, it.ProductID)
		if err != nil {
			return err
		}

		tree, err := s.collectDraftTree(ctx, q, t)
		if err != nil {
			return err
		}

		// 阶段白名单：子树里出现的每种类型都必须被当前节点允许。
		seen := map[planning.TaskKind]bool{}
		for _, node := range tree {
			if seen[node.Kind] {
				continue
			}
			seen[node.Kind] = true
			if err := s.ensureIterationAllowsKind(ctx, q, it, node.Kind); err != nil {
				return err
			}
		}

		// 取号（父先于子，子编号由父新编号延伸）→ 实例化 → 转正落库。
		numbers := map[string]string{}
		now := s.Now()
		for _, node := range tree {
			var number planning.TaskNumber
			if node.ParentID == nil {
				seq, err := store.NextCounter(ctx, q, "product:"+it.ProductID+":task")
				if err != nil {
					return err
				}
				number, err = planning.FormatTaskNumber(p.Key, int(seq))
				if err != nil {
					return MapError(err)
				}
			} else {
				parentNum := planning.TaskNumber(numbers[*node.ParentID])
				seq, err := store.NextCounter(ctx, q, "task:"+*node.ParentID+":child")
				if err != nil {
					return err
				}
				_, seqs, err := parentNum.Parse()
				if err != nil {
					return MapError(err)
				}
				number, err = planning.FormatTaskNumber(p.Key, append(seqs, int(seq))...)
				if err != nil {
					return MapError(err)
				}
			}
			dom, err := s.draftDomainOf(ctx, q, node)
			if err != nil {
				return err
			}
			if err := dom.Promote(number); err != nil {
				return MapError(err)
			}

			wf, err := store.WorkflowByID(ctx, q, node.WorkflowID)
			if err != nil {
				return wrapNotFound(err, "任务流模板不存在")
			}
			if wf.Scope != workitem.ScopeTask {
				return Invalid("模板 %s 不是 task 作用域", node.WorkflowID)
			}
			if wf.Status == "archived" {
				return Invalid("模板 %s 已归档，无法转正；请先调整任务模板", node.WorkflowID)
			}
			def, err := workflow.ParseJSON(wf.Definition)
			if err != nil {
				return MapError(err)
			}
			inst, err := workflow.NewInstance(def, now)
			if err != nil {
				return MapError(err)
			}
			instID := s.newID("wfi")
			if err := store.InsertInstance(ctx, q, store.InstanceRow{
				ID: instID, WorkflowID: def.ID, WorkflowVersion: def.Version,
				WorkItemType: workitem.ScopeTask, WorkItemID: node.ID,
				DefinitionJSON: wf.Definition,
			}, inst); err != nil {
				return err
			}
			if err := store.SetTaskInstance(ctx, q, node.ID, instID); err != nil {
				return err
			}
			if err := store.PromoteTask(ctx, q, node.ID, string(number)); err != nil {
				return err
			}
			if node.AssigneeID != "" {
				if err := store.InsertOutbox(ctx, q, "task.assigned", "task", node.ID,
					map[string]any{"assignee": node.AssigneeID, "number": string(number)}); err != nil {
					return err
				}
			}
			if err := audit(ctx, q, actor, "task.promote", "task", node.ID,
				map[string]any{"number": string(number), "kind": string(node.Kind)}); err != nil {
				return err
			}
			numbers[node.ID] = string(number)
			processActions = append(processActions, taskCreateProcessAction(actor, node.ID, string(number), node.Title))

			v := TaskView{
				ID: node.ID, ProductID: node.ProductID, IterationID: node.IterationID,
				Number: string(number), Title: node.Title, Description: node.Description,
				Kind: string(node.Kind), AssigneeID: node.AssigneeID, Priority: string(node.Priority),
				Status: string(planning.TaskOpen), WorkflowID: node.WorkflowID,
				IterationNodeID: node.IterationNodeID,
				StartsOn:        taskDateString(node.StartsOn), EndsOn: taskDateString(node.EndsOn),
			}
			if node.ParentID != nil {
				v.ParentID = *node.ParentID
			}
			out = append(out, v)
		}
		return nil
	})
	if err == nil {
		// 流程记录：转正即建票（与正式创建同源）。
		s.recordProcess(processActions...)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// collectDraftTree 深度优先收集整棵草稿树（父先于子；草稿子树下不允许混入正式任务）。
func (s *Service) collectDraftTree(ctx context.Context, q store.Querier, root store.TaskRow) ([]store.TaskRow, error) {
	out := []store.TaskRow{root}
	children, err := store.ListChildren(ctx, q, root.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range children {
		if !c.IsDraft {
			return nil, Invalid("草稿任务「%s」下混有正式子任务 %s，数据异常", root.Title, c.Number)
		}
		sub, err := s.collectDraftTree(ctx, q, c)
		if err != nil {
			return nil, err
		}
		out = append(out, sub...)
	}
	return out, nil
}

// TaskCancelRequestView 中止请求投影（任务详情透出，供审批人裁决与发起人跟进）。
type TaskCancelRequestView struct {
	ID          string `json:"id"`
	TaskID      string `json:"taskId"`
	Reason      string `json:"reason"`
	RequestedBy string `json:"requestedBy"`
	Status      string `json:"status"` // pending / approved / rejected
	DecidedBy   string `json:"decidedBy,omitempty"`
	Comment     string `json:"comment,omitempty"`
	DecidedAt   string `json:"decidedAt,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

func cancelRequestViewOf(r store.TaskCancelRequestRow) TaskCancelRequestView {
	v := TaskCancelRequestView{
		ID: r.ID, TaskID: r.TaskID, Reason: r.Reason,
		RequestedBy: r.RequestedBy, Status: r.Status, Comment: r.Comment,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
	}
	if r.DecidedBy != "" {
		v.DecidedBy = r.DecidedBy
	}
	if r.DecidedAt != nil {
		v.DecidedAt = r.DecidedAt.UTC().Format(time.RFC3339)
	}
	return v
}

// RequestTaskCancel 发起中止请求：任务负责人 / owner / pm / admin；理由必填。
// 同一任务同时至多一条待审批请求（409 CANCEL_REQUEST_PENDING）。
func (s *Service) RequestTaskCancel(ctx context.Context, actor Actor, taskID, reason string) (TaskCancelRequestView, error) {
	if strings.TrimSpace(reason) == "" {
		return TaskCancelRequestView{}, Invalid("中止理由必填（审批与审计留痕依据）")
	}
	var out TaskCancelRequestView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		t, err := store.TaskByID(ctx, q, taskID)
		if err != nil {
			return wrapNotFound(err, "任务不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, t.ProductID)
		if err != nil {
			return err
		}
		if err := s.canWorkTaskIn(ctx, q, actor, mc, t); err != nil {
			return err
		}
		if t.IsDraft {
			return Invalid("草稿任务请直接删除，无需中止")
		}
		instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeTask, taskID)
		if err != nil {
			return wrapNotFound(err, "任务流实例不存在")
		}
		if instRow.CancelledAt != nil {
			return Invalid("任务已中止，无需重复发起")
		}
		if instRow.TerminalNodeID != "" {
			return Invalid("任务已达终态（%s），无需中止",
				taskStatusOf(instRow.TerminalNodeID, instRow.DefinitionJSON, false))
		}
		if _, err := store.PendingCancelRequestByTask(ctx, q, taskID); err == nil {
			return CancelRequestPending("任务 %s 已有待审批的中止请求", t.Number)
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		row := store.TaskCancelRequestRow{
			ID: s.newID("tcr"), TaskID: taskID, Reason: reason, RequestedBy: actor.UserID,
		}
		if err := store.InsertCancelRequest(ctx, q, row); err != nil {
			return err
		}
		if err := store.InsertOutbox(ctx, q, "task.cancel_requested", "task", taskID,
			map[string]any{"reason": reason, "requester": actor.UserID}); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "task.cancel_request", "task", taskID,
			map[string]any{"reason": reason}); err != nil {
			return err
		}
		req, err := store.LatestCancelRequestByTask(ctx, q, taskID)
		if err != nil {
			return err
		}
		out = cancelRequestViewOf(req)
		return nil
	})
	return out, err
}

// TaskCancelReviewInput 中止审批入参。
type TaskCancelReviewInput struct {
	Decision string // approve / reject
	Comment  string // reject 必填
}

// ReviewTaskCancel 审批中止请求：产品 owner / 持 pm 的成员 / admin（不变量 8：
// 发起人本人持审批资格时可自审留痕）。approve 经引擎 Cancel 置位实例级中止
// （红线 1：状态只能经引擎修改），任务状态投影为 cancelled；reject 必填理由。
func (s *Service) ReviewTaskCancel(ctx context.Context, actor Actor, taskID string, in TaskCancelReviewInput) (TaskCancelRequestView, error) {
	if in.Decision != "approve" && in.Decision != "reject" {
		return TaskCancelRequestView{}, Invalid("决策须为 approve 或 reject")
	}
	if in.Decision == "reject" && strings.TrimSpace(in.Comment) == "" {
		return TaskCancelRequestView{}, Invalid("驳回必须填写理由")
	}
	var out TaskCancelRequestView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		t, err := store.TaskByID(ctx, q, taskID)
		if err != nil {
			return wrapNotFound(err, "任务不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, t.ProductID)
		if err != nil {
			return err
		}
		if err := canReviewCancel(mc, actor); err != nil {
			return err
		}
		// 迭代跟踪者（访客只读）不可审批中止请求；任务级订阅者不影响审批资格。
		if watcher, werr := s.isIterationWatcher(ctx, q, actor, t.IterationID); werr != nil {
			return werr
		} else if watcher {
			return RoleRequiredFor(actor, "非迭代跟踪者（产品 owner / pm / admin）",
				"迭代跟踪者（访客）只读，不可审批中止请求")
		}
		req, err := store.PendingCancelRequestByTask(ctx, q, taskID)
		if err != nil {
			return wrapNotFound(err, "没有待审批的中止请求")
		}
		now := s.Now()
		if in.Decision == "approve" {
			instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeTask, taskID)
			if err != nil {
				return wrapNotFound(err, "任务流实例不存在")
			}
			if instRow.CancelledAt != nil {
				return Invalid("任务已中止，请求失效")
			}
			if instRow.TerminalNodeID != "" {
				return Invalid("任务已达终态，中止请求失效；请驳回该请求")
			}
			states, err := store.ListNodeStates(ctx, q, instRow.ID)
			if err != nil {
				return err
			}
			inst, err := store.RowsToInstance(instRow, states)
			if err != nil {
				return MapError(err)
			}
			if err := inst.Cancel(now); err != nil {
				return MapError(err)
			}
			if err := store.SetInstanceCancelled(ctx, q, instRow.ID, inst.CancelledAt); err != nil {
				return err
			}
			if err := store.DecideCancelRequest(ctx, q, req.ID, "approved", actor.UserID, in.Comment, now); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return stateConflict() // 并发：请求已被其他审批人处理
				}
				return err
			}
			if err := store.InsertOutbox(ctx, q, "task.cancelled", "task", taskID,
				map[string]any{"reason": req.Reason}); err != nil {
				return err
			}
			if err := audit(ctx, q, actor, "task.cancel", "task", taskID,
				map[string]any{"requestId": req.ID, "reason": req.Reason, "comment": in.Comment}); err != nil {
				return err
			}
		} else {
			if err := store.DecideCancelRequest(ctx, q, req.ID, "rejected", actor.UserID, in.Comment, now); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return stateConflict() // 并发：请求已被其他审批人处理
				}
				return err
			}
			if err := store.InsertOutbox(ctx, q, "task.cancel_rejected", "task", taskID,
				map[string]any{"comment": in.Comment}); err != nil {
				return err
			}
			if err := audit(ctx, q, actor, "task.cancel_rejected", "task", taskID,
				map[string]any{"requestId": req.ID, "comment": in.Comment}); err != nil {
				return err
			}
		}
		decided, err := store.LatestCancelRequestByTask(ctx, q, taskID)
		if err != nil {
			return err
		}
		out = cancelRequestViewOf(decided)
		return nil
	})
	return out, err
}

// canReviewCancel 中止审批资格：产品 owner / 持 pm 的成员 / admin。
func canReviewCancel(mc memberContext, actor Actor) error {
	if mc.IsAdmin {
		return nil
	}
	if mc.Role == product.MemberOwner {
		return nil
	}
	if mc.Role == product.MemberMember && actor.Roles.HasAny(identity.RolePM) {
		return nil
	}
	return RoleRequiredFor(actor, "产品 owner、pm 或 admin", "中止审批需要产品 owner、pm 或 admin")
}
