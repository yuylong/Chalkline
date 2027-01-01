package app

// workflowsvc.go：工作流模板管理与实例操作用例（docs/modules/workflow.md）。
// 引擎判定已在 M0 交付且不改；本文件做「加载 → 引擎 → 写回」的持久化编排：
// 事务、乐观锁、审计、outbox 事件、材料替换重置审批、迭代状态投影。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
	"gopkg.in/yaml.v3"
)

// ---- 模板管理 ----

// WorkflowView 是模板视图。
type WorkflowView struct {
	ID         string `json:"id"`
	Scope      string `json:"scope"`
	Name       string `json:"name"`
	Version    int    `json:"version"`
	Status     string `json:"status"`
	Definition string `json:"definition,omitempty"` // JSON 文本（详情用）
}

func viewWorkflow(w store.WorkflowRow, withDef bool) WorkflowView {
	v := WorkflowView{ID: w.ID, Scope: string(w.Scope), Name: w.Name, Version: w.Version, Status: w.Status}
	if withDef {
		v.Definition = string(w.Definition)
	}
	return v
}

// ListWorkflows 模板列表（登录即可读，含内置）。
func (s *Service) ListWorkflows(ctx context.Context, _ Actor, scope *workitem.Scope) ([]WorkflowView, error) {
	rows, err := store.ListWorkflows(ctx, s.DB.Q(), scope)
	if err != nil {
		return nil, err
	}
	out := make([]WorkflowView, 0, len(rows))
	for _, w := range rows {
		out = append(out, viewWorkflow(w, false))
	}
	return out, nil
}

// GetWorkflow 模板详情。
func (s *Service) GetWorkflow(ctx context.Context, _ Actor, id string) (WorkflowView, error) {
	w, err := store.WorkflowByID(ctx, s.DB.Q(), id)
	if err != nil {
		return WorkflowView{}, wrapNotFound(err, "模板不存在")
	}
	return viewWorkflow(w, true), nil
}

// parseTemplateYAML 解析模板草稿：补默认版本，按材料类型注册表校验门禁类型。
func parseTemplateYAML(data []byte, cat workitem.KindCatalog) (workflow.Definition, error) {
	var def workflow.Definition
	if err := yaml.Unmarshal(data, &def); err != nil {
		return def, Invalid("YAML 解析失败: %v", err)
	}
	if def.Version == 0 {
		def.Version = 1
	}
	def.Normalize()
	if err := def.ValidateWith(cat); err != nil {
		return def, Invalid("%s", err.Error())
	}
	return def, nil
}

// CreateWorkflow 新建模板（pm / admin）；模板创建即 active，可直接被产品引用。
func (s *Service) CreateWorkflow(ctx context.Context, actor Actor, yamlText string) (WorkflowView, error) {
	if err := requirePM(actor, "管理工作流模板"); err != nil {
		return WorkflowView{}, err
	}
	cat, err := s.kindCatalog(ctx, s.DB.Q())
	if err != nil {
		return WorkflowView{}, err
	}
	def, err := parseTemplateYAML([]byte(yamlText), cat)
	if err != nil {
		return WorkflowView{}, err
	}
	if def.ID == "" {
		def.ID = s.newID("wf")
	}
	err = s.DB.WithTx(ctx, func(q store.Querier) error {
		if err := store.InsertWorkflow(ctx, q, def, "active"); err != nil {
			if store.IsDuplicate(err) {
				return Invalid("模板 id 或 (scope,name,version) 已存在")
			}
			return err
		}
		return audit(ctx, q, actor, "workflow.create", "workflow", def.ID,
			map[string]any{"scope": string(def.Scope), "name": def.Name})
	})
	if err != nil {
		return WorkflowView{}, err
	}
	return WorkflowView{ID: def.ID, Scope: string(def.Scope), Name: def.Name, Version: def.Version, Status: "active"}, nil
}

// UpdateWorkflow 改模板即升版本（运行中实例不受影响）；pm / admin。
func (s *Service) UpdateWorkflow(ctx context.Context, actor Actor, id, yamlText string) (WorkflowView, error) {
	if err := requirePM(actor, "管理工作流模板"); err != nil {
		return WorkflowView{}, err
	}
	cat, err := s.kindCatalog(ctx, s.DB.Q())
	if err != nil {
		return WorkflowView{}, err
	}
	def, err := parseTemplateYAML([]byte(yamlText), cat)
	if err != nil {
		return WorkflowView{}, err
	}
	var out WorkflowView
	err = s.DB.WithTx(ctx, func(q store.Querier) error {
		row, err := store.WorkflowByID(ctx, q, id)
		if err != nil {
			return wrapNotFound(err, "模板不存在")
		}
		def.ID = id // id 不可改；scope 亦沿用原值防错挂
		def.Scope = row.Scope
		version, err := store.BumpWorkflowVersion(ctx, q, id, row.Version, def)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return stateConflict()
			}
			return err
		}
		def.Version = version
		if err := audit(ctx, q, actor, "workflow.update", "workflow", id,
			map[string]any{"version": version}); err != nil {
			return err
		}
		out = WorkflowView{ID: id, Scope: string(def.Scope), Name: def.Name, Version: version, Status: row.Status}
		return nil
	})
	return out, err
}

// ArchiveWorkflow 软删模板；pm / admin。
// 归档受产品默认模板引用保护：模板没有产品维度，一旦归档，仍指向它的产品就无法新建迭代 / 任务。
func (s *Service) ArchiveWorkflow(ctx context.Context, actor Actor, id string) error {
	if err := requirePM(actor, "管理工作流模板"); err != nil {
		return err
	}
	return s.DB.WithTx(ctx, func(q store.Querier) error {
		if _, err := store.WorkflowByID(ctx, q, id); err != nil {
			return wrapNotFound(err, "模板不存在")
		}
		refs, err := store.ProductsUsingWorkflow(ctx, q, id)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			names := make([]string, 0, len(refs))
			for _, r := range refs {
				names = append(names, fmt.Sprintf("%s %s（%s）", r.ProductKey, r.ProductName, workflowUsageLabel(r.Usage)))
			}
			return WorkflowInUse(names)
		}
		if err := store.ArchiveWorkflow(ctx, q, id); err != nil {
			return wrapNotFound(err, "模板不存在")
		}
		return audit(ctx, q, actor, "workflow.archive", "workflow", id, nil)
	})
}

// workflowUsageLabel 把引用用途转成可读文案（错误消息与详情展示共用）。
func workflowUsageLabel(usage string) string {
	switch usage {
	case "iteration_default":
		return "迭代默认模板"
	case "task_default":
		return "任务默认模板"
	}
	if kind, ok := strings.CutPrefix(usage, "task_kind_default:"); ok {
		return kind + " 默认任务流"
	}
	return usage
}

// ---- 模板导入导出（M3 规模化：跨实例迁移与备份）----

// WorkflowExport 是模板导出产物：YAML 文本（与创建/更新入参同构，可直接再导入）。
type WorkflowExport struct {
	ID      string `json:"id"`
	Scope   string `json:"scope"`
	Name    string `json:"name"`
	Version int    `json:"version"`
	YAML    string `json:"yaml"`
}

// ExportWorkflow 导出模板为 YAML（登录即可读；导出是读操作，不写审计）。
func (s *Service) ExportWorkflow(ctx context.Context, _ Actor, id string) (WorkflowExport, error) {
	w, err := store.WorkflowByID(ctx, s.DB.Q(), id)
	if err != nil {
		return WorkflowExport{}, wrapNotFound(err, "模板不存在")
	}
	def, err := workflow.ParseJSON(w.Definition)
	if err != nil {
		return WorkflowExport{}, MapError(err)
	}
	body, err := yaml.Marshal(def)
	if err != nil {
		return WorkflowExport{}, Invalid("模板序列化失败: %v", err)
	}
	return WorkflowExport{
		ID: w.ID, Scope: string(w.Scope), Name: w.Name, Version: w.Version,
		YAML: string(body),
	}, nil
}

// ImportWorkflow 导入模板（pm / admin）：YAML 校验通过即入库。
// 冲突策略：id 已占用或为空 → 分配新 id；(scope,name,version) 撞名 → 升到该名最大版本 + 1。
// 返回视图中的 id 即导入后的实际 id，originalId 记录在审计里。
func (s *Service) ImportWorkflow(ctx context.Context, actor Actor, yamlText string) (WorkflowView, error) {
	if !actor.Roles.HasAny(identity.RolePM) {
		return WorkflowView{}, RoleRequiredFor(actor, "pm 或 admin", "需要 pm 或 admin 角色")
	}
	cat, err := s.kindCatalog(ctx, s.DB.Q())
	if err != nil {
		return WorkflowView{}, err
	}
	def, err := parseTemplateYAML([]byte(yamlText), cat)
	if err != nil {
		return WorkflowView{}, err
	}
	originalID := def.ID
	var out WorkflowView
	err = s.DB.WithTx(ctx, func(q store.Querier) error {
		if def.ID == "" {
			def.ID = s.newID("wf")
		} else if exists, err := store.WorkflowExists(ctx, q, def.ID); err != nil {
			return err
		} else if exists {
			def.ID = s.newID("wf")
		}
		if max, err := store.MaxWorkflowVersion(ctx, q, string(def.Scope), def.Name); err != nil {
			return err
		} else if def.Version <= max {
			def.Version = max + 1
		}
		if err := store.InsertWorkflow(ctx, q, def, "active"); err != nil {
			if store.IsDuplicate(err) {
				return Invalid("模板 id 或 (scope,name,version) 已存在")
			}
			return err
		}
		if err := audit(ctx, q, actor, "workflow.import", "workflow", def.ID,
			map[string]any{"original_id": originalID, "scope": string(def.Scope),
				"name": def.Name, "version": def.Version}); err != nil {
			return err
		}
		out = WorkflowView{ID: def.ID, Scope: string(def.Scope), Name: def.Name,
			Version: def.Version, Status: "active"}
		return nil
	})
	return out, err
}

