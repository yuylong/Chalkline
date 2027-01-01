package app

// planning.go：迭代与任务用例（docs/modules/planning.md）。
// 任务状态是工作流终态投影（不落 status 列）；编号经 counters 原子分配。

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// IterationView 是迭代视图。
type IterationView struct {
	ID         string `json:"id"`
	ProductID  string `json:"productId"`
	Name       string `json:"name"`
	Goal       string `json:"goal"`
	Number     string `json:"number"`
	StartsOn   string `json:"startsOn"`
	EndsOn     string `json:"endsOn"`
	Status     string `json:"status"`
	WorkflowID string `json:"workflowId"`
	CreatedBy  string `json:"createdBy"`
}

func viewIteration(it store.IterationRow) IterationView {
	return IterationView{
		ID: it.ID, ProductID: it.ProductID, Name: it.Name, Goal: it.Goal,
		Number: it.Number, StartsOn: it.StartsOn.Format("2006-01-02"),
		EndsOn: it.EndsOn.Format("2006-01-02"), Status: string(it.Status),
		WorkflowID: it.WorkflowID, CreatedBy: it.CreatedBy,
	}
}

// CreateIterationInput 建迭代入参。
type CreateIterationInput struct {
	Name       string
	Goal       string
	StartsOn   time.Time
	EndsOn     time.Time
	WorkflowID string // 可选，缺省取产品默认生命周期模板
	// Providers 是迭代级 provider 绑定：成果物必选且唯一，流程记录至多一个，代码库可多个。
	Providers []IterationProviderInput
	// Members 是迭代成员分配（pm / tm / dev / test / watcher）；未指定 PM 时创建人自动补为 PM。
	Members []MemberAssignment
}

// CreateIteration 建迭代：产品成员持 pm 或 admin；分配 CHK-IT<n>；
// 实例化生命周期模板（起点 ready），状态 planned。
func (s *Service) CreateIteration(ctx context.Context, actor Actor, productID string, in CreateIterationInput) (IterationView, error) {
	var out IterationView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		p, err := store.ProductByID(ctx, q, productID)
		if err != nil {
			return wrapNotFound(err, "产品不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, productID)
		if err != nil {
			return err
		}
		if err := canCreateInProduct(mc, actor); err != nil {
			return err
		}
		if p.Status != "active" {
			return Invalid("产品已归档，不可再建迭代")
		}

		wfID := in.WorkflowID
		if wfID == "" {
			wfID = p.DefaultIterationWorkflowID
		}
		wf, err := store.WorkflowByID(ctx, q, wfID)
		if err != nil {
			return wrapNotFound(err, "生命周期模板不存在")
		}
		if wf.Scope != workitem.ScopeIteration {
			return Invalid("模板 %s 不是 iteration 作用域", wfID)
		}
		if wf.Status == "archived" {
			return Invalid("模板 %s 已归档", wfID)
		}
		def, err := workflow.ParseJSON(wf.Definition)
		if err != nil {
			return MapError(err)
		}

		seq, err := store.NextCounter(ctx, q, "product:"+productID+":iteration")
		if err != nil {
			return err
		}
		number := planning.FormatIterationNumber(p.Key, int(seq))
		now := s.Now()
		dom, err := planning.NewIteration(s.newID("itr"), productID, in.Name, in.Goal,
			number, in.StartsOn, in.EndsOn, wfID)
		if err != nil {
			return MapError(err)
		}
		row := store.IterationRow{
			ID: dom.ID, ProductID: dom.ProductID, Name: dom.Name, Goal: dom.Goal,
			Number: string(dom.Number), StartsOn: dom.StartsOn, EndsOn: dom.EndsOn,
			Status: dom.Status, WorkflowID: wfID, CreatedBy: actor.UserID,
		}
		if err := store.InsertIteration(ctx, q, row); err != nil {
			if store.IsDuplicate(err) {
				return Invalid("迭代编号 %s 已存在", number)
			}
			return err
		}

		inst, err := workflow.NewInstance(def, now)
		if err != nil {
			return MapError(err)
		}
		instID := s.newID("wfi")
		if err := store.InsertInstance(ctx, q, store.InstanceRow{
			ID: instID, WorkflowID: def.ID, WorkflowVersion: def.Version,
			WorkItemType: workitem.ScopeIteration, WorkItemID: dom.ID,
			DefinitionJSON: wf.Definition,
		}, inst); err != nil {
			return err
		}
		if err := store.SetIterationInstance(ctx, q, dom.ID, instID); err != nil {
			return err
		}

		// 迭代级 provider 绑定：成果物必选（inline 亦需显式选择），随迭代固化连接信息。
		if err := s.insertIterationBindings(ctx, q, actor, dom.ID, in.Providers); err != nil {
			return err
		}

		// 迭代成员：校验角色与产品成员身份，未指定 PM 时创建人自动补为 PM。
		membersDom := make([]planning.IterationMember, 0, len(in.Members)+1)
		for _, m := range in.Members {
			membersDom = append(membersDom, planning.IterationMember{UserID: m.UserID, Role: planning.IterationMemberRole(m.Role)})
		}
		if err := planning.ValidateIterationMembers(membersDom); err != nil {
			return MapError(err)
		}
		membersDom = planning.EnsureIterationPMMember(actor.UserID, membersDom)
		memberRows := make([]store.MemberAssignmentRow, 0, len(membersDom))
		for _, m := range membersDom {
			if err := s.validateMemberProduct(ctx, q, productID, m.UserID); err != nil {
				return err
			}
			memberRows = append(memberRows, store.MemberAssignmentRow{UserID: m.UserID, Role: string(m.Role)})
		}
		if err := store.ReplaceIterationMembers(ctx, q, dom.ID, memberRows, actor.UserID); err != nil {
			return err
		}

		if err := audit(ctx, q, actor, "iteration.create", "iteration", dom.ID,
			map[string]any{"number": number, "workflowId": wfID, "providers": len(in.Providers)}); err != nil {
			return err
		}
		// 迭代创建通知：发给产品全体成员（后续迭代操作仅通知迭代成员与责任人）。
		if err := store.InsertOutbox(ctx, q, "iteration.created", "iteration", dom.ID,
			map[string]any{"number": number, "name": in.Name}); err != nil {
			return err
		}
		out = viewIteration(row)
		return nil
	})
	return out, err
}

// IterationUpdateInput 迭代基本信息可更新字段：名称、目标（简介）、计划日期。
// 编号、所属产品、生命周期模板（工作流指定）与状态不可改。
type IterationUpdateInput struct {
	Name     *string
	Goal     *string
	StartsOn *time.Time
	EndsOn   *time.Time
}

// UpdateIteration 修改迭代基本信息：权限同建迭代（产品成员持 pm，或 admin）。
func (s *Service) UpdateIteration(ctx context.Context, actor Actor, id string, in IterationUpdateInput) (IterationView, error) {
	var out IterationView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		it, err := store.IterationByID(ctx, q, id)
		if err != nil {
			return wrapNotFound(err, "迭代不存在或不可见")
		}
		mc, err := s.mustView(ctx, q, actor, it.ProductID)
		if err != nil {
			return err
		}
		if err := s.canManageIteration(ctx, q, actor, mc, id); err != nil {
			return err
		}
		dom := iterationFromRow(it)
		name, goal := dom.Name, dom.Goal
		startsOn, endsOn := dom.StartsOn, dom.EndsOn
		if in.Name != nil {
			name = *in.Name
		}
		if in.Goal != nil {
			goal = *in.Goal
		}
		if in.StartsOn != nil {
			startsOn = *in.StartsOn
		}
		if in.EndsOn != nil {
			endsOn = *in.EndsOn
		}
		if err := dom.UpdateBasic(name, goal, startsOn, endsOn); err != nil {
			return MapError(err)
		}
		if err := store.UpdateIteration(ctx, q, id, store.IterationUpdate{
			Name: in.Name, Goal: in.Goal, StartsOn: in.StartsOn, EndsOn: in.EndsOn,
		}); err != nil {
			return err
		}
		if err := audit(ctx, q, actor, "iteration.update", "iteration", id, nil); err != nil {
			return err
		}
		updated, err := store.IterationByID(ctx, q, id)
		if err != nil {
			return err
		}
		out = viewIteration(updated)
		return nil
	})
	return out, err
}