// resolveVersion expectedVersion ≤ 0 时取加载时点的当前版本（REST/MCP 可省略版本参数）。
func resolveVersion(li loadedInstance, nodeID string, expectedVersion int64) int64 {
	if expectedVersion > 0 {
		return expectedVersion
	}
	if st, err := li.Inst.State(nodeID); err == nil {
		return st.Version
	}
	return expectedVersion
}

// ---- 实例操作 ----

// loadedInstance 是一次操作加载的全部运行态。
type loadedInstance struct {
	Row    store.InstanceRow
	Inst   *workflow.Instance
	Inputs map[string]workflow.NodeInput
}

// loadInstance 加载实例与逐节点输入（审批 + 材料）。
func (s *Service) loadInstance(ctx context.Context, q store.Querier, wtype workitem.Scope, workItemID string) (loadedInstance, error) {
	var li loadedInstance
	row, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return li, wrapNotFound(err, "工作项不存在或不可见")
	}
	li.Row = row
	states, err := store.ListNodeStates(ctx, q, row.ID)
	if err != nil {
		return li, err
	}
	inst, err := store.RowsToInstance(row, states)
	if err != nil {
		return li, err
	}
	li.Inst = inst
	approvals, err := store.ListApprovals(ctx, q, row.ID)
	if err != nil {
		return li, err
	}
	artifacts, err := store.ListArtifacts(ctx, q, row.ID)
	if err != nil {
		return li, err
	}
	refs := make([]workitem.ArtifactRef, 0, len(artifacts))
	for _, a := range artifacts {
		refs = append(refs, a.Ref)
	}
	li.Inputs = store.RowsToInputs(approvals, refs)
	return li, nil
}

// NodeOpResult 是节点操作的统一产物。
type NodeOpResult struct {
	Node     NodeStateView   `json:"node"`
	Gate     *GateResultView `json:"gate,omitempty"`
	Instance InstanceView    `json:"instance"`
	// ApprovalsReset 报告本次写材料是否真正作废了该节点既有审批（节点级）；
	// ResetScope 在作废时为 "node"，未作废时为空。供 Agent 判断是否清空了已收集的审批。
	ApprovalsReset bool   `json:"approvalsReset"`
	ResetScope     string `json:"resetScope,omitempty"`
}

// GateResultView 是门禁裁决视图（GATE_BLOCKED 细节与评审人列表）。
type GateResultView struct {
	Passed           bool     `json:"passed"`
	Approvals        int      `json:"approvals"`
	ApprovalsNeeded  int      `json:"approvalsNeeded"`
	PendingRejects   []string `json:"pendingRejects,omitempty"`
	MissingArtifacts []string `json:"missingArtifacts,omitempty"`
	ChildrenBlocked  bool     `json:"childrenBlocked,omitempty"`
	IterationBlocked bool     `json:"iterationBlocked,omitempty"`
	// AssignedTasksBlocked / AssignedTasksOpen：归属该节点的任务未全部终结（不变量 26）。
	AssignedTasksBlocked bool     `json:"assignedTasksBlocked,omitempty"`
	AssignedTasksOpen    int      `json:"assignedTasksOpen,omitempty"`
	EligibleReviewers    []string `json:"eligibleReviewers,omitempty"`
	// PendingRejectDetails 与 PendingRejects 同序，携带驳回理由与时间。
	PendingRejectDetails []RejectDetailView `json:"pendingRejectDetails,omitempty"`
}

// RejectDetailView 是未决驳回明细视图。
type RejectDetailView struct {
	ReviewerID string `json:"reviewerId"`
	Comment    string `json:"comment,omitempty"`
	At         string `json:"at,omitempty"`
}

// StartStep 开始当前可执行节点（任务负责人 / owner / pm / admin；迭代为成员+pm 或 owner/admin）。
func (s *Service) StartStep(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, expectedVersion int64) (NodeOpResult, error) {
	var (
		out      NodeOpResult
		nodeName string
		version  int64
	)
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		if _, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID); err != nil {
			return err
		}
		li, err := s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		nodeName = nodeNameOf(li.Inst, nodeID)
		now := s.Now()
		if err := li.Inst.Start(nodeID, resolveVersion(li, nodeID, expectedVersion), now); err != nil {
			return MapError(err)
		}
		if st, serr := li.Inst.State(nodeID); serr == nil {
			version = st.Version
		}
		if err := store.SaveNodeStates(ctx, q, li.Row.ID, li.Inst); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "workflow.start_step", string(wtype), workItemID,
			map[string]any{"node": nodeID}); err != nil {
			return err
		}
		// 事件：节点开始（ready → in_progress），邮件通知工作项相关成员推进情况。
		if err := store.InsertOutbox(ctx, q, "node.started", string(wtype), workItemID,
			map[string]any{"node": nodeID, "starter": actor.UserID}); err != nil {
			return err
		}
		if err := s.syncIterationStatus(ctx, q, wtype, workItemID, li.Inst); err != nil {
			return err
		}
		return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
	})
	if err == nil {
		s.recordProcess(startProcessAction(actor, wtype, workItemID, nodeID, nodeName, version))
	}
	return out, err
}

// ArtifactSummaryMaxRunes 是材料摘要的字数上限（纯文本；控制台列表做三行预览）。
const ArtifactSummaryMaxRunes = 300

// normalizeArtifactSummary 去掉首尾空白并校验字数上限。
// 摘要只是展示用的元数据，不进正文、不参与换版与门禁判定。
func normalizeArtifactSummary(summary string) (string, error) {
	summary = strings.TrimSpace(summary)
	if utf8.RuneCountInString(summary) > ArtifactSummaryMaxRunes {
		return "", Invalid("材料摘要最多 %d 字", ArtifactSummaryMaxRunes)
	}
	return summary, nil
}

// ArtifactInput 是材料引用入参（provider+url/externalId 或 inline content）。
type ArtifactInput struct {
	Kind       string `json:"kind"`
	Provider   string `json:"provider"`
	URL        string `json:"url,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"` // 纯文本摘要（可选，字数上限见 ArtifactSummaryMaxRunes）
	Content    string `json:"content,omitempty"` // 仅 inline
}

func (in ArtifactInput) toRef(nodeID, submittedBy string, cat workitem.KindCatalog) (workitem.ArtifactRef, error) {
	summary, err := normalizeArtifactSummary(in.Summary)
	if err != nil {
		return workitem.ArtifactRef{}, err
	}
	ref := workitem.ArtifactRef{
		Kind: workitem.ArtifactKind(in.Kind), Provider: workitem.ArtifactProvider(in.Provider),
		URL: in.URL, ExternalID: in.ExternalID, Title: in.Title, Summary: summary,
		Content: in.Content, NodeID: nodeID, SubmittedBy: submittedBy,
	}
	if err := ref.ValidateRefWith(cat); err != nil {
		return ref, InvalidArtifactRef(err)
	}
	return ref, nil
}

// resolveNodeRound 解析节点当前的评审轮次（仅单份类型材料使用；台账型 round_no 恒 0）：
//   - 当前轮次未关闭（有当前单份材料或无材料门禁正在评审）→ 复用该轮（同一轮内多次提交/补挂共享轮次）；
//   - 无开放轮次（新节点或上一轮已驳回封存）→ 开启下一轮（新 submission_id + 递增 round_no）。
func (s *Service) resolveNodeRound(ctx context.Context, q store.Querier, instanceID, nodeID string) (string, int, error) {
	roundNo, subID, err := store.ActiveNodeRound(ctx, q, instanceID, nodeID)
	if err != nil {
		return "", 0, err
	}
	if roundNo > 0 {
		return subID, roundNo, nil
	}
	roundNo, err = store.NextMaterialRound(ctx, q, instanceID, nodeID)
	if err != nil {
		return "", 0, err
	}
	return s.newID("sub"), roundNo, nil
}

// SubmitStep 提交节点，携带材料与说明；重复提交同节点返回当前状态（幂等，mcp.md 约定）。
// generateSummary 为 true 时，对未带摘要的 inline 材料用平台 BYOK 模型生成摘要
// （模型未配置或生成失败不阻断提交，降级为无摘要——AI 不可用不该让人提交不了材料）。
func (s *Service) SubmitStep(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string,
	expectedVersion int64, artifacts []ArtifactInput, note string, generateSummary bool) (NodeOpResult, error) {
	if generateSummary {
		artifacts = s.applyGeneratedSummaries(ctx, actor, wtype, workItemID, nodeID, artifacts)
	}
	var (
		out          NodeOpResult
		toDistribute []artifactToDistribute
		nodeName     string
		stateVersion int64
		stateStatus  workitem.NodeStatus
	)
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		mc, assignee, err := s.stepPermission(ctx, q, actor, wtype, workItemID)
		if err != nil {
			return err
		}
		_ = mc
		_ = assignee

		li, err := s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		nodeName = nodeNameOf(li.Inst, nodeID)

		// 材料引用校验（不变量 14：provider 与 kind 匹配 + 外部校验器复核）。
		// 类型目录从注册表加载：自定义类型与内置类型走同一套校验。
		cat, err := s.kindCatalog(ctx, q)
		if err != nil {
			return err
		}
		before := readySet(li.Inst) // 推进前快照：用于 node.ready 事件 diff
		inRefs := make([]workitem.ArtifactRef, 0, len(artifacts))
		snapshots := make([]json.RawMessage, 0, len(artifacts))
		for _, a := range artifacts {
			ref, err := a.toRef(nodeID, actor.UserID, cat)
			if err != nil {
				return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat, a.Kind, a.Provider, err)
			}
			ref, snap, err := s.gateRef(ctx, ref)
			if err != nil {
				return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat,
					string(ref.Kind), string(ref.Provider), err)
			}
			inRefs = append(inRefs, ref)
			snapshots = append(snapshots, snap)
		}

		// 不变量 22：材料来源必须与迭代绑定的 provider 一致（未配置绑定的历史迭代不受影响）。
		if err := s.checkArtifactBindings(ctx, q, wtype, workItemID, inRefs, cat); err != nil {
			return err
		}

		// 材料集合合并：单份类型替换、台账型追加；只有单份类型被实质替换才作废审批。
		existing := li.Inputs[nodeID].Artifacts
		if stNow, serr := li.Inst.State(nodeID); serr == nil && stNow.Status.CanSubmit() {
			if err := ensureIncomingArtifactsModifiable(mc, actor, stNow.Status,
				li.Inputs[nodeID].Decisions, existing, inRefs, cat); err != nil {
				return err
			}
		}
		effective, persist, replaced := mergeNodeArtifacts(existing, inRefs, cat)
		approvalsBefore := len(li.Inputs[nodeID].Decisions)

		in := li.Inputs[nodeID]
		in.Artifacts = effective
		if wtype == workitem.ScopeTask {
			open, err := store.CountUnfinishedChildren(ctx, q, workItemID)
			if err != nil {
				return err
			}
			in.ChildrenDone = open == 0
		}
		if wtype == workitem.ScopeIteration {
			open, err := store.CountUnfinishedTasksInIteration(ctx, q, workItemID)
			if err != nil {
				return err
			}
			in.IterationTasksDone = open == 0
			assigned, err := store.CountUnfinishedTasksAssignedToNode(ctx, q, workItemID, nodeID)
			if err != nil {
				return err
			}
			in.AssignedTasksOpen = int(assigned)
		}

		now := s.Now()
		if err := li.Inst.Submit(nodeID, resolveVersion(li, nodeID, expectedVersion), in, now); err != nil {
			// 幂等：awaiting_review 重复提交返回当前状态而非报错（mcp.md）。
			if errors.Is(err, workflow.ErrInvalidTransition) {
				if st, serr := li.Inst.State(nodeID); serr == nil && st.Status == workitem.StatusAwaitingReview {
					return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
				}
			}
			return s.enrichGateError(ctx, q, wtype, workItemID, li, nodeID, MapError(err))
		}
		out.ApprovalsReset, out.ResetScope = approvalResetOutcome(replaced, approvalsBefore)

		// 材料落库（单份类型同轮改写覆盖；台账型追加，不动既有条目与审批）。
		// 轮次按评审驳回封存划分：单份文档在同一轮内只有改写（覆盖同类型旧文档）；
		// 台账型不参与轮次（submission_id 空 / round_no 恒 0），单独作为台账列表维护。
		// 同一类型落库成功即清掉本人草稿：草稿的使命到此结束，不影响他人的草稿。
		needsRound := false
		for _, i := range persist {
			if !cat.Multi(inRefs[i].Kind) {
				needsRound = true
				break
			}
		}
		var submissionID string
		var roundNo int
		if needsRound {
			submissionID, roundNo, err = s.resolveNodeRound(ctx, q, li.Row.ID, nodeID)
			if err != nil {
				return err
			}
		}
		addedArtifacts := make([]map[string]any, 0, len(persist))
		for _, i := range persist {
			ref := inRefs[i]
			row := store.ArtifactRow{ID: s.newID("art"), InstanceID: li.Row.ID, Ref: summarizeRef(ref),
				Snapshot: snapshots[i]}
			if cat.Multi(ref.Kind) {
				// 台账型：不参与轮次，round_no 恒 0。
				entryNo, err := store.AppendArtifact(ctx, q, row)
				if err != nil {
					return err
				}
				row.EntryNo = entryNo
			} else {
				row.SubmissionID, row.RoundNo = submissionID, roundNo
				if err := store.ReplaceArtifact(ctx, q, row, replaced); err != nil {
					return err
				}
			}
			if err := store.DeleteArtifactDraft(ctx, q, li.Row.ID, nodeID, string(ref.Kind), actor.UserID); err != nil {
				return err
			}
			if artifactAdded(existing, ref, cat) {
				addedArtifacts = append(addedArtifacts, artifactAddedPayload(row.ID, ref))
			}
			toDistribute = append(toDistribute, artifactToDistribute{ID: row.ID, InstanceID: row.InstanceID,
				Ref: ref, NodeName: nodeName, EntryNo: row.EntryNo})
		}

		if err := store.SaveNodeStates(ctx, q, li.Row.ID, li.Inst); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "workflow.submit_step", string(wtype), workItemID,
			map[string]any{"node": nodeID, "note": note, "artifacts": len(inRefs)}); err != nil {
			return err
		}

		// 事件：passed → node.passed；awaiting → gate.pending；新就绪节点 → node.ready。
		st, _ := li.Inst.State(nodeID)
		stateVersion, stateStatus = st.Version, st.Status
		switch st.Status {
		case workitem.StatusPassed:
			if err := store.InsertOutbox(ctx, q, "node.passed", string(wtype), workItemID,
				map[string]any{"node": nodeID}); err != nil {
				return err
			}
		case workitem.StatusAwaitingReview:
			if err := store.InsertOutbox(ctx, q, "gate.pending", string(wtype), workItemID,
				map[string]any{"node": nodeID}); err != nil {
				return err
			}
		}
		// 提交携带新材料（新增或实质修改）时另发材料事件，邮件通知节点相关人员。
		if len(addedArtifacts) > 0 {
			if err := store.InsertOutbox(ctx, q, "artifact.added", string(wtype), workItemID,
				map[string]any{"node": nodeID, "actor": actor.UserID, "artifacts": addedArtifacts}); err != nil {
				return err
			}
		}
		if err := emitReadyEvents(ctx, q, wtype, workItemID, before, li.Inst); err != nil {
			return err
		}
		if err := s.syncIterationStatus(ctx, q, wtype, workItemID, li.Inst); err != nil {
			return err
		}
		return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
	})
	if err == nil && stateVersion > 0 {
		s.dispatchArtifacts(wtype, workItemID, toDistribute)
		s.recordProcess(submitProcessAction(actor, wtype, workItemID, nodeID, nodeName,
			stateVersion, len(toDistribute), stateStatus, note))
	}
	return out, err
}