// ListIterations 产品迭代列表：产品成员或 admin。
func (s *Service) ListIterations(ctx context.Context, actor Actor, productID string, status *planning.IterationStatus) ([]IterationView, error) {
	q := s.DB.Q()
	if _, err := s.mustView(ctx, q, actor, productID); err != nil {
		return nil, err
	}
	rows, err := store.ListIterationsByProduct(ctx, q, productID, status)
	if err != nil {
		return nil, err
	}
	out := make([]IterationView, 0, len(rows))
	for _, it := range rows {
		out = append(out, viewIteration(it))
	}
	return out, nil
}

// IterationDetail 是迭代详情：当前阶段 + 进度 + provider 绑定 + 工作流实例投影。
// Workflow 携带材料与审批时间线（含 inline 正文与驳回理由），
// 是 chalkline_get_iteration 的数据来源——Agent 靠它读到评审现场，不必人工转述。
type IterationDetail struct {
	IterationView
	CurrentNodes    []NodeStateView        `json:"currentNodes"`
	ProgressPct     int                    `json:"progressPct"` // passed / 可达节点
	OpenTasks       int64                  `json:"openTasks"`
	WorkflowName    string                 `json:"workflowName"`
	WorkflowVersion int                    `json:"workflowVersion"`
	Providers       IterationProvidersView `json:"providers"`
	Members         []IterationMemberView  `json:"members"`
	Workflow        *InstanceView          `json:"workflow,omitempty"`
	// Permissions 查看人在本迭代上的操作权限（访客 / 只读成员为全只读）。
	Permissions WorkItemPermissions `json:"permissions"`
}