// AttachArtifact 单独挂接材料：提交前补充或 awaiting_review 期间补挂；
// 替换已进入评审的材料会作废该节点既有审批（workflow.md「材料变更」）。
func (s *Service) AttachArtifact(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string, in ArtifactInput) (NodeOpResult, error) {
	var (
		out          NodeOpResult
		toDistribute []artifactToDistribute
		nodeName     string
		attached     workitem.ArtifactRef
	)
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		mc, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID)
		if err != nil {
			return err
		}
		li, err := s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		cat, err := s.kindCatalog(ctx, q)
		if err != nil {
			return err
		}
		st, err := li.Inst.State(nodeID)
		if err != nil {
			return MapError(err)
		}
		if !st.Status.Actionable() {
			return MapError(workflow.ErrInvalidTransition)
		}

		ref, err := in.toRef(nodeID, actor.UserID, cat)
		if err != nil {
			return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat, in.Kind, in.Provider, err)
		}
		if err := s.checkArtifactBindings(ctx, q, wtype, workItemID, []workitem.ArtifactRef{ref}, cat); err != nil {
			return err
		}
		ref, snap, err := s.gateRef(ctx, ref)
		if err != nil {
			return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat,
				string(ref.Kind), string(ref.Provider), err)
		}
		nodeName = nodeNameOf(li.Inst, nodeID)
		attached = ref
		existing := li.Inputs[nodeID].Artifacts
		if cat.Multi(ref.Kind) && artifactListContains(existing, ref) {
			// 台账型（如会议纪要）：完全相同的条目视为重复提交，幂等返回当前状态。
			li, err = s.loadInstance(ctx, q, wtype, workItemID)
			if err != nil {
				return err
			}
			return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
		}
		var prev *workitem.ArtifactRef
		if !cat.Multi(ref.Kind) {
			for i := range existing {
				if existing[i].Kind == ref.Kind {
					prev = &existing[i]
					break
				}
			}
		}
		if prev != nil && !artifactDiffers(*prev, ref) {
			// 同一份材料重复挂接：不换版、不作废审批；仅摘要变化时原地更新摘要。
			if prev.Summary != ref.Summary {
				rows, err := store.ListArtifacts(ctx, q, li.Row.ID)
				if err != nil {
					return err
				}
				for _, r := range rows {
					if r.Ref.NodeID == nodeID && r.Ref.Kind == ref.Kind {
						if err := store.UpdateArtifactSummary(ctx, q, r.ID, ref.Summary); err != nil {
							return err
						}
						break
					}
				}
			}
			li, err = s.loadInstance(ctx, q, wtype, workItemID)
			if err != nil {
				return err
			}
			return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
		}

		entryNo, replaced := 0, false
		row := store.ArtifactRow{ID: s.newID("art"), InstanceID: li.Row.ID, Ref: summarizeRef(ref),
			Snapshot: snap}
		if cat.Multi(ref.Kind) {
			// 追加条目不改动既有条目，不作废审批；台账型不参与轮次。
			entryNo, err = store.AppendArtifact(ctx, q, row)
			if err != nil {
				return err
			}
			row.EntryNo = entryNo
		} else {
			if prev != nil {
				// 修改既有材料：须在审批记录产生前，且修改人为作者 / 产品 owner / admin。
				if err := ensureArtifactModifiable(mc, actor, st.Status,
					li.Inputs[nodeID].Decisions, prev.SubmittedBy); err != nil {
					return err
				}
				replaced = true
			} else {
				// 新挂一份单份类型材料：评审中补挂沿用「材料变更」语义作废既有审批。
				replaced = st.Status == workitem.StatusAwaitingReview
			}
			submissionID, roundNo, err := s.resolveNodeRound(ctx, q, li.Row.ID, nodeID)
			if err != nil {
				return err
			}
			row.SubmissionID, row.RoundNo = submissionID, roundNo
			if err := store.ReplaceArtifact(ctx, q, row, replaced); err != nil {
				return err
			}
		}
		out.ApprovalsReset, out.ResetScope = approvalResetOutcome(replaced, len(li.Inputs[nodeID].Decisions))
		toDistribute = append(toDistribute, artifactToDistribute{ID: row.ID, InstanceID: row.InstanceID,
			Ref: ref, NodeName: nodeName, EntryNo: entryNo})
		// 补挂成功即清掉本人同类型草稿（草稿是写作台，材料生效后无需保留）。
		if err := store.DeleteArtifactDraft(ctx, q, li.Row.ID, nodeID, string(ref.Kind), actor.UserID); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "workflow.attach_artifact", string(wtype), workItemID,
			map[string]any{"node": nodeID, "kind": in.Kind, "provider": in.Provider,
				"replaced": replaced, "entryNo": entryNo}); err != nil {
			return err
		}
		// 补挂 / 追加材料同样发材料事件（幂等重复提交已在上面提前返回，不会重复发）。
		if err := store.InsertOutbox(ctx, q, "artifact.added", string(wtype), workItemID,
			map[string]any{"node": nodeID, "actor": actor.UserID,
				"artifacts": []map[string]any{artifactAddedPayload(row.ID, ref)}}); err != nil {
			return err
		}
		// 重新加载以反映新材料。
		li, err = s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
	})
	if err == nil && len(toDistribute) > 0 {
		// 幂等重复提交没有新条目：不重复推送，也不重复写流程记录。
		s.dispatchArtifacts(wtype, workItemID, toDistribute)
		s.recordProcess(attachProcessAction(actor, wtype, workItemID, nodeID, nodeName, attached))
	}
	return out, err
}

// canModifyArtifact 材料修改权限：材料作者本人、产品 owner、admin。
// 全局 pm 不在此列（只有同时是产品 owner 或 admin 时才可修改）。
func canModifyArtifact(mc memberContext, actor Actor, submittedBy string) error {
	if mc.IsAdmin || mc.Role == product.MemberOwner {
		return nil
	}
	if mc.Role == product.MemberGuest {
		return RoleRequiredFor(actor, "非 guest 成员（材料作者 / 产品 owner / admin）", "guest 不可修改材料")
	}
	if submittedBy != "" && submittedBy == actor.UserID {
		return nil
	}
	return RoleRequiredFor(actor, "材料作者、产品 owner 或 admin", "只有材料作者、产品 owner 或 admin 可以修改材料")
}

// ensureArtifactModifiable 修改既有材料的统一闸门：节点尚未通过审批且尚无审批记录
// （审批记录一旦产生，材料即锁定），再校验修改人权限。
func ensureArtifactModifiable(mc memberContext, actor Actor, status workitem.NodeStatus,
	decisions []workitem.ReviewDecision, submittedBy string) error {
	if status == workitem.StatusPassed {
		return MapError(fmt.Errorf("%w: 节点已通过审批，材料不可修改", workflow.ErrInvalidTransition))
	}
	if len(decisions) > 0 {
		return MapError(fmt.Errorf("%w: 节点已有审批记录，材料不可修改", workflow.ErrInvalidTransition))
	}
	return canModifyArtifact(mc, actor, submittedBy)
}

// ensureIncomingArtifactsModifiable 校验提交材料中「替换既有单份材料」的条目：
// 实质变更的既有材料必须满足修改条件；新增材料与台账型追加不受影响。
func ensureIncomingArtifactsModifiable(mc memberContext, actor Actor, status workitem.NodeStatus,
	decisions []workitem.ReviewDecision, existing, incoming []workitem.ArtifactRef,
	cat workitem.KindCatalog) error {
	for _, ref := range incoming {
		if cat.Multi(ref.Kind) {
			continue
		}
		for _, e := range existing {
			if e.Kind != ref.Kind {
				continue
			}
			if artifactDiffers(e, ref) {
				if err := ensureArtifactModifiable(mc, actor, status, decisions, e.SubmittedBy); err != nil {
					return err
				}
			}
			break
		}
	}
	return nil
}

// UpdateArtifact 修改一份当前生效的材料（保留原 id / 序号 / 轮次 / 作者）。
// 仅节点未通过审批且尚无审批记录时允许；修改人限材料作者、产品 owner 或 admin。
// 实质变更把旧版归档到 artifact_versions 并重算快照；仅改摘要不换版、不归档。
func (s *Service) UpdateArtifact(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, artifactID string, in ArtifactInput) (NodeOpResult, error) {
	var (
		out          NodeOpResult
		toDistribute []artifactToDistribute
		nodeID       string
		nodeName     string
	)
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		productID, err := s.productOf(ctx, q, wtype, workItemID)
		if err != nil {
			return wrapNotFound(err, "工作项不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, productID)
		if err != nil {
			return err
		}
		li, err := s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		all, err := store.ListArtifacts(ctx, q, li.Row.ID)
		if err != nil {
			return err
		}
		var found *store.ArtifactRow
		for i := range all {
			if all[i].ID == artifactID {
				found = &all[i]
				break
			}
		}
		if found == nil {
			return NotFound("材料不存在")
		}
		nodeID = found.Ref.NodeID
		st, err := li.Inst.State(nodeID)
		if err != nil {
			return MapError(err)
		}
		if li.Inst.Cancelled {
			return MapError(fmt.Errorf("%w: 实例已中止，材料不可修改", workflow.ErrInvalidTransition))
		}
		cat, err := s.kindCatalog(ctx, q)
		if err != nil {
			return err
		}
		if cat.Multi(found.Ref.Kind) {
			// 台账型文档不参与评审轮次，可随时修改（权限仍限材料作者、产品 owner 或 admin）。
			if err := canModifyArtifact(mc, actor, found.Ref.SubmittedBy); err != nil {
				return err
			}
		} else if err := ensureArtifactModifiable(mc, actor, st.Status,
			li.Inputs[nodeID].Decisions, found.Ref.SubmittedBy); err != nil {
			return err
		}
		if in.Kind != "" && in.Kind != string(found.Ref.Kind) {
			return Invalid("材料类型不可修改")
		}
		in.Kind = string(found.Ref.Kind)
		ref, err := in.toRef(nodeID, found.Ref.SubmittedBy, cat)
		if err != nil {
			return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat, in.Kind, in.Provider, err)
		}
		if err := s.checkArtifactBindings(ctx, q, wtype, workItemID,
			[]workitem.ArtifactRef{ref}, cat); err != nil {
			return err
		}
		ref, snap, err := s.gateRef(ctx, ref)
		if err != nil {
			return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat,
				string(ref.Kind), string(ref.Provider), err)
		}
		nodeName = nodeNameOf(li.Inst, nodeID)
		row := *found
		changed := artifactDiffers(found.Ref, ref)
		summaryChanged := found.Ref.Summary != ref.Summary
		switch {
		case changed:
			row.Ref = summarizeRef(ref)
			row.Snapshot = snap
			row.ExternalPath = ""
			if err := store.UpdateArtifactContent(ctx, q, row); err != nil {
				return err
			}
			toDistribute = append(toDistribute, artifactToDistribute{ID: row.ID,
				InstanceID: row.InstanceID, Ref: ref, NodeName: nodeName, EntryNo: row.EntryNo})
		case summaryChanged:
			if err := store.UpdateArtifactSummary(ctx, q, row.ID, ref.Summary); err != nil {
				return err
			}
		}
		if err := audit(ctx, q, actor, "workflow.update_artifact", string(wtype), workItemID,
			map[string]any{"node": nodeID, "artifactId": row.ID, "kind": string(row.Ref.Kind),
				"changed": changed, "summaryChanged": summaryChanged}); err != nil {
			return err
		}
		li, err = s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
	})
	if err == nil && len(toDistribute) > 0 {
		s.dispatchArtifacts(wtype, workItemID, toDistribute)
	}
	return out, err
}

// CopyArtifact 拷贝一份归档材料（如驳回后关闭轮次里的文档）为当前轮次的新材料；
// 仅节点处于 rejected 时允许。拷贝后作者为操作者，可在尚未审批前继续修改。
func (s *Service) CopyArtifact(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, sourceArtifactID string) (NodeOpResult, error) {
	var (
		out          NodeOpResult
		toDistribute []artifactToDistribute
		nodeName     string
	)
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		mc, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID)
		if err != nil {
			return err
		}
		li, err := s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		var source *workitem.ArtifactRef
		current, err := store.ListArtifacts(ctx, q, li.Row.ID)
		if err != nil {
			return err
		}
		for i := range current {
			if current[i].ID == sourceArtifactID {
				ref := current[i].Ref
				source = &ref
				break
			}
		}
		if source == nil {
			versions, err := store.ListArtifactVersions(ctx, q, li.Row.ID)
			if err != nil {
				return err
			}
			for i := range versions {
				if versions[i].ArtifactID == sourceArtifactID || versions[i].ID == sourceArtifactID {
					ref := versions[i].Ref
					source = &ref
					break
				}
			}
		}
		if source == nil {
			return NotFound("材料不存在")
		}
		nodeID := source.NodeID
		st, err := li.Inst.State(nodeID)
		if err != nil {
			return MapError(err)
		}
		if li.Inst.Cancelled {
			return MapError(fmt.Errorf("%w: 实例已中止，不可拷贝材料", workflow.ErrInvalidTransition))
		}
		if st.Status != workitem.StatusRejected {
			return MapError(fmt.Errorf("%w: 节点 %s 状态为 %s，只有被驳回的节点可以拷贝文档",
				workflow.ErrInvalidTransition, nodeID, st.Status))
		}
		cat, err := s.kindCatalog(ctx, q)
		if err != nil {
			return err
		}
		in := ArtifactInput{Kind: string(source.Kind), Provider: string(source.Provider),
			URL: source.URL, ExternalID: source.ExternalID, Title: source.Title,
			Summary: source.Summary, Content: source.Content}
		ref, err := in.toRef(nodeID, actor.UserID, cat)
		if err != nil {
			return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat, in.Kind, in.Provider, err)
		}
		if err := s.checkArtifactBindings(ctx, q, wtype, workItemID,
			[]workitem.ArtifactRef{ref}, cat); err != nil {
			return err
		}
		ref, snap, err := s.gateRef(ctx, ref)
		if err != nil {
			return s.wrapInvalidArtifactRef(ctx, q, wtype, workItemID, cat,
				string(ref.Kind), string(ref.Provider), err)
		}
		nodeName = nodeNameOf(li.Inst, nodeID)
		existing := li.Inputs[nodeID].Artifacts
		var prev *workitem.ArtifactRef
		if !cat.Multi(ref.Kind) {
			for i := range existing {
				if existing[i].Kind == ref.Kind {
					prev = &existing[i]
					break
				}
			}
		}
		if prev != nil {
			if err := ensureArtifactModifiable(mc, actor, st.Status,
				li.Inputs[nodeID].Decisions, prev.SubmittedBy); err != nil {
				return err
			}
		}
		entryNo, replaced := 0, false
		row := store.ArtifactRow{ID: s.newID("art"), InstanceID: li.Row.ID, Ref: summarizeRef(ref),
			Snapshot: snap}
		if cat.Multi(ref.Kind) {
			// 台账型不参与轮次（round_no=0），拷贝后追加一条。
			entryNo, err = store.AppendArtifact(ctx, q, row)
			if err != nil {
				return err
			}
			row.EntryNo = entryNo
		} else {
			submissionID, roundNo, err := s.resolveNodeRound(ctx, q, li.Row.ID, nodeID)
			if err != nil {
				return err
			}
			row.SubmissionID, row.RoundNo = submissionID, roundNo
			replaced = prev != nil
			if err := store.ReplaceArtifact(ctx, q, row, replaced); err != nil {
				return err
			}
		}
		out.ApprovalsReset, out.ResetScope = approvalResetOutcome(replaced, len(li.Inputs[nodeID].Decisions))
		toDistribute = append(toDistribute, artifactToDistribute{ID: row.ID, InstanceID: row.InstanceID,
			Ref: ref, NodeName: nodeName, EntryNo: entryNo})
		if err := store.DeleteArtifactDraft(ctx, q, li.Row.ID, nodeID, string(ref.Kind), actor.UserID); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "workflow.copy_artifact", string(wtype), workItemID,
			map[string]any{"node": nodeID, "source": sourceArtifactID, "artifactId": row.ID,
				"kind": string(ref.Kind), "entryNo": entryNo}); err != nil {
			return err
		}
		// 拷贝文档生成当前轮次的新材料，同样发材料事件。
		if err := store.InsertOutbox(ctx, q, "artifact.added", string(wtype), workItemID,
			map[string]any{"node": nodeID, "actor": actor.UserID,
				"artifacts": []map[string]any{artifactAddedPayload(row.ID, ref)}}); err != nil {
			return err
		}
		li, err = s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		return s.fillNodeOpResult(ctx, q, li, nodeID, &out)
	})
	if err == nil && len(toDistribute) > 0 {
		s.dispatchArtifacts(wtype, workItemID, toDistribute)
	}
	return out, err
}

// artifactDiffers 判定材料是否实质变更（URL/外部ID/标题/内容）。
// 摘要只是展示用元数据，变更摘要不算换版、不作废既有审批。
func artifactDiffers(a, b workitem.ArtifactRef) bool {
	return a.URL != b.URL || a.ExternalID != b.ExternalID ||
		a.Title != b.Title || a.Content != b.Content
}

// gateRef 经外部校验器复核引用并固化快照（M3：材料提交时冻结外部文档版本，
// 评审看到的是提交时点的事实，外部内容后续变化不回写——integrations.md「同步方向」）。
// Validate 失败 → INVALID_ARTIFACT_REF（422，integration.md「材料挂接时」）；
// Snapshot 失败降级为引用自带信息（不变量 15：集成不可用不阻断挂接）。
// 快照内容：外部 provider 记 title/version/status + fetchedAt；inline 记内容 sha256 与长度。
func (s *Service) gateRef(ctx context.Context, ref workitem.ArtifactRef) (workitem.ArtifactRef, json.RawMessage, error) {
	if s.Gate != nil {
		if err := s.Gate.Validate(ctx, ref); err != nil {
			return ref, nil, err
		}
	}
	snap := map[string]any{"fetchedAt": s.Now().UTC().Format(time.RFC3339)}
	if ref.Provider == workitem.ProviderInline {
		sum := sha256.Sum256([]byte(ref.Content))
		snap["sha256"] = hex.EncodeToString(sum[:])
		snap["bytes"] = len(ref.Content)
	} else if s.Gate != nil {
		if meta, err := s.Gate.Snapshot(ctx, ref); err == nil {
			if meta.Title != "" {
				snap["title"] = meta.Title
				if ref.Title == "" {
					ref.Title = meta.Title
				}
			}
			if meta.Version != "" {
				snap["version"] = meta.Version
			}
			if meta.Status != "" {
				snap["status"] = meta.Status
			}
		}
	}
	body, err := json.Marshal(snap)
	if err != nil {
		body = []byte(`{}`)
	}
	return ref, body, nil
}

// readySet 收集当前 ready 节点：节点操作前快照，操作后 diff 出新就绪节点。
func readySet(i *workflow.Instance) map[string]bool {
	out := map[string]bool{}
	for id, st := range i.Nodes {
		if st.Status == workitem.StatusReady {
			out[id] = true
		}
	}
	return out
}