// NodeStateView 是节点状态视图（含乐观锁版本）。
type NodeStateView struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Version     int64  `json:"version"`
	EnteredAt   string `json:"enteredAt,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
}

// GetIteration 迭代详情：成员或 admin。
func (s *Service) GetIteration(ctx context.Context, actor Actor, id string) (IterationDetail, error) {
	q := s.DB.Q()
	it, err := store.IterationByID(ctx, q, id)
	if err != nil {
		return IterationDetail{}, wrapNotFound(err, "迭代不存在或不可见")
	}
	mc, err := s.mustView(ctx, q, actor, it.ProductID)
	if err != nil {
		return IterationDetail{}, err
	}
	detail := IterationDetail{IterationView: viewIteration(it), Permissions: s.workItemPermissionsOfIteration(ctx, q, actor, mc, id)}
	providers, err := s.iterationProvidersViewFor(ctx, q, it, actor)
	if err != nil {
		return detail, err
	}
	detail.Providers = providers
	members, err := store.ListIterationMembers(ctx, q, id)
	if err != nil {
		return detail, err
	}
	detail.Members = make([]IterationMemberView, 0, len(members))
	for _, m := range members {
		detail.Members = append(detail.Members, viewIterationMember(m))
	}
	open, err := store.CountUnfinishedTasksInIteration(ctx, q, id)
	if err != nil {
		return detail, err
	}
	detail.OpenTasks = open
	instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeIteration, id)
	if err != nil {
		return detail, nil // 无实例（理论不发生）时返回基础字段
	}
	detail.WorkflowName, detail.WorkflowVersion = workflowNameVersion(ctx, q, instRow.WorkflowID)
	states, err := store.ListNodeStates(ctx, q, instRow.ID)
	if err != nil {
		return detail, err
	}
	inst, err := store.RowsToInstance(instRow, states)
	if err != nil {
		return detail, err
	}
	detail.CurrentNodes = currentNodesView(inst)
	passed, total := inst.Progress()
	if total > 0 {
		detail.ProgressPct = passed * 100 / total
	}
	if iv, err := s.instanceView(ctx, q, instRow); err == nil {
		detail.Workflow = &iv
	}
	return detail, nil
}

// workflowNameVersion 解析模板名称与版本；模板行不可读时退回模板 id（版本 0）。
func workflowNameVersion(ctx context.Context, q store.Querier, workflowID string) (string, int) {
	wf, err := store.WorkflowByID(ctx, q, workflowID)
	if err != nil {
		return workflowID, 0
	}
	return wf.Name, wf.Version
}

// GetArtifact 读取某个节点当前生效的材料（单份类型每节点每 kind 一份；台账型多份时返回最新一条）。
// workType 区分迭代与任务（两者的实例都挂在 artifacts 表上）。
// 仅返回当前版本：历史版本不在契约内（Agent 修订场景只需要最新一版对照组）。
func (s *Service) GetArtifact(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, nodeID, kind string) (ArtifactView, error) {
	q := s.DB.Q()
	productID, err := s.productOf(ctx, q, wtype, workItemID)
	if err != nil {
		return ArtifactView{}, wrapNotFound(err, "工作项不存在或不可见")
	}
	if _, err := s.mustView(ctx, q, actor, productID); err != nil {
		return ArtifactView{}, err
	}
	instRow, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return ArtifactView{}, wrapNotFound(err, "工作流实例不存在")
	}
	all, err := store.ListArtifacts(ctx, q, instRow.ID)
	if err != nil {
		return ArtifactView{}, err
	}
	var found *store.ArtifactRow
	for i := range all {
		if all[i].Ref.NodeID != nodeID || (kind != "" && string(all[i].Ref.Kind) != kind) {
			continue
		}
		found = &all[i] // 台账型按 entry_no 升序返回，循环覆盖即取最新一条
	}
	if found == nil {
		return ArtifactView{}, wrapNotFound(nil, "该节点没有指定材料")
	}
	return artifactViewOf(*found), nil
}

// artifactViewOf 把材料行投影为视图：inline 带正文；外部 provider 带 URL 与提交时快照。
func artifactViewOf(a store.ArtifactRow) ArtifactView {
	av := ArtifactView{
		ID: a.ID, Kind: string(a.Ref.Kind), Provider: string(a.Ref.Provider),
		URL: a.Ref.URL, ExternalID: a.Ref.ExternalID, Title: a.Ref.Title,
		Summary: a.Ref.Summary, Content: a.Ref.Content, EntryNo: a.EntryNo,
		NodeID: a.Ref.NodeID, SubmittedBy: a.Ref.SubmittedBy,
		ExternalPath: a.ExternalPath,
	}
	if !a.CreatedAt.IsZero() {
		av.CreatedAt = a.CreatedAt.UTC().Format(time.RFC3339)
	}
	if len(a.Snapshot) > 0 {
		// 快照是提交时点固化的外部事实（M3），原样透传给控制台与 Agent。
		var snap map[string]any
		if json.Unmarshal(a.Snapshot, &snap) == nil {
			av.Snapshot = snap
		}
	}
	return av
}

// currentNodesView 把实例「当前节点」投影为视图（含版本，供并发操作回传）。
func currentNodesView(inst *workflow.Instance) []NodeStateView {
	out := []NodeStateView{}
	for _, id := range inst.CurrentNodes() {
		st, _ := inst.State(id)
		node, _ := inst.Definition.Node(id)
		v := NodeStateView{ID: id, Name: node.Name, Status: string(st.Status), Version: st.Version}
		if !st.EnteredAt.IsZero() {
			v.EnteredAt = st.EnteredAt.UTC().Format(time.RFC3339)
		}
		if !st.CompletedAt.IsZero() {
			v.CompletedAt = st.CompletedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, v)
	}
	return out
}

// TaskView 是任务视图（status 为终态投影）。
type TaskView struct {
	ID          string `json:"id"`
	ProductID   string `json:"productId"`
	IterationID string `json:"iterationId"`
	ParentID    string `json:"parentId,omitempty"`
	Number      string `json:"number"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	AssigneeID  string `json:"assigneeId,omitempty"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
	WorkflowID  string `json:"workflowId"`
	// IterationNodeID 是任务归属的迭代生命周期节点 id（空 = 未归属任何节点）。
	IterationNodeID string           `json:"iterationNodeId,omitempty"`
	Modules         []TaskModuleView `json:"modules,omitempty"`
	// StartsOn / EndsOn 是任务计划起止日期（YYYY-MM-DD）；未设置时为空。
	StartsOn string `json:"startsOn,omitempty"`
	EndsOn   string `json:"endsOn,omitempty"`
	// Draft 草稿任务：number 为空（转正时才取号）、status 为 draft、无工作流实例。
	Draft bool `json:"draft"`
}

func taskDateString(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

// TaskModuleView 是列表中任务关联模块的轻量展示视图。
type TaskModuleView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

func (s *Service) viewTask(ctx context.Context, q store.Querier, t store.TaskRow) TaskView {
	v := TaskView{
		ID: t.ID, ProductID: t.ProductID, IterationID: t.IterationID,
		Number: t.Number, Title: t.Title, Description: t.Description,
		Kind: string(t.Kind), AssigneeID: t.AssigneeID, Priority: string(t.Priority),
		Status: string(planning.TaskOpen), WorkflowID: t.WorkflowID,
		IterationNodeID: t.IterationNodeID,
		StartsOn:        taskDateString(t.StartsOn), EndsOn: taskDateString(t.EndsOn),
	}
	if t.ParentID != nil {
		v.ParentID = *t.ParentID
	}
	if t.IsDraft {
		v.Draft = true
		v.Number = ""
		v.Status = string(planning.TaskStatusDraft)
		return v
	}
	// 状态投影：读实例终态（tasks 不存 status 列）。
	instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeTask, t.ID)
	if err != nil {
		return v // 无实例即 open
	}
	v.Status = string(taskStatusOf(instRow.TerminalNodeID, instRow.DefinitionJSON, instRow.CancelledAt != nil))
	return v
}

// taskStatusOf 由终态节点 + 模板快照推导任务状态（纯函数）。
// cancelled 为实例级中止（引擎 Cancel 置位），优先于节点终态判定。
func taskStatusOf(terminalNodeID string, defJSON []byte, cancelled bool) planning.TaskStatus {
	if cancelled {
		return planning.TaskCancelled
	}
	if terminalNodeID == "" {
		return planning.TaskOpen
	}
	def, err := workflow.ParseJSON(defJSON)
	if err != nil {
		return planning.TaskOpen
	}
	node, ok := def.Node(terminalNodeID)
	if !ok {
		return planning.TaskOpen
	}
	if node.Outcome == workitem.OutcomeCancelled {
		return planning.TaskCancelled
	}
	return planning.TaskDone
}

// CreateTaskInput 建任务入参（ParentTaskID 非空即拆解）。
type CreateTaskInput struct {
	IterationID  string
	ParentTaskID string
	Title        string
	Description  string
	Kind         planning.TaskKind
	Priority     planning.Priority
	AssigneeID   string // 可选
	ModuleIDs    []string
	MemberIDs    []string // 可选：任务成员（初始记 member 角色；跟踪者由 SetTaskMembers 指定）
	WorkflowID   string   // 可选；子任务默认继承父任务模板
	// IterationNodeID 可选：任务归属的迭代生命周期节点 id（空 = 未归属任何节点）。
	IterationNodeID string
	// StartsOn / EndsOn 是任务计划起止日期（可空）；设置时须 endsOn >= startsOn。
	StartsOn *time.Time
	EndsOn   *time.Time
	// Draft 建为草稿：任意阶段可建，不占编号、不实例化任务流、不建票；
	// 在 allows_task_kinds 白名单节点经 PromoteTask 转正。草稿父任务的子任务只能是草稿。
	Draft bool
}

// CreateTask 建任务：正式任务校验当前迭代阶段允许该类型（不变量 5，allows_task_kinds
// 白名单）；草稿（Draft=true）任意阶段可建。编号按父级维度原子分配、同产品同迭代
// （不变量 2）、正式任务实例化任务流。
func (s *Service) CreateTask(ctx context.Context, actor Actor, in CreateTaskInput) (TaskView, error) {
	var out TaskView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		v, err := s.createTaskInTx(ctx, q, actor, in)
		if err != nil {
			return err
		}
		out = v
		return nil
	})
	if err == nil && !out.Draft {
		// 流程记录：每个正式任务在绑定的 project 建票（首次动作时惰性建票）；草稿转正时才建。
		s.recordProcess(taskCreateProcessAction(actor, out.ID, out.Number, out.Title))
	}
	return out, err
}

func (s *Service) createTaskInTx(ctx context.Context, q store.Querier, actor Actor, in CreateTaskInput) (TaskView, error) {
	it, err := store.IterationByID(ctx, q, in.IterationID)
	if err != nil {
		return TaskView{}, wrapNotFound(err, "迭代不存在或不可见")
	}
	mc, err := s.mustView(ctx, q, actor, it.ProductID)
	if err != nil {
		return TaskView{}, err
	}

	// 所属节点（可选）：须是本迭代流程模板里的节点 id；空串 = 未归属任何节点（默认）。
	in.IterationNodeID = strings.TrimSpace(in.IterationNodeID)
	if err := s.validateIterationNode(ctx, q, it, in.IterationNodeID); err != nil {
		return TaskView{}, err
	}

	// 权限：顶层建任务 = 建权限；拆子任务 = 父任务负责人 / owner / pm / admin。
	var parent *store.TaskRow
	if in.ParentTaskID != "" {
		p, err := store.TaskByID(ctx, q, in.ParentTaskID)
		if err != nil {
			return TaskView{}, wrapNotFound(err, "父任务不存在或不可见")
		}
		if p.ProductID != it.ProductID || p.IterationID != it.ID {
			return TaskView{}, Invalid("父任务与迭代不一致（不变量 2：子任务须与父任务同产品同迭代）")
		}
		if err := s.canWorkTaskIn(ctx, q, actor, mc, p); err != nil {
			return TaskView{}, err
		}
		parent = &p
	} else {
		if err := s.canCreateTaskInIteration(ctx, q, actor, mc, it.ID); err != nil {
			return TaskView{}, err
		}
	}

	// 类型缺省 dev；阶段校验（不变量 5）按类型白名单判定。
	kind := in.Kind
	if kind == "" {
		kind = planning.KindDev
	}
	if in.Draft {
		return s.createDraftTaskInTx(ctx, q, actor, in, it, parent, kind)
	}
	if parent != nil && parent.IsDraft {
		return TaskView{}, Invalid("草稿任务「%s」未转正，不能挂正式子任务；请先转正或以草稿拆解", parent.Title)
	}
	if err := s.ensureIterationAllowsKind(ctx, q, it, kind); err != nil {
		return TaskView{}, err
	}

	p, err := store.ProductByID(ctx, q, it.ProductID)
	if err != nil {
		return TaskView{}, err
	}

	// 编号：顶层按产品取号，子任务按父任务取号（原子，永不复用）。
	var number planning.TaskNumber
	if parent == nil {
		seq, err := store.NextCounter(ctx, q, "product:"+it.ProductID+":task")
		if err != nil {
			return TaskView{}, err
		}
		number, err = planning.FormatTaskNumber(p.Key, int(seq))
		if err != nil {
			return TaskView{}, MapError(err)
		}
	} else {
		seq, err := store.NextCounter(ctx, q, "task:"+parent.ID+":child")
		if err != nil {
			return TaskView{}, err
		}
		parentNum := planning.TaskNumber(parent.Number)
		_, seqs, err := parentNum.Parse()
		if err != nil {
			return TaskView{}, MapError(err)
		}
		number, err = planning.FormatTaskNumber(p.Key, append(seqs, int(seq))...)
		if err != nil {
			return TaskView{}, MapError(err)
		}
	}

	// 任务流模板：显式指定 > 继承父任务 > 产品按类型默认 > 产品默认。
	wfID := in.WorkflowID
	if wfID == "" && parent != nil {
		wfID = parent.WorkflowID
	}
	if wfID == "" {
		wfID = p.TaskWorkflowDefaults[string(kind)]
	}
	if wfID == "" {
		wfID = p.DefaultTaskWorkflowID
	}
	wf, err := store.WorkflowByID(ctx, q, wfID)
	if err != nil {
		return TaskView{}, wrapNotFound(err, "任务流模板不存在")
	}
	if wf.Scope != workitem.ScopeTask {
		return TaskView{}, Invalid("模板 %s 不是 task 作用域", wfID)
	}
	if wf.Status == "archived" {
		return TaskView{}, Invalid("模板 %s 已归档", wfID)
	}
	def, err := workflow.ParseJSON(wf.Definition)
	if err != nil {
		return TaskView{}, MapError(err)
	}

	// 领域构造（含拆解不变量：同产品同迭代 / 深度 ≤ 3 / 编号延伸 / bug 不可拆）。
	var parentDom *planning.Task
	if parent != nil {
		pd := parentTaskDomain(*parent)
		parentDom = &pd
	}
	priority := in.Priority
	if priority == "" {
		priority = planning.PriorityNormal
	}
	dom, err := planning.NewTask(s.newID("tsk"), it.ProductID, it.ID, parentDom,
		number, in.Title, kind, priority, wfID)
	if err != nil {
		return TaskView{}, MapError(err)
	}
	dom.IterationNodeID = in.IterationNodeID

	// 计划日期校验（可空；同时设置时 ends_on >= starts_on）。
	if err := planning.ValidateSchedule(timeVal(in.StartsOn), timeVal(in.EndsOn)); err != nil {
		return TaskView{}, MapError(err)
	}
	row := store.TaskRow{
		ID: dom.ID, ProductID: dom.ProductID, IterationID: dom.IterationID,
		ParentID: nil, Number: string(dom.Number), Title: dom.Title, Description: in.Description,
		Kind: dom.Kind, AssigneeID: in.AssigneeID, Priority: dom.Priority,
		WorkflowID: wfID, CreatedBy: actor.UserID,
		IterationNodeID: dom.IterationNodeID,
		StartsOn:        in.StartsOn, EndsOn: in.EndsOn,
	}
	if parent != nil {
		pid := parent.ID
		row.ParentID = &pid
	}
	if err := store.InsertTask(ctx, q, row); err != nil {
		if store.IsDuplicate(err) {
			return TaskView{}, Invalid("任务编号 %s 已存在", number)
		}
		return TaskView{}, err
	}

	// 实例化任务流。
	inst, err := workflow.NewInstance(def, s.Now())
	if err != nil {
		return TaskView{}, MapError(err)
	}
	instID := s.newID("wfi")
	if err := store.InsertInstance(ctx, q, store.InstanceRow{
		ID: instID, WorkflowID: def.ID, WorkflowVersion: def.Version,
		WorkItemType: workitem.ScopeTask, WorkItemID: dom.ID,
		DefinitionJSON: wf.Definition,
	}, inst); err != nil {
		return TaskView{}, err
	}
	if err := store.SetTaskInstance(ctx, q, dom.ID, instID); err != nil {
		return TaskView{}, err
	}

	// 模块关联：子任务默认继承父任务模块（不变量 2：同产品）。
	moduleIDs := in.ModuleIDs
	if parent != nil && len(moduleIDs) == 0 {
		parentMods, err := store.ListTaskModules(ctx, q, parent.ID)
		if err != nil {
			return TaskView{}, err
		}
		for _, m := range parentMods {
			moduleIDs = append(moduleIDs, m.ID)
		}
	}
	for _, mid := range moduleIDs {
		m, err := store.ModuleByID(ctx, q, mid)
		if err != nil {
			return TaskView{}, wrapNotFound(err, "模块不存在或不可见")
		}
		if err := planning.EnsureModuleSameProduct(it.ProductID, m.ProductID); err != nil {
			return TaskView{}, MapError(err)
		}
		if err := store.AddTaskModule(ctx, q, dom.ID, mid); err != nil {
			return TaskView{}, err
		}
	}

	// 任务成员（可选）：初始均为协作成员（member）；跟踪者用 SetTaskMembers 指定。
	// 成员须是产品成员且属于本迭代；负责人单独列示，不重复记为任务成员。
	if len(in.MemberIDs) > 0 {
		seen := map[string]struct{}{}
		for _, uid := range in.MemberIDs {
			if uid == "" || uid == in.AssigneeID {
				continue
			}
			if _, dup := seen[uid]; dup {
				continue
			}
			seen[uid] = struct{}{}
			if err := s.validateTaskMemberIteration(ctx, q, it.ProductID, it.ID, uid); err != nil {
				return TaskView{}, err
			}
			if err := store.UpsertTaskMember(ctx, q, dom.ID, uid, string(planning.TaskRoleMember), actor.UserID); err != nil {
				return TaskView{}, err
			}
		}
	}

	// 指派人存在性。
	if in.AssigneeID != "" {
		if _, err := store.UserByID(ctx, q, in.AssigneeID); err != nil {
			return TaskView{}, wrapNotFound(err, "指派目标成员不存在")
		}
		if err := store.InsertOutbox(ctx, q, "task.assigned", "task", dom.ID,
			map[string]any{"assignee": in.AssigneeID, "number": string(number)}); err != nil {
			return TaskView{}, err
		}
	}

	if err := audit(ctx, q, actor, "task.create", "task", dom.ID,
		map[string]any{"number": string(number), "kind": string(kind), "parentId": in.ParentTaskID,
			"iterationNodeId": in.IterationNodeID}); err != nil {
		return TaskView{}, err
	}
	return TaskView{
		ID: dom.ID, ProductID: dom.ProductID, IterationID: dom.IterationID,
		ParentID: in.ParentTaskID, Number: string(number), Title: dom.Title,
		Description: in.Description, Kind: string(kind), AssigneeID: in.AssigneeID,
		Priority: string(priority), Status: string(planning.TaskOpen), WorkflowID: wfID,
		IterationNodeID: dom.IterationNodeID,
		StartsOn:        taskDateString(in.StartsOn), EndsOn: taskDateString(in.EndsOn),
	}, nil
}

// createDraftTaskInTx 草稿建任务：任意阶段可建（迭代终态除外），不占编号
// （number 存 draft:<id> 占位）、不实例化任务流、不建票、不发指派通知；
// 父任务（如指定）必须是草稿——正式任务的子任务仍受不变量 5 约束。
func (s *Service) createDraftTaskInTx(ctx context.Context, q store.Querier, actor Actor,
	in CreateTaskInput, it store.IterationRow, parent *store.TaskRow, kind planning.TaskKind) (TaskView, error) {
	if it.Status.Terminal() {
		return TaskView{}, Invalid("迭代 %s 已终态，不可再建任务草稿", it.Number)
	}
	var parentDom *planning.Task
	if parent != nil {
		if !parent.IsDraft {
			return TaskView{}, Invalid("正式任务「%s」的子任务须在允许阶段创建，不能以草稿挂接", parent.Title)
		}
		dom, err := s.draftDomainOf(ctx, q, *parent)
		if err != nil {
			return TaskView{}, err
		}
		parentDom = &dom
	}

	p, err := store.ProductByID(ctx, q, it.ProductID)
	if err != nil {
		return TaskView{}, err
	}

	// 任务流模板：草稿只固化模板选择（转正时实例化），解析链与正式任务一致。
	wfID := in.WorkflowID
	if wfID == "" && parent != nil {
		wfID = parent.WorkflowID
	}
	if wfID == "" {
		wfID = p.TaskWorkflowDefaults[string(kind)]
	}
	if wfID == "" {
		wfID = p.DefaultTaskWorkflowID
	}
	wf, err := store.WorkflowByID(ctx, q, wfID)
	if err != nil {
		return TaskView{}, wrapNotFound(err, "任务流模板不存在")
	}
	if wf.Scope != workitem.ScopeTask {
		return TaskView{}, Invalid("模板 %s 不是 task 作用域", wfID)
	}
	if wf.Status == "archived" {
		return TaskView{}, Invalid("模板 %s 已归档", wfID)
	}

	priority := in.Priority
	if priority == "" {
		priority = planning.PriorityNormal
	}
	if err := planning.ValidateSchedule(timeVal(in.StartsOn), timeVal(in.EndsOn)); err != nil {
		return TaskView{}, MapError(err)
	}
	dom, err := planning.NewDraftTask(s.newID("tsk"), it.ProductID, it.ID, parentDom,
		in.Title, kind, priority, wfID)
	if err != nil {
		return TaskView{}, MapError(err)
	}
	dom.IterationNodeID = in.IterationNodeID

	row := store.TaskRow{
		ID: dom.ID, ProductID: dom.ProductID, IterationID: dom.IterationID,
		ParentID: nil, Number: "draft:" + dom.ID, Title: dom.Title, Description: in.Description,
		Kind: dom.Kind, AssigneeID: in.AssigneeID, Priority: dom.Priority,
		WorkflowID: wfID, CreatedBy: actor.UserID, IsDraft: true,
		IterationNodeID: dom.IterationNodeID,
		StartsOn:        in.StartsOn, EndsOn: in.EndsOn,
	}
	if parent != nil {
		pid := parent.ID
		row.ParentID = &pid
	}
	if err := store.InsertTask(ctx, q, row); err != nil {
		return TaskView{}, err
	}

	// 模块关联：草稿子任务默认继承草稿父任务模块（不变量 2：同产品）。
	moduleIDs := in.ModuleIDs
	if parent != nil && len(moduleIDs) == 0 {
		parentMods, err := store.ListTaskModules(ctx, q, parent.ID)
		if err != nil {
			return TaskView{}, err
		}
		for _, m := range parentMods {
			moduleIDs = append(moduleIDs, m.ID)
		}
	}
	for _, mid := range moduleIDs {
		m, err := store.ModuleByID(ctx, q, mid)
		if err != nil {
			return TaskView{}, wrapNotFound(err, "模块不存在或不可见")
		}
		if err := planning.EnsureModuleSameProduct(it.ProductID, m.ProductID); err != nil {
			return TaskView{}, MapError(err)
		}
		if err := store.AddTaskModule(ctx, q, dom.ID, mid); err != nil {
			return TaskView{}, err
		}
	}

	// 任务成员（可选）：初始均为协作成员（member）；跟踪者用 SetTaskMembers 指定。
	// 草稿同样记录成员，转正后即生效；成员须是产品成员且属于本迭代，负责人不重复记为成员。
	if len(in.MemberIDs) > 0 {
		seen := map[string]struct{}{}
		for _, uid := range in.MemberIDs {
			if uid == "" || uid == in.AssigneeID {
				continue
			}
			if _, dup := seen[uid]; dup {
				continue
			}
			seen[uid] = struct{}{}
			if err := s.validateTaskMemberIteration(ctx, q, it.ProductID, it.ID, uid); err != nil {
				return TaskView{}, err
			}
			if err := store.UpsertTaskMember(ctx, q, dom.ID, uid, string(planning.TaskRoleMember), actor.UserID); err != nil {
				return TaskView{}, err
			}
		}
	}

	// 指派人存在性（草稿不发指派通知，转正时随建票一并生效）。
	if in.AssigneeID != "" {
		if _, err := store.UserByID(ctx, q, in.AssigneeID); err != nil {
			return TaskView{}, wrapNotFound(err, "指派目标成员不存在")
		}
	}

	if err := audit(ctx, q, actor, "task.create", "task", dom.ID,
		map[string]any{"kind": string(kind), "parentId": in.ParentTaskID, "draft": true,
			"iterationNodeId": in.IterationNodeID}); err != nil {
		return TaskView{}, err
	}
	return TaskView{
		ID: dom.ID, ProductID: dom.ProductID, IterationID: dom.IterationID,
		ParentID: in.ParentTaskID, Title: dom.Title,
		Description: in.Description, Kind: string(kind), AssigneeID: in.AssigneeID,
		Priority: string(priority), Status: string(planning.TaskStatusDraft), WorkflowID: wfID,
		IterationNodeID: dom.IterationNodeID,
		Draft:           true, StartsOn: taskDateString(in.StartsOn), EndsOn: taskDateString(in.EndsOn),
	}, nil
}

// timeVal 解引用可选时间；nil 返回零值（未设置）。
func timeVal(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// dateOrNil 把零值时间归一化为 nil（表示清空日期），非零值原样保留。
func dateOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	v := t.UTC()
	return &v
}

// draftDomainOf 把草稿任务行还原为领域形态（含沿父链推导的草稿深度）。
func (s *Service) draftDomainOf(ctx context.Context, q store.Querier, t store.TaskRow) (planning.Task, error) {
	depth, err := s.draftDepthOf(ctx, q, t)
	if err != nil {
		return planning.Task{}, err
	}
	dom := planning.Task{
		ID: t.ID, ProductID: t.ProductID, IterationID: t.IterationID,
		Kind: t.Kind, Priority: t.Priority, WorkflowID: t.WorkflowID,
		IterationNodeID: t.IterationNodeID,
		IsDraft:         true, DraftDepth: depth,
	}
	if t.ParentID != nil {
		dom.ParentID = *t.ParentID
	}
	return dom, nil
}

// draftDepthOf 数草稿任务在草稿树中的层级（顶层草稿 = 1；深度上限不变量 1）。
func (s *Service) draftDepthOf(ctx context.Context, q store.Querier, t store.TaskRow) (int, error) {
	depth := 1
	cur := t
	for cur.ParentID != nil {
		p, err := store.TaskByID(ctx, q, *cur.ParentID)
		if err != nil {
			return 0, err
		}
		cur = p
		depth++
	}
	return depth, nil
}

func parentTaskDomain(t store.TaskRow) planning.Task {
	dom := planning.Task{
		ID: t.ID, ProductID: t.ProductID, IterationID: t.IterationID,
		Number: planning.TaskNumber(t.Number), Kind: t.Kind, Priority: t.Priority,
		WorkflowID: t.WorkflowID, IterationNodeID: t.IterationNodeID,
	}
	if t.ParentID != nil {
		dom.ParentID = *t.ParentID
	}
	return dom
}

// validateIterationNode 校验所属节点（不变量 26）：空串表示未归属任何节点；
// 非空时必须是该迭代生命周期模板里的节点 id（按迭代实例快照判定，模板后续改动不影响已有实例）。
func (s *Service) validateIterationNode(ctx context.Context, q store.Querier, it store.IterationRow, nodeID string) error {
	if nodeID == "" {
		return nil
	}
	instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeIteration, it.ID)
	if err != nil {
		return wrapNotFound(err, "迭代流程实例不存在")
	}
	def, err := workflow.ParseJSON(instRow.DefinitionJSON)
	if err != nil {
		return MapError(err)
	}
	return validateIterationNodeInDefinition(def, it, nodeID)
}

// validateIterationNodeInDefinition 是 validateIterationNode 的纯函数部分（便于单测）。
func validateIterationNodeInDefinition(def workflow.Definition, it store.IterationRow, nodeID string) error {
	if nodeID == "" {
		return nil
	}
	if _, ok := def.Node(nodeID); !ok {
		return Invalid("所属节点 %q 不属于迭代 %s 的流程节点", nodeID, it.Number)
	}
	return nil
}

// ensureIterationAllowsKind 强制不变量 5：只在迭代当前节点
// allows_task_kinds 白名单（或 allows_task_creation 语法糖）包含该类型时建任务。
func (s *Service) ensureIterationAllowsKind(ctx context.Context, q store.Querier, it store.IterationRow, kind planning.TaskKind) error {
	instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeIteration, it.ID)
	if err != nil {
		return wrapNotFound(err, "迭代实例不存在")
	}
	states, err := store.ListNodeStates(ctx, q, instRow.ID)
	if err != nil {
		return err
	}
	inst, err := store.RowsToInstance(instRow, states)
	if err != nil {
		return err
	}
	for _, id := range inst.CurrentNodes() {
		if node, ok := inst.Definition.Node(id); ok && node.AllowsTaskKind(string(kind)) {
			return nil
		}
	}
	stage := "（无当前阶段）"
	if cur := inst.CurrentNodes(); len(cur) > 0 {
		if node, ok := inst.Definition.Node(cur[0]); ok {
			stage = node.Name
		}
	}
	return StageNotAllowedTask(stageNodeName(inst), stage, kind,
		inst.AllowedTaskKinds(), inst.TaskKindUnlocksAt(string(kind)))
}

func stageNodeName(inst *workflow.Instance) string {
	if cur := inst.CurrentNodes(); len(cur) > 0 {
		if node, ok := inst.Definition.Node(cur[0]); ok {
			return node.ID
		}
	}
	return ""
}

// DecomposeTask 批量拆子任务（一个事务内逐个取号）。
// 草稿父任务拆出的子任务一律是草稿（父转正时整树转正）；正式父任务保持
// 阶段白名单校验，子任务为正式任务。
func (s *Service) DecomposeTask(ctx context.Context, actor Actor, parentTaskID string, children []CreateTaskInput) ([]TaskView, error) {
	var out []TaskView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		parent, err := store.TaskByID(ctx, q, parentTaskID)
		if err != nil {
			return wrapNotFound(err, "任务不存在或不可见")
		}
		if len(children) == 0 {
			return Invalid("至少提供一个子任务")
		}
		if len(children) > 50 {
			return Invalid("单次拆解上限 50 个子任务")
		}
		for i := range children {
			children[i].ParentTaskID = parentTaskID
			children[i].IterationID = parent.IterationID
			children[i].Draft = parent.IsDraft
			v, err := s.createTaskInTx(ctx, q, actor, children[i])
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return nil
	})
	return out, err
}

// TaskDetail 是任务详情：子树、模块、工作流状态、中止请求、流程记录票。
type TaskDetail struct {
	TaskView
	WorkflowName    string           `json:"workflowName"`
	WorkflowVersion int              `json:"workflowVersion"`
	Children        []TaskView       `json:"children"`
	Modules         []ModuleView     `json:"modules"`
	Members         []TaskMemberView `json:"members"`
	Workflow        *InstanceView    `json:"workflow,omitempty"`
	// CancelRequest 最近一条中止请求（无则空）：待审批时供 owner / pm / admin 裁决。
	CancelRequest *TaskCancelRequestView `json:"cancelRequest,omitempty"`
	// Ticket 任务在流程记录 provider（如 Redmine）上的票；未配置流程记录或尚未建票时为空。
	Ticket *ProcessTicketView `json:"ticket,omitempty"`
	// Permissions 查看人在本任务上的操作权限（前端据此隐藏按钮；后端写入口仍强制校验）。
	Permissions WorkItemPermissions `json:"permissions"`
}

// ProcessTicketView 是流程记录 provider 上的票：票号 + 直达链接（控制台展示连接）。
type ProcessTicketView struct {
	Provider   string `json:"provider"`
	ExternalID string `json:"externalId"`
	URL        string `json:"url,omitempty"`
}

// InstanceView 是实例视图：模板 + 各节点状态 + 终态 + 材料/审批投影
// （console.md「任务详情：节点状态/材料/审批时间线」——M2 起随实例查询返回）。
type InstanceView struct {
	WorkflowID  string          `json:"workflowId"`
	Scope       string          `json:"scope"`
	Nodes       []NodeStateView `json:"nodes"`
	Terminal    string          `json:"terminal,omitempty"` // done / cancelled
	ProgressPct int             `json:"progressPct"`
	Artifacts   []ArtifactView  `json:"artifacts,omitempty"`
	Approvals   []ApprovalView  `json:"approvals,omitempty"`
	// ArtifactHistory 是评审驳回封存的历史轮次文档（单份类型；按轮次分组由控制台依次展示）。
	// 节点详情页用它展示「历史轮次」，默认折叠——只在需要回看时展开。
	ArtifactHistory []ArtifactVersionView `json:"artifactHistory,omitempty"`
	// ApprovalHistory 是材料换版时作废归档的评审意见（含轮次字段，与 ArtifactHistory 同轮配对）。
	ApprovalHistory []ApprovalHistoryView `json:"approvalHistory,omitempty"`
	// Files 是挂在各节点上的文件附件（台账型，不参与评审与门禁；不变量 25）。
	Files []NodeFileView `json:"files,omitempty"`
}

// ArtifactVersionView 是历史材料版本：与 ArtifactView 同形，另带替换时间与替换人。
type ArtifactVersionView struct {
	ArtifactView
	ArtifactID string `json:"artifactId"`
	ReplacedAt string `json:"replacedAt,omitempty"`
	ReplacedBy string `json:"replacedBy,omitempty"`
	// SubmissionID / RoundNo 是该旧版材料所属提交轮次（控制台按轮分组容器）。
	SubmissionID string `json:"submissionId,omitempty"`
	RoundNo      int    `json:"roundNo,omitempty"`
}

// ApprovalHistoryView 是换版归档的评审意见投影：与 ApprovalView 同形，另带轮次与归档信息。
type ApprovalHistoryView struct {
	NodeID       string   `json:"nodeId"`
	Reviewer     string   `json:"reviewerId"`
	Decision     string   `json:"decision"`
	Comment      string   `json:"comment,omitempty"`
	Roles        []string `json:"roles,omitempty"`
	CreatedAt    string   `json:"createdAt"`
	SubmissionID string   `json:"submissionId,omitempty"`
	RoundNo      int      `json:"roundNo,omitempty"`
	ArchivedAt   string   `json:"archivedAt,omitempty"`
	ArchivedBy   string   `json:"archivedBy,omitempty"`
}

// ArtifactView 材料投影：引用元数据，inline 附带内容；snapshot 为提交时点固化的快照（M3）。
type ArtifactView struct {
	ID          string         `json:"id,omitempty"`
	Kind        string         `json:"kind"`
	Provider    string         `json:"provider"`
	URL         string         `json:"url,omitempty"`
	ExternalID  string         `json:"externalId,omitempty"`
	Title       string         `json:"title,omitempty"`
	Summary     string         `json:"summary,omitempty"`
	Content     string         `json:"content,omitempty"`
	NodeID      string         `json:"nodeId"`
	SubmittedBy string         `json:"submittedBy"`
	Snapshot    map[string]any `json:"snapshot,omitempty"`
	// EntryNo 是台账型材料（如会议纪要）在同 (节点, 类型) 内的序号；单份类型恒为 1。
	EntryNo int `json:"entryNo,omitempty"`
	// ExternalPath 是材料在外部系统里的可读路径（面包屑），控制台直接展示：
	//   outline → "CHK-IT1 / 竞品调研 / 报告 v2 · research_report · v2"
	//   git/svn → "chalkline/CHK-IT1/竞品调研/research_report.md"
	// 未分发（inline）时为空。
	ExternalPath string `json:"externalPath,omitempty"`
	// CreatedAt 提交时间（控制台判定「最新成果物」与历史倒序，RFC3339）。
	CreatedAt string `json:"createdAt,omitempty"`
}

// ApprovalView 审批决策投影（按时间升序即审批时间线）。
type ApprovalView struct {
	NodeID    string   `json:"nodeId"`
	Reviewer  string   `json:"reviewerId"`
	Decision  string   `json:"decision"`
	Comment   string   `json:"comment,omitempty"`
	Roles     []string `json:"roles,omitempty"`
	CreatedAt string   `json:"createdAt"`
}

// GetTask 任务详情：产品成员或 admin；含工作流状态与材料/审批（workflow 视图）。
func (s *Service) GetTask(ctx context.Context, actor Actor, id string) (TaskDetail, error) {
	q := s.DB.Q()
	t, err := store.TaskByID(ctx, q, id)
	if err != nil {
		return TaskDetail{}, wrapNotFound(err, "任务不存在或不可见")
	}
	mc, err := s.mustView(ctx, q, actor, t.ProductID)
	if err != nil {
		return TaskDetail{}, err
	}
	detail := TaskDetail{
		TaskView:    s.viewTask(ctx, q, t),
		Children:    []TaskView{},
		Modules:     []ModuleView{},
		Permissions: s.workItemPermissionsOfTask(ctx, q, actor, mc, t),
	}
	detail.WorkflowName, detail.WorkflowVersion = workflowNameVersion(ctx, q, t.WorkflowID)

	children, err := store.ListChildren(ctx, q, id)
	if err != nil {
		return detail, err
	}
	for _, c := range children {
		detail.Children = append(detail.Children, s.viewTask(ctx, q, c))
	}

	mods, err := store.ListTaskModules(ctx, q, id)
	if err != nil {
		return detail, err
	}
	for _, m := range mods {
		detail.Modules = append(detail.Modules, viewModule(m))
	}
	taskMembers, err := store.ListTaskMembers(ctx, q, id)
	if err != nil {
		return detail, err
	}
	detail.Members = make([]TaskMemberView, 0, len(taskMembers))
	for _, m := range taskMembers {
		detail.Members = append(detail.Members, viewTaskMember(m))
	}

	instRow, err := store.InstanceByWorkItem(ctx, q, workitem.ScopeTask, id)
	if err == nil {
		iv, err := s.instanceView(ctx, q, instRow)
		if err == nil {
			detail.Workflow = &iv
		}
	}

	// 中止请求投影：草稿无中止语义，仅正式任务透出。
	if !t.IsDraft {
		if req, err := store.LatestCancelRequestByTask(ctx, q, id); err == nil {
			v := cancelRequestViewOf(req)
			detail.CancelRequest = &v
		}
	}

	// 流程记录票：任务在流程记录 provider（Redmine）上的票号与链接。
	// 未配置流程记录、或尚未发生流程动作（惰性建票）时为空。
	if bindings, err := s.iterationBindings(ctx, q, t.IterationID); err == nil {
		if b, ok := workitem.ProcessBinding(bindings); ok {
			if link, err := store.ExternalLinkBySubject(ctx, q, "task", t.ID, string(b.Provider)); err == nil &&
				link.ExternalID != "" {
				detail.Ticket = &ProcessTicketView{
					Provider: string(b.Provider), ExternalID: link.ExternalID, URL: link.URL,
				}
			}
		}
	}
	return detail, nil
}

// instanceView 组装实例视图（全部节点状态 + 进度）。
func (s *Service) instanceView(ctx context.Context, q store.Querier, instRow store.InstanceRow) (InstanceView, error) {
	states, err := store.ListNodeStates(ctx, q, instRow.ID)
	if err != nil {
		return InstanceView{}, err
	}
	inst, err := store.RowsToInstance(instRow, states)
	if err != nil {
		return InstanceView{}, err
	}
	view := InstanceView{WorkflowID: instRow.WorkflowID, Scope: string(instRow.WorkItemType)}
	for _, n := range inst.Definition.Nodes {
		st, ok := inst.Nodes[n.ID]
		if !ok {
			continue
		}
		v := NodeStateView{ID: n.ID, Name: n.Name, Status: string(st.Status), Version: st.Version}
		if !st.EnteredAt.IsZero() {
			v.EnteredAt = st.EnteredAt.UTC().Format(time.RFC3339)
		}
		if !st.CompletedAt.IsZero() {
			v.CompletedAt = st.CompletedAt.UTC().Format(time.RFC3339)
		}
		view.Nodes = append(view.Nodes, v)
	}
	if outcome, ok := inst.Terminal(); ok {
		view.Terminal = string(outcome)
	}
	passed, total := inst.Progress()
	if total > 0 {
		view.ProgressPct = passed * 100 / total
	}

	// 材料/审批投影：控制台任务详情的审批时间线（M2 console.md 验收项）。
	artifacts, err := store.ListArtifacts(ctx, q, instRow.ID)
	if err != nil {
		return InstanceView{}, err
	}
	for _, a := range artifacts {
		view.Artifacts = append(view.Artifacts, artifactViewOf(a))
	}
	approvals, err := store.ListApprovals(ctx, q, instRow.ID)
	if err != nil {
		return InstanceView{}, err
	}
	for _, d := range approvals {
		roles := make([]string, 0, len(d.Roles))
		for _, r := range d.Roles {
			roles = append(roles, string(r))
		}
		view.Approvals = append(view.Approvals, ApprovalView{
			NodeID: d.NodeID, Reviewer: d.ReviewerID, Decision: string(d.Decision),
			Comment: d.Comment, Roles: roles, CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	versions, err := store.ListArtifactVersions(ctx, q, instRow.ID)
	if err != nil {
		return InstanceView{}, err
	}
	view.ArtifactHistory = artifactVersionViews(versions)
	approvalHistory, err := store.ListApprovalHistory(ctx, q, instRow.ID)
	if err != nil {
		return InstanceView{}, err
	}
	view.ApprovalHistory = approvalHistoryViews(approvalHistory)
	files, err := store.ListNodeFiles(ctx, q, instRow.ID)
	if err != nil {
		return InstanceView{}, err
	}
	for _, f := range files {
		view.Files = append(view.Files, nodeFileViewOf(f,
			nodeFileDownloadURL(instRow.WorkItemType, instRow.WorkItemID, f.ID)))
	}
	return view, nil
}

// approvalHistoryViews 把归档审批行投影为视图（纯函数，可单测）。
func approvalHistoryViews(rows []store.ApprovalHistoryRow) []ApprovalHistoryView {
	out := make([]ApprovalHistoryView, 0, len(rows))
	for _, h := range rows {
		v := ApprovalHistoryView{
			NodeID: h.NodeID, Reviewer: h.ReviewerID, Decision: string(h.Decision),
			Comment: h.Comment, Roles: h.Roles, SubmissionID: h.SubmissionID, RoundNo: h.RoundNo,
			ArchivedBy: h.ArchivedBy,
		}
		if !h.CreatedAt.IsZero() {
			v.CreatedAt = h.CreatedAt.UTC().Format(time.RFC3339)
		}
		if !h.ArchivedAt.IsZero() {
			v.ArchivedAt = h.ArchivedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, v)
	}
	return out
}

// artifactVersionViews 把历史材料行投影为视图（纯函数，可单测）。
func artifactVersionViews(rows []store.ArtifactVersionRow) []ArtifactVersionView {
	out := make([]ArtifactVersionView, 0, len(rows))
	for _, v := range rows {
		vv := ArtifactVersionView{
			ArtifactView: artifactViewOf(store.ArtifactRow{
				ID: v.ArtifactID, InstanceID: v.InstanceID, Ref: v.Ref,
				Snapshot: v.Snapshot, CreatedAt: v.CreatedAt, ExternalPath: v.ExternalPath,
			}),
			ArtifactID: v.ArtifactID,
			ReplacedBy: v.ReplacedBy,
			// 轮次字段随历史版本透出：同轮归档材料稳定分组。
			SubmissionID: v.SubmissionID,
			RoundNo:      v.RoundNo,
		}
		if !v.ReplacedAt.IsZero() {
			vv.ReplacedAt = v.ReplacedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, vv)
	}
	return out
}

// TaskFilter 是任务列表过滤。
type TaskFilter struct {
	ProductID   string
	IterationID string
	AssigneeID  string
	ModuleID    string
}

// ListTasks 任务列表：先过产品可见性，再按条件过滤。
func (s *Service) ListTasks(ctx context.Context, actor Actor, f TaskFilter) ([]TaskView, error) {
	q := s.DB.Q()
	productID := f.ProductID
	if productID == "" {
		// 由迭代或模块反推产品。
		switch {
		case f.IterationID != "":
			it, err := store.IterationByID(ctx, q, f.IterationID)
			if err != nil {
				return nil, wrapNotFound(err, "迭代不存在或不可见")
			}
			productID = it.ProductID
		case f.ModuleID != "":
			m, err := store.ModuleByID(ctx, q, f.ModuleID)
			if err != nil {
				return nil, wrapNotFound(err, "模块不存在或不可见")
			}
			productID = m.ProductID
		case f.AssigneeID != "":
			// 跨产品按负责人过滤：仅返回可见产品的任务。
			return s.listTasksByAssignee(ctx, actor, f.AssigneeID)
		default:
			return nil, Invalid("至少提供 productId / iterationId / moduleId / assigneeId 之一")
		}
	}
	if _, err := s.mustView(ctx, q, actor, productID); err != nil {
		return nil, err
	}

	var rows []store.TaskRow
	var err error
	switch {
	case f.IterationID != "":
		rows, err = store.ListTasksByIteration(ctx, q, f.IterationID, false)
	case f.ModuleID != "":
		rows, err = store.ListTasksByModule(ctx, q, f.ModuleID)
	default:
		// 产品全量：经迭代索引反查不优雅，此处按产品直查。
		rows, err = store.ListTasksByProduct(ctx, q, productID)
	}
	if err != nil {
		return nil, err
	}
	out := make([]TaskView, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, t := range rows {
		ids = append(ids, t.ID)
	}
	terminals, err := store.ListTaskTerminals(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	tset := map[string]planning.TaskStatus{}
	for _, tr := range terminals {
		tset[tr.WorkItemID] = taskStatusOf(tr.TerminalNodeID, tr.DefinitionJSON, tr.Cancelled)
	}
	for _, t := range rows {
		v := s.viewTaskWithoutInstance(t)
		if st, ok := tset[t.ID]; ok {
			v.Status = string(st)
		}
		if f.AssigneeID != "" && (t.IsDraft || t.AssigneeID != f.AssigneeID) {
			continue // 草稿未生效，不计入按负责人的过滤结果
		}
		out = append(out, v)
	}
	if err := attachTaskModules(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) listTasksByAssignee(ctx context.Context, actor Actor, assigneeID string) ([]TaskView, error) {
	q := s.DB.Q()
	// 可见产品集合。
	products, err := store.ListVisibleProducts(ctx, q, actor.UserID, actor.IsAdmin)
	if err != nil {
		return nil, err
	}
	if len(products) == 0 {
		return []TaskView{}, nil
	}
	var out []TaskView
	seen := map[string]bool{}
	for _, p := range products {
		rows, err := store.ListTasksByAssignee(ctx, q, p.ID, assigneeID)
		if err != nil {
			return nil, err
		}
		for _, t := range rows {
			if seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			v := s.viewTask(ctx, q, t)
			out = append(out, v)
		}
	}
	if err := attachTaskModules(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

func attachTaskModules(ctx context.Context, q store.Querier, tasks []TaskView) error {
	ids := make([]string, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	links, err := store.ListTaskModuleLinks(ctx, q, ids)
	if err != nil {
		return err
	}
	modulesByTask := make(map[string][]TaskModuleView, len(tasks))
	for _, link := range links {
		modulesByTask[link.TaskID] = append(modulesByTask[link.TaskID], TaskModuleView{
			ID: link.Module.ID, Name: link.Module.Name, Path: link.Module.Path,
		})
	}
	for i := range tasks {
		tasks[i].Modules = modulesByTask[tasks[i].ID]
	}
	return nil
}

func (s *Service) viewTaskWithoutInstance(t store.TaskRow) TaskView {
	v := TaskView{
		ID: t.ID, ProductID: t.ProductID, IterationID: t.IterationID,
		Number: t.Number, Title: t.Title, Description: t.Description,
		Kind: string(t.Kind), AssigneeID: t.AssigneeID, Priority: string(t.Priority),
		StartsOn: taskDateString(t.StartsOn), EndsOn: taskDateString(t.EndsOn),
		Status: string(planning.TaskOpen), WorkflowID: t.WorkflowID,
		IterationNodeID: t.IterationNodeID,
	}
	if t.ParentID != nil {
		v.ParentID = *t.ParentID
	}
	if t.IsDraft {
		v.Draft = true
		v.Number = ""
		v.Status = string(planning.TaskStatusDraft)
	}
	return v
}

// TaskUpdateInput 任务字段更新（编号/父子/产品/迭代不可变）。
type TaskUpdateInput struct {
	Title       *string
	Description *string
	AssigneeID  *string
	Priority    *planning.Priority
	// ModuleIDs 为 nil 表示不改关联；非 nil（含空切片）整体替换任务×模块关联。
	ModuleIDs *[]string
	// IterationNodeID：nil 表示不改；指向空串表示清空（未归属任何节点）。
	IterationNodeID *string
	// StartsOn / EndsOn：nil 表示不改；指向零值 time.Time 表示清空日期。
	StartsOn *time.Time
	EndsOn   *time.Time
}

// UpdateTask 改任务字段/指派：任务负责人、产品 owner、pm、admin（不变量 4：唯一负责人）。
func (s *Service) UpdateTask(ctx context.Context, actor Actor, id string, in TaskUpdateInput) (TaskView, error) {
	var out TaskView
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		t, err := store.TaskByID(ctx, q, id)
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
		// 所属节点（不变量 26）：nil 不改；空串清空为未归属；非空须是本迭代流程节点。
		var nodeID *string
		if in.IterationNodeID != nil {
			v := strings.TrimSpace(*in.IterationNodeID)
			it, err := store.IterationByID(ctx, q, t.IterationID)
			if err != nil {
				return wrapNotFound(err, "迭代不存在或不可见")
			}
			if err := s.validateIterationNode(ctx, q, it, v); err != nil {
				return err
			}
			nodeID = &v
		}
		// 计划日期：nil 不改；零值清空；改动后（未传的另一端沿用现值）校验顺序。
		nextStarts, nextEnds := t.StartsOn, t.EndsOn
		if in.StartsOn != nil {
			nextStarts = dateOrNil(*in.StartsOn)
		}
		if in.EndsOn != nil {
			nextEnds = dateOrNil(*in.EndsOn)
		}
		if err := planning.ValidateSchedule(timeVal(nextStarts), timeVal(nextEnds)); err != nil {
			return MapError(err)
		}
		if in.AssigneeID != nil && *in.AssigneeID != "" && *in.AssigneeID != t.AssigneeID {
			if _, err := store.UserByID(ctx, q, *in.AssigneeID); err != nil {
				return wrapNotFound(err, "指派目标成员不存在")
			}
			// 草稿未生效，不发指派通知（转正时统一通知）。
			if !t.IsDraft {
				if err := store.InsertOutbox(ctx, q, "task.assigned", "task", id,
					map[string]any{"assignee": *in.AssigneeID, "number": t.Number}); err != nil {
					return err
				}
			}
		}
		if err := store.UpdateTask(ctx, q, id, store.TaskUpdate{
			Title: in.Title, Description: in.Description, AssigneeID: in.AssigneeID, Priority: in.Priority,
			IterationNodeID: nodeID,
			StartsOn:        in.StartsOn, EndsOn: in.EndsOn,
		}); err != nil {
			return err
		}
		// 负责人变更：原负责人转为任务成员；新负责人若原为成员 / 跟踪者则移出成员。
		if in.AssigneeID != nil {
			addMemberID, removeMemberID := planning.PlanTaskAssigneeMemberChange(t.AssigneeID, *in.AssigneeID)
			if addMemberID != "" {
				if err := store.UpsertTaskMember(ctx, q, id, addMemberID, string(planning.TaskRoleMember), actor.UserID); err != nil {
					return err
				}
			}
			if removeMemberID != "" {
				if _, ok, err := store.TaskMemberRoleOf(ctx, q, id, removeMemberID); err != nil {
					return err
				} else if ok {
					if err := store.RemoveTaskMember(ctx, q, id, removeMemberID); err != nil {
						return err
					}
				}
			}
		}
		if in.ModuleIDs != nil {
			if err := s.replaceTaskModules(ctx, q, t.ProductID, id, *in.ModuleIDs); err != nil {
				return err
			}
		}
		var auditPayload map[string]any
		if nodeID != nil {
			auditPayload = map[string]any{"iterationNodeId": *nodeID}
		}
		if err := audit(ctx, q, actor, "task.update", "task", id, auditPayload); err != nil {
			return err
		}
		updated, err := store.TaskByID(ctx, q, id)
		if err != nil {
			return err
		}
		out = s.viewTask(ctx, q, updated)
		return nil
	})
	return out, err
}

// replaceTaskModules 将任务×模块关联整体替换为 moduleIDs（去重）；模块须存在且同产品（不变量 2）。
func (s *Service) replaceTaskModules(ctx context.Context, q store.Querier, productID, taskID string, moduleIDs []string) error {
	wanted := make(map[string]bool, len(moduleIDs))
	for _, mid := range moduleIDs {
		m, err := store.ModuleByID(ctx, q, mid)
		if err != nil {
			return wrapNotFound(err, "模块不存在或不可见")
		}
		if err := planning.EnsureModuleSameProduct(productID, m.ProductID); err != nil {
			return MapError(err)
		}
		wanted[mid] = true
	}
	current, err := store.ListTaskModules(ctx, q, taskID)
	if err != nil {
		return err
	}
	for _, m := range current {
		if !wanted[m.ID] {
			if err := store.RemoveTaskModule(ctx, q, taskID, m.ID); err != nil {
				return err
			}
		}
		delete(wanted, m.ID)
	}
	for mid := range wanted {
		if err := store.AddTaskModule(ctx, q, taskID, mid); err != nil {
			return err
		}
	}
	return nil
}

// DeleteTask 删任务：草稿随意删（整棵草稿子树随外键级联，无实例无历史负担）；
// 正式任务不可删除（不变量 24：转正即留痕，历史不允许静默丢弃）——终止走
// 中止流程（RequestTaskCancel → 审批 → 引擎 Cancel → cancelled 终态）。
// 权限同改任务字段（不变量 4）。
func (s *Service) DeleteTask(ctx context.Context, actor Actor, id string) error {
	return s.DB.WithTx(ctx, func(q store.Querier) error {
		t, err := store.TaskByID(ctx, q, id)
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
		if !t.IsDraft {
			return TaskNotDeletable(
				"正式任务 %s 不可删除（历史保留，不变量 24）；如需终止请发起中止请求，经审批后转为 cancelled",
				t.Number)
		}
		// 草稿子树随 parent_id 外键级联删除；草稿无工作流实例，无需清理实例。
		if err := store.DeleteTask(ctx, q, id); err != nil {
			return wrapNotFound(err, "任务不存在或不可见")
		}
		return audit(ctx, q, actor, "task.delete", "task", id,
			map[string]any{"title": t.Title, "draft": true})
	})
}

// LinkModule 增删任务与模块的关联：任务负责人/pm/owner/admin；模块同产品（不变量 2）。
func (s *Service) LinkModule(ctx context.Context, actor Actor, taskID, moduleID string, add bool) error {
	return s.DB.WithTx(ctx, func(q store.Querier) error {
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
		m, err := store.ModuleByID(ctx, q, moduleID)
		if err != nil {
			return wrapNotFound(err, "模块不存在或不可见")
		}
		if err := planning.EnsureModuleSameProduct(t.ProductID, m.ProductID); err != nil {
			return MapError(err)
		}
		if add {
			if err := store.AddTaskModule(ctx, q, taskID, moduleID); err != nil {
				return err
			}
		} else {
			if err := store.RemoveTaskModule(ctx, q, taskID, moduleID); err != nil {
				return err
			}
		}
		return audit(ctx, q, actor, "task.link_module", "task", taskID,
			map[string]any{"moduleId": moduleID, "add": add})
	})
}

// iterationFromRow 存储行 → 领域迭代。
func iterationFromRow(it store.IterationRow) planning.Iteration {
	return planning.Iteration{
		ID: it.ID, ProductID: it.ProductID, Name: it.Name, Goal: it.Goal,
		Number: planning.IterationNumber(it.Number), StartsOn: it.StartsOn, EndsOn: it.EndsOn,
		Status: it.Status, WorkflowID: it.WorkflowID,
	}
}