// emitReadyEvents 对新进入 ready 的节点写 node.ready 事件
// （docs/domain/integrations.md「事件与投递」：通知提交人可开始下一步）。
func emitReadyEvents(ctx context.Context, q store.Querier, wtype workitem.Scope, workItemID string, before map[string]bool, i *workflow.Instance) error {
	for id, st := range i.Nodes {
		if st.Status == workitem.StatusReady && !before[id] {
			if err := store.InsertOutbox(ctx, q, "node.ready", string(wtype), workItemID,
				map[string]any{"node": id}); err != nil {
				return err
			}
		}
	}
	return nil
}

// approvalResetOutcome 计算本次材料写入是否真正作废了节点既有审批：replaced 为真且原有
// 审批 > 0 才发生作废；作废范围一律为整节点（当前实现无 kind 粒度）。
func approvalResetOutcome(replaced bool, approvals int) (reset bool, scope string) {
	if replaced && approvals > 0 {
		return true, "node"
	}
	return false, ""
}

// mergeNodeArtifacts 计算本次提交后的生效材料集合：
//   - 单份类型：同 kind 覆盖（内容不同记 replaced，供作废审批）；
//   - 台账型（Kind.Multi，如会议纪要）：追加，既有条目不动；完全相同的条目
//     视为重复提交忽略（幂等）。
//
// 返回 persist 为需要落库的 incoming 下标（与快照按同一下标对应）。
func mergeNodeArtifacts(existing, incoming []workitem.ArtifactRef, cat workitem.KindCatalog) (effective []workitem.ArtifactRef, persist []int, replaced bool) {
	effective = append(effective, existing...)
	for i, ref := range incoming {
		if cat.Multi(ref.Kind) {
			if artifactListContains(effective, ref) {
				continue
			}
			effective = append(effective, ref)
			persist = append(persist, i)
			continue
		}
		overwritten := false
		for j, e := range effective {
			if e.Kind == ref.Kind {
				effective[j] = ref
				if artifactDiffers(e, ref) {
					replaced = true
				}
				overwritten = true
				break
			}
		}
		if !overwritten {
			effective = append(effective, ref)
		}
		persist = append(persist, i)
	}
	return effective, persist, replaced
}

// artifactListContains 判断列表中是否已有完全相同的条目（台账型去重依据）。
func artifactListContains(refs []workitem.ArtifactRef, ref workitem.ArtifactRef) bool {
	for _, r := range refs {
		if r.Kind == ref.Kind && !artifactDiffers(r, ref) {
			return true
		}
	}
	return false
}

// artifactAdded 判断单条入参相对既有材料是否新增或实质修改（台账型重复条目、
// 单份型完全相同的重复提交都不算）。
func artifactAdded(existing []workitem.ArtifactRef, ref workitem.ArtifactRef, cat workitem.KindCatalog) bool {
	if cat.Multi(ref.Kind) {
		return !artifactListContains(existing, ref)
	}
	for _, e := range existing {
		if e.Kind == ref.Kind {
			return artifactDiffers(e, ref)
		}
	}
	return true
}

// artifactAddedPayload 构造 artifact.added 事件载荷中的材料条目（只带 id / 类型 / 标题，不带正文）。
func artifactAddedPayload(id string, ref workitem.ArtifactRef) map[string]any {
	return map[string]any{"id": id, "kind": string(ref.Kind), "title": strings.TrimSpace(ref.Title)}
}

// shouldArchiveReviewedRound 判断评审结论是否需要封存当前轮次（归档并清空当前单份
// 文档与本轮审批）。仅驳回关闭当前轮次：本轮文档与评审记录进入历史轮次，之后提交
// 进入新一轮；通过时本轮文档与评审记录保留为最终成果（成果物列表与评审意见仍可见）。
func shouldArchiveReviewedRound(before, after workitem.NodeStatus) bool {
	return before == workitem.StatusAwaitingReview && after == workitem.StatusRejected
}

// ReviewStep 门禁确认/驳回：产品内持 gate.roles 之一的非 guest 成员（admin 恒可）；
// 提交人本人为合格评审人时允许自审（不变量 8），同样走留痕流程。
func (s *Service) ReviewStep(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID, nodeID string,
	decision workitem.Decision, comment string, expectedVersion int64) (NodeOpResult, error) {
	var (
		out      NodeOpResult
		nodeName string
		version  int64
	)
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		mc, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID)
		if err != nil {
			return err
		}
		_ = mc

		li, err := s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		node, ok := li.Inst.Definition.Node(nodeID)
		if !ok {
			return MapError(workflow.ErrNodeNotFound)
		}
		if node.Gate == nil {
			return MapError(workflow.ErrInvalidTransition)
		}
		stBefore, err := li.Inst.State(nodeID)
		if err != nil {
			return MapError(err)
		}
		// State 返回节点状态指针，Review 会原地修改它；必须在评审前快照原状态，
		// 否则「awaiting_review → rejected/passed」的封存条件永远不成立。
		statusBefore := stBefore.Status
		// 轮次按评审封存划分：评审驳回（产生结论）时封存当前轮次，清空当前单份材料与审批；
		// 评审通过时本轮文档与评审记录保留为最终成果（仍在成果物列表与评审意见中）。
		// 台账型材料不参与轮次。
		if statusBefore == workitem.StatusRejected {
			return MapError(workflow.ErrInvalidTransition)
		}
		nodeName = nodeNameOf(li.Inst, nodeID)
		// 资格判定（服务端，AGENT 红线 2）：全局角色 + 产品非 guest 成员。
		if !actor.Roles.HasAny(node.Gate.Roles...) {
			return RoleRequiredFor(actor, strings.Join(roleNames(node.Gate.Roles), " 或 "),
				"需要角色 %v", roleNames(node.Gate.Roles))
		}
		if !mc.IsAdmin {
			switch mc.Role {
			case "":
				return NotFound("工作项不存在或不可见")
			case product.MemberGuest:
				return RoleRequiredFor(actor, "非 guest 成员", "guest 不可审批（不变量 16）")
			}
		}
		// 迭代跟踪者（访客）只读不可审批；任务级订阅者不影响审批资格。
		if iterationID, ierr := s.iterationIDOfWorkItem(ctx, q, wtype, workItemID); ierr == nil {
			if watcher, err := s.isIterationWatcher(ctx, q, actor, iterationID); err != nil {
				return err
			} else if watcher {
				return RoleRequiredFor(actor, "非迭代跟踪者", "迭代跟踪者（访客）只读，不可审批")
			}
		}

		d := workitem.ReviewDecision{
			NodeID: nodeID, ReviewerID: actor.UserID, Decision: decision, Comment: comment,
			Roles: actor.Roles, CreatedAt: s.Now(),
		}
		if d.Decision == workitem.DecisionReject && comment == "" {
			return Invalid("驳回必须填写理由")
		}
		in := li.Inputs[nodeID]
		if wtype == workitem.ScopeTask {
			open, err := store.CountUnfinishedChildren(ctx, q, workItemID)
			if err != nil {
				return err
			}
			in.ChildrenDone = open == 0
		}
		if wtype == workitem.ScopeIteration {
			open, err := store.CountUnfinishedTasksInIteration(ctx, q, workItemID)
			if err != nil {
				return err
			}
			in.IterationTasksDone = open == 0
			assigned, err := store.CountUnfinishedTasksAssignedToNode(ctx, q, workItemID, nodeID)
			if err != nil {
				return err
			}
			in.AssignedTasksOpen = int(assigned)
		}
		before := readySet(li.Inst) // 评审通过可能级联就绪后继节点
		res, _, err := li.Inst.Review(nodeID, resolveVersion(li, nodeID, expectedVersion), d, in.Decisions, in, s.Now())
		if err != nil {
			return MapError(err)
		}

		submissionID, roundNo, err := s.resolveNodeRound(ctx, q, li.Row.ID, nodeID)
		if err != nil {
			return err
		}
		if err := store.UpsertApproval(ctx, q, li.Row.ID, d, submissionID, roundNo); err != nil {
			return err
		}
		stAfter, _ := li.Inst.State(nodeID)
		if shouldArchiveReviewedRound(statusBefore, stAfter.Status) {
			// 评审驳回即封存当前轮次：本轮全部单份文档与该轮评审记录一并归档为一个
			// 历史轮次，并清空当前材料与审批；下一轮提交后重新开轮次。
			// 评审通过时本轮文档与评审记录保留在当前（成果物列表与评审意见仍可见）。
			// 台账型材料不参与轮次，保持原样。
			cat, err := s.kindCatalog(ctx, q)
			if err != nil {
				return err
			}
			if err := store.ArchiveNodeSingleArtifacts(ctx, q, li.Row.ID, nodeID,
				actor.UserID, submissionID, roundNo, cat.MultiKeys()); err != nil {
				return err
			}
			if err := store.ResetNodeApprovals(ctx, q, li.Row.ID, nodeID, actor.UserID, roundNo); err != nil {
				return err
			}
		}
		if err := store.SaveNodeStates(ctx, q, li.Row.ID, li.Inst); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "gate.review", string(wtype), workItemID,
			map[string]any{"node": nodeID, "decision": string(decision), "comment": comment}); err != nil {
			return err
		}
		st, _ := li.Inst.State(nodeID)
		version = st.Version
		switch st.Status {
		case workitem.StatusRejected:
			_ = store.InsertOutbox(ctx, q, "node.rejected", string(wtype), workItemID,
				map[string]any{"node": nodeID, "reviewer": actor.UserID, "comment": comment})
		case workitem.StatusPassed:
			_ = store.InsertOutbox(ctx, q, "node.passed", string(wtype), workItemID,
				map[string]any{"node": nodeID, "reviewer": actor.UserID})
		}
		if err := emitReadyEvents(ctx, q, wtype, workItemID, before, li.Inst); err != nil {
			return err
		}
		if err := s.syncIterationStatus(ctx, q, wtype, workItemID, li.Inst); err != nil {
			return err
		}
		return s.fillNodeOpResultWithGate(ctx, q, li, nodeID, res, &out)
	})
	if err == nil {
		s.recordProcess(reviewProcessAction(actor, wtype, workItemID, nodeID, nodeName,
			version, decision, comment))
	}
	return out, err
}

// roleNames 角色串。
func roleNames(roles []identity.Role) []string {
	out := make([]string, len(roles))
	for i, r := range roles {
		out[i] = string(r)
	}
	return out
}

// stepPermission 统一节点写权限：任务=负责人/成员/owner/pm/admin（跟踪者只读）；
// 迭代=迭代成员+pm/owner/admin（跟踪者只读）。
func (s *Service) stepPermission(ctx context.Context, q store.Querier, actor Actor, wtype workitem.Scope, workItemID string) (memberContext, string, error) {
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, workItemID)
		if err != nil {
			return memberContext{}, "", wrapNotFound(err, "任务不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, t.ProductID)
		if err != nil {
			return memberContext{}, "", err
		}
		if err := s.canWorkTaskIn(ctx, q, actor, mc, t); err != nil {
			return memberContext{}, "", err
		}
		return mc, t.AssigneeID, nil
	case workitem.ScopeIteration:
		it, err := store.IterationByID(ctx, q, workItemID)
		if err != nil {
			return memberContext{}, "", wrapNotFound(err, "迭代不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, it.ProductID)
		if err != nil {
			return memberContext{}, "", err
		}
		if err := s.canWorkIterationIn(ctx, q, actor, mc, workItemID); err != nil {
			return memberContext{}, "", err
		}
		return mc, "", nil
	}
	return memberContext{}, "", Invalid("工作项类型非法")
}

// fillNodeOpResult 组装操作返回（无门禁裁决时）。
func (s *Service) fillNodeOpResult(ctx context.Context, q store.Querier, li loadedInstance, nodeID string, out *NodeOpResult) error {
	return s.fillNodeOpResultWithGate(ctx, q, li, nodeID, workflow.GateResult{}, out)
}

func (s *Service) fillNodeOpResultWithGate(ctx context.Context, q store.Querier, li loadedInstance, nodeID string, res workflow.GateResult, out *NodeOpResult) error {
	st, err := li.Inst.State(nodeID)
	if err != nil {
		return MapError(err)
	}
	node, _ := li.Inst.Definition.Node(nodeID)
	nv := NodeStateView{ID: nodeID, Name: node.Name, Status: string(st.Status), Version: st.Version}
	if !st.EnteredAt.IsZero() {
		nv.EnteredAt = st.EnteredAt.UTC().Format(time.RFC3339)
	}
	if !st.CompletedAt.IsZero() {
		nv.CompletedAt = st.CompletedAt.UTC().Format(time.RFC3339)
	}
	out.Node = nv

	iv, err := s.instanceView(ctx, q, li.Row)
	if err != nil {
		return err
	}
	out.Instance = iv

	// 门禁视图（含合格评审人）。
	node2, _ := li.Inst.Definition.Node(nodeID)
	if node2.Gate != nil {
		productID, err := s.productOf(ctx, q, li.Row.WorkItemType, li.Row.WorkItemID)
		if err == nil {
			candidates, err := store.ListEligibleReviewers(ctx, q, productID, roleNames(node2.Gate.Roles))
			if err == nil {
				ids := make([]string, 0, len(candidates))
				for _, c := range candidates {
					ids = append(ids, c.UserID)
				}
				out.Gate = &GateResultView{
					Passed: res.Passed, Approvals: res.Approvals, ApprovalsNeeded: res.ApprovalsNeeded,
					EligibleReviewers: ids,
				}
				for _, m := range res.MissingArtifacts {
					out.Gate.MissingArtifacts = append(out.Gate.MissingArtifacts, string(m))
				}
				out.Gate.PendingRejects = res.PendingRejects
				for _, rd := range res.PendingRejectDetails {
					v := RejectDetailView{ReviewerID: rd.ReviewerID, Comment: rd.Comment}
					if !rd.At.IsZero() {
						v.At = rd.At.UTC().Format(time.RFC3339)
					}
					out.Gate.PendingRejectDetails = append(out.Gate.PendingRejectDetails, v)
				}
				out.Gate.ChildrenBlocked = res.ChildrenBlocked
				out.Gate.IterationBlocked = res.IterationBlocked
				out.Gate.AssignedTasksBlocked = res.AssignedTasksBlocked
				out.Gate.AssignedTasksOpen = res.AssignedTasksOpen
			}
		}
	}
	return nil
}

// enrichGateError 给 GATE_BLOCKED / ARTIFACT_MISSING 错误补充门禁合格评审人，
// 让 Agent 不必再查成员表即可告诉用户该找谁审批。
func (s *Service) enrichGateError(ctx context.Context, q store.Querier, wtype workitem.Scope,
	workItemID string, li loadedInstance, nodeID string, e *Error) *Error {
	if e == nil || (e.Code != "GATE_BLOCKED" && e.Code != "ARTIFACT_MISSING") {
		return e
	}
	node, ok := li.Inst.Definition.Node(nodeID)
	if !ok || node.Gate == nil {
		return e
	}
	productID, err := s.productOf(ctx, q, wtype, workItemID)
	if err != nil {
		return e
	}
	candidates, err := store.ListEligibleReviewers(ctx, q, productID, roleNames(node.Gate.Roles))
	if err != nil {
		return e
	}
	ids := make([]string, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, c.UserID)
	}
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details["eligibleReviewers"] = ids
	if len(ids) > 0 && e.Hint != "" {
		e.Hint += fmt.Sprintf("；可审批人：%s", strings.Join(ids, " / "))
	}
	return e
}

// productOf 取工作项所属产品。
func (s *Service) productOf(ctx context.Context, q store.Querier, wtype workitem.Scope, workItemID string) (string, error) {
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, workItemID)
		if err != nil {
			return "", err
		}
		return t.ProductID, nil
	case workitem.ScopeIteration:
		it, err := store.IterationByID(ctx, q, workItemID)
		if err != nil {
			return "", err
		}
		return it.ProductID, nil
	}
	return "", Invalid("工作项类型非法")
}

// syncIterationStatus 迭代状态投影：首个节点推进 → active；终态 → closed / cancelled。
func (s *Service) syncIterationStatus(ctx context.Context, q store.Querier, wtype workitem.Scope, workItemID string, inst *workflow.Instance) error {
	if wtype != workitem.ScopeIteration {
		return nil
	}
	it, err := store.IterationByID(ctx, q, workItemID)
	if err != nil {
		return err
	}
	dom := iterationFromRow(it)

	if outcome, ok := inst.Terminal(); ok {
		var next planning.IterationStatus
		switch outcome {
		case workitem.OutcomeDone:
			if dom.Status == planning.IterationPlanned {
				if err := dom.Activate(); err != nil {
					return MapError(err)
				}
			}
			if err := dom.Close(false); err != nil {
				return MapError(err)
			}
			next = dom.Status
		case workitem.OutcomeCancelled:
			if err := dom.Cancel(false); err != nil {
				return MapError(err)
			}
			next = dom.Status
		default:
			return nil
		}
		if err := store.UpdateIterationStatus(ctx, q, workItemID, next); err != nil {
			return err
		}
		return store.InsertOutbox(ctx, q, "iteration.closed", "iteration", workItemID,
			map[string]any{"status": string(next), "number": it.Number})
	}

	// 首次推进 → active（迭代当前节点即阶段，状态是节点投影）。
	if dom.Status == planning.IterationPlanned {
		for _, st := range inst.Nodes {
			if st.Status == workitem.StatusInProgress || st.Status == workitem.StatusPassed ||
				st.Status == workitem.StatusAwaitingReview || st.Status == workitem.StatusRejected {
				if err := dom.Activate(); err != nil {
					return MapError(err)
				}
				if err := store.UpdateIterationStatus(ctx, q, workItemID, dom.Status); err != nil {
					return err
				}
				return nil
			}
		}
	}
	return nil
}

// ---- 查询投影 ----

// GetNextAction 结构化下一步（mcp.md 契约）：服务端事实，Agent 不得跳过 blockers。
func (s *Service) GetNextAction(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID string) (workflow.NextActionReport, error) {
	q := s.DB.Q()
	// 可见性。
	productID, err := s.productOf(ctx, q, wtype, workItemID)
	if err != nil {
		return workflow.NextActionReport{}, wrapNotFound(err, "工作项不存在或不可见")
	}
	mc, err := s.mustView(ctx, q, actor, productID)
	if err != nil {
		return workflow.NextActionReport{}, err
	}

	// 草稿任务未实例化工作流，没有「下一步」；先转正才进入流程。
	if wtype == workitem.ScopeTask {
		if t, err := store.TaskByID(ctx, q, workItemID); err == nil && t.IsDraft {
			return workflow.NextActionReport{}, Invalid("任务「%s」是草稿，尚未转正；请先转正（promote）再推进", t.Title)
		}
	}

	li, err := s.loadInstance(ctx, q, wtype, workItemID)
	if err != nil {
		return workflow.NextActionReport{}, err
	}

	// 工作项标识。
	ref := workflow.WorkItemRef{Type: string(wtype), ID: workItemID}
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, workItemID)
		if err != nil {
			return workflow.NextActionReport{}, wrapNotFound(err, "任务不存在或不可见")
		}
		ref.Title = t.Number + " " + t.Title
	case workitem.ScopeIteration:
		it, err := store.IterationByID(ctx, q, workItemID)
		if err != nil {
			return workflow.NextActionReport{}, wrapNotFound(err, "迭代不存在或不可见")
		}
		ref.Title = it.Number + " " + it.Name
	}

	// 收口输入。
	inputs := map[string]workflow.NodeInput{}
	for nodeID, in := range li.Inputs {
		inputs[nodeID] = in
	}
	// 模板中存在但尚无输入的节点也要有默认输入（Evaluate 需零值）。
	for _, n := range li.Inst.Definition.Nodes {
		if _, ok := inputs[n.ID]; !ok {
			inputs[n.ID] = workflow.NodeInput{}
		}
	}
	switch wtype {
	case workitem.ScopeTask:
		open, err := store.CountUnfinishedChildren(ctx, q, workItemID)
		if err != nil {
			return workflow.NextActionReport{}, err
		}
		for nodeID, in := range inputs {
			in.ChildrenDone = open == 0
			inputs[nodeID] = in
		}
	case workitem.ScopeIteration:
		open, err := store.CountUnfinishedTasksInIteration(ctx, q, workItemID)
		if err != nil {
			return workflow.NextActionReport{}, err
		}
		assigned, err := store.ListUnfinishedTasksAssignedToNodes(ctx, q, workItemID)
		if err != nil {
			return workflow.NextActionReport{}, err
		}
		byNode := map[string][]string{}
		for _, t := range assigned {
			byNode[t.IterationNodeID] = append(byNode[t.IterationNodeID], t.TaskID)
		}
		for nodeID, in := range inputs {
			in.IterationTasksDone = open == 0
			ids := byNode[nodeID]
			in.AssignedTasksOpen = len(ids)
			in.AssignedTaskIDs = ids
			inputs[nodeID] = in
		}
	}

	report, err := workflow.NextAction(li.Inst, workflow.NextActionInputs{
		WorkItem: ref, Inputs: inputs, EligibleReviewers: map[string][]string{},
	})
	if err != nil {
		return report, MapError(err)
	}

	// 权限过滤（mcp.md：对无权执行的成员不返回该工具）。
	// 置为空数组而非 nil：序列化后必须是 [] 而不是 null（next_action.go 的返回契约，
	// 控制台直接对 nextActions 调 .find，null 会抛异常把整页打白）。
	if !s.canOperateWorkItem(ctx, q, actor, mc, wtype, workItemID) {
		report.NextActions = []workflow.ActionView{}
		report.AllowedActions = []string{}
		switch report.Status {
		case "done":
		case "awaiting_review":
		default:
			report.Status = "in_progress"
		}
	}
	return report, nil
}

// canOperateWorkItem 判定 actor 能否推进该工作项（用于 next_action 过滤；跟踪者只读不可推进）。
func (s *Service) canOperateWorkItem(ctx context.Context, q store.Querier, actor Actor, mc memberContext, wtype workitem.Scope, workItemID string) bool {
	switch wtype {
	case workitem.ScopeTask:
		t, err := store.TaskByID(ctx, q, workItemID)
		if err != nil {
			return false
		}
		return s.canWorkTaskIn(ctx, q, actor, mc, t) == nil
	case workitem.ScopeIteration:
		return s.canWorkIterationIn(ctx, q, actor, mc, workItemID) == nil
	}
	return false
}

// PendingReviewView 是待我审批的门禁条目。
type PendingReviewView struct {
	WorkItemType     string   `json:"workItemType"`
	WorkItemID       string   `json:"workItemId"`
	Title            string   `json:"title"`
	NodeID           string   `json:"nodeId"`
	NodeName         string   `json:"nodeName"`
	ApprovalsNeeded  int      `json:"approvalsNeeded"`
	CurrentApprovals int      `json:"currentApprovals"`
	Roles            []string `json:"roles"`
	AwaitingSince    string   `json:"awaitingSince,omitempty"` // 进入评审时间（M3）
	Overdue          bool     `json:"overdue"`                 // 超过评审 SLA（M3）
}

// ListPendingReviews 我是评审人、待我确认的门禁（chalkline_get_pending_reviews）。
func (s *Service) ListPendingReviews(ctx context.Context, actor Actor) ([]PendingReviewView, error) {
	q := s.DB.Q()
	productIDs, err := store.ProductIDsOfMember(ctx, q, actor.UserID)
	if err != nil {
		return nil, err
	}
	if actor.IsAdmin {
		products, err := store.ListVisibleProducts(ctx, q, actor.UserID, true)
		if err != nil {
			return nil, err
		}
		productIDs = make([]string, 0, len(products))
		for _, p := range products {
			productIDs = append(productIDs, p.ID)
		}
	}
	awaiting, err := store.ListAwaitingNodes(ctx, q, productIDs)
	if err != nil {
		return nil, err
	}
	out := []PendingReviewView{}
	for _, a := range awaiting {
		instRow, err := store.InstanceByWorkItem(ctx, q, a.WorkItemType, a.WorkItemID)
		if err != nil {
			continue
		}
		inst, err := store.RowsToInstance(instRow, mustStates(ctx, q, instRow.ID))
		if err != nil {
			continue
		}
		node, ok := inst.Definition.Node(a.NodeID)
		if !ok || node.Gate == nil {
			continue
		}
		if !actor.Roles.HasAny(node.Gate.Roles...) {
			continue // 资格过滤在服务端
		}
		title := a.WorkItemID
		switch a.WorkItemType {
		case workitem.ScopeTask:
			if t, err := store.TaskByID(ctx, q, a.WorkItemID); err == nil {
				title = t.Number + " " + t.Title
			}
		case workitem.ScopeIteration:
			if it, err := store.IterationByID(ctx, q, a.WorkItemID); err == nil {
				title = it.Number + " " + it.Name
			}
		}
		approvals, err := store.ListApprovals(ctx, q, a.InstanceID)
		if err != nil {
			continue
		}
		current := 0
		latest := map[string]workitem.Decision{}
		for _, d := range approvals {
			if d.NodeID == a.NodeID {
				latest[d.ReviewerID] = d.Decision
			}
		}
		for _, dec := range latest {
			if dec == workitem.DecisionApprove {
				current++
			}
		}
		out = append(out, PendingReviewView{
			WorkItemType: string(a.WorkItemType), WorkItemID: a.WorkItemID, Title: title,
			NodeID: a.NodeID, NodeName: node.Name,
			ApprovalsNeeded: node.Gate.Approvals, CurrentApprovals: current,
			Roles:         roleNames(node.Gate.Roles),
			AwaitingSince: a.EnteredAt.UTC().Format(time.RFC3339),
			Overdue:       s.Now().Sub(a.EnteredAt) > s.reviewSLA(),
		})
	}
	return out, nil
}

func mustStates(ctx context.Context, q store.Querier, instanceID string) []workflow.NodeState {
	states, err := store.ListNodeStates(ctx, q, instanceID)
	if err != nil {
		return nil
	}
	return states
}

// GetInstanceViewByWorkItem REST/MCP 共用的实例状态查询。
func (s *Service) GetInstanceViewByWorkItem(ctx context.Context, actor Actor, wtype workitem.Scope, workItemID string) (InstanceView, error) {
	q := s.DB.Q()
	productID, err := s.productOf(ctx, q, wtype, workItemID)
	if err != nil {
		return InstanceView{}, wrapNotFound(err, "工作项不存在或不可见")
	}
	if _, err := s.mustView(ctx, q, actor, productID); err != nil {
		return InstanceView{}, err
	}
	instRow, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return InstanceView{}, wrapNotFound(err, "实例不存在")
	}
	return s.instanceView(ctx, q, instRow)
}
