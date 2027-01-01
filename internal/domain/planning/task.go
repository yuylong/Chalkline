package planning

import (
	"fmt"
	"time"
)

// TaskKind 是任务类型。调研、设计、测试、总结不是编码任务的附属品，
// 而是独立类型，各有自己的流程与必交材料（docs/domain/model.md）。
type TaskKind string

const (
	KindResearch TaskKind = "research"
	KindDesign   TaskKind = "design"
	KindDev      TaskKind = "dev"
	KindTest     TaskKind = "test"
	KindOps      TaskKind = "ops"
	KindSummary  TaskKind = "summary"
	// KindBug 是测试/使用中发现的缺陷。bug 只能作为一级任务挂在迭代下，
	// 不可拆解；修复走「缺陷修复」模板，回归验证后终结（docs/domain/model.md）。
	KindBug TaskKind = "bug"
)

func (k TaskKind) Valid() bool {
	switch k {
	case KindResearch, KindDesign, KindDev, KindTest, KindOps, KindSummary, KindBug:
		return true
	}
	return false
}

// Priority 是任务优先级。
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityNormal Priority = "normal"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

func (p Priority) Valid() bool {
	switch p {
	case PriorityLow, PriorityNormal, PriorityHigh, PriorityUrgent:
		return true
	}
	return false
}

// TaskStatus 是任务业务状态。它是工作流节点状态的投影，由工作流终态驱动，
// 任何入口不得直接 UPDATE（AGENT.md 红线 1）。
type TaskStatus string

const (
	TaskOpen      TaskStatus = "open"
	TaskDone      TaskStatus = "done"
	TaskCancelled TaskStatus = "cancelled"
	// TaskStatusDraft 草稿任务：不是工作流终态投影，是 tasks.is_draft 列的投影
	// （草稿无工作流实例）；转正后回到 open。
	TaskStatusDraft TaskStatus = "draft"
)

// Terminal 报告任务是否已终结；不变量 9 / 10 的「终结」即 done / cancelled。
func (s TaskStatus) Terminal() bool { return s == TaskDone || s == TaskCancelled }

// Task 是工作项，挂在迭代下、关联模块，支持多级拆解，有唯一负责人。
type Task struct {
	ID          string
	ProductID   string
	IterationID string
	ParentID    string // 为空即顶层任务；父子关系不可变（不变量 3）
	Number      TaskNumber
	Title       string
	Description string
	Kind        TaskKind
	AssigneeID  string // 唯一负责人，可为空（待认领）
	Priority    Priority
	Status      TaskStatus
	WorkflowID  string // 子任务默认继承父任务模板，可按 kind 覆盖
	// IterationNodeID 是任务归属的迭代生命周期节点 id（单值、可选；空串 = 未归属任何节点）。
	// 归属节点须存在，节点通过要求归属任务全部终结（不变量 26）。
	IterationNodeID string
	CreatedAt       time.Time
	// StartsOn / EndsOn 是任务计划起止日期（可空；零值表示未设置）。
	StartsOn time.Time
	EndsOn   time.Time
	// IsDraft 草稿任务：任意阶段可建，不占编号、不实例化任务流、不建票；
	// 只能在迭代 allows_task_kinds 白名单节点转正（PromoteTask），草稿可随意删除。
	IsDraft bool
	// DraftDepth 草稿树深度（顶层草稿 = 1）：草稿无编号，深度不能用编号推导；
	// 正式任务不用此字段。
	DraftDepth int
}

// NewTask 构造并校验任务。parent 非空时强制：同产品、同迭代、深度上限、编号层级匹配（不变量 2）。
func NewTask(id, productID, iterationID string, parent *Task, number TaskNumber, title string,
	kind TaskKind, priority Priority, workflowID string) (Task, error) {
	t := Task{ID: id, ProductID: productID, IterationID: iterationID, Number: number,
		Title: title, Kind: kind, Priority: priority, Status: TaskOpen, WorkflowID: workflowID}
	if parent != nil {
		t.ParentID = parent.ID
		if err := ensureDecomposable(parent, &t); err != nil {
			return Task{}, err
		}
	}
	if err := t.Validate(); err != nil {
		return Task{}, err
	}
	return t, nil
}

// NewDraftTask 构造草稿任务：任意迭代阶段可建，不占编号（转正时才取号）、
// 不实例化任务流、不建票。父任务非空时必须也是草稿——正式任务的子任务
// 仍须在 allows_task_kinds 白名单节点创建（不变量 5）；父草稿转正时整树转正。
func NewDraftTask(id, productID, iterationID string, parent *Task, title string,
	kind TaskKind, priority Priority, workflowID string) (Task, error) {
	t := Task{ID: id, ProductID: productID, IterationID: iterationID,
		Title: title, Kind: kind, Priority: priority, Status: TaskOpen,
		WorkflowID: workflowID, IsDraft: true, DraftDepth: 1}
	if parent != nil {
		if !parent.IsDraft {
			return Task{}, fmt.Errorf("%w: 正式任务 %s 的子任务须在允许阶段创建，不能以草稿挂接", ErrValidation, parent.Number)
		}
		t.ParentID = parent.ID
		t.DraftDepth = parent.DraftDepth + 1
		if err := ensureDraftDecomposable(parent, &t); err != nil {
			return Task{}, err
		}
	}
	if err := t.Validate(); err != nil {
		return Task{}, err
	}
	return t, nil
}

// ensureDraftDecomposable 草稿拆解规则：与正式拆解同源的产品/迭代/bug/深度约束，
// 编号层级匹配留到转正取号时自然满足（草稿无编号）。
func ensureDraftDecomposable(parent *Task, child *Task) error {
	if parent.Kind == KindBug {
		return fmt.Errorf("%w: bug 任务不可拆解，缺陷修复是原子工作", ErrValidation)
	}
	if child.Kind == KindBug {
		return fmt.Errorf("%w: bug 只能作为一级任务，不可挂为子任务", ErrValidation)
	}
	if parent.ProductID != child.ProductID {
		return fmt.Errorf("%w: 子任务与父任务必须同产品（不变量 2）", ErrValidation)
	}
	if parent.IterationID != child.IterationID {
		return fmt.Errorf("%w: 子任务与父任务必须同迭代，跨迭代需新建一级任务", ErrValidation)
	}
	if parent.DraftDepth >= MaxTaskDepth {
		return fmt.Errorf("%w: 父草稿已在第 %d 层，不可再拆（上限 %d）",
			ErrValidation, parent.DraftDepth, MaxTaskDepth)
	}
	return nil
}

// ValidateSchedule 校验任务计划起止日期：均可为空（零值）；同时设置时 ends_on 不得早于 starts_on。
func ValidateSchedule(startsOn, endsOn time.Time) error {
	if !startsOn.IsZero() && !endsOn.IsZero() && endsOn.Before(startsOn) {
		return fmt.Errorf("%w: ends_on 早于 starts_on", ErrValidation)
	}
	return nil
}

// SetSchedule 设置任务计划起止日期（可只设一端或清空为零值），并校验先后顺序。
func (t *Task) SetSchedule(startsOn, endsOn time.Time) error {
	if err := ValidateSchedule(startsOn, endsOn); err != nil {
		return err
	}
	t.StartsOn = startsOn
	t.EndsOn = endsOn
	return nil
}

// Promote 草稿转正：分配正式编号，自此编号不可变（不变量 3）、任务不可再随意删除。
func (t *Task) Promote(number TaskNumber) error {
	if !t.IsDraft {
		return fmt.Errorf("%w: 仅草稿任务可转正", ErrValidation)
	}
	if err := number.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrValidation, err)
	}
	t.Number = number
	t.IsDraft = false
	return nil
}

// ensureDecomposable 强制任务拆解规则：子任务必须与父任务同产品、同迭代，
// 深度 ≤ 3，且编号必须是父编号向下延伸一级。bug 不可拆解、只能作为一级任务。
func ensureDecomposable(parent *Task, child *Task) error {
	if parent.Kind == KindBug {
		return fmt.Errorf("%w: bug 任务 %s 不可拆解，缺陷修复是原子工作", ErrValidation, parent.Number)
	}
	if child.Kind == KindBug {
		return fmt.Errorf("%w: bug 只能作为一级任务，不可挂为子任务", ErrValidation)
	}
	if parent.ProductID != child.ProductID {
		return fmt.Errorf("%w: 子任务与父任务必须同产品（不变量 2）", ErrValidation)
	}
	if parent.IterationID != child.IterationID {
		return fmt.Errorf("%w: 子任务与父任务必须同迭代，跨迭代需新建一级任务", ErrValidation)
	}
	parentDepth, err := parent.Number.Depth()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrValidation, err)
	}
	if parentDepth >= MaxTaskDepth {
		return fmt.Errorf("%w: 父任务 %s 已在第 %d 层，不可再拆（上限 %d）",
			ErrValidation, parent.Number, parentDepth, MaxTaskDepth)
	}
	if err := childNumberExtendsParent(parent.Number, child.Number); err != nil {
		return fmt.Errorf("%w: %w", ErrValidation, err)
	}
	return nil
}

// childNumberExtendsParent 校验子编号是父编号追加一级序号。
func childNumberExtendsParent(parent, child TaskNumber) error {
	pk, pseqs, err := parent.Parse()
	if err != nil {
		return err
	}
	ck, cseqs, err := child.Parse()
	if err != nil {
		return err
	}
	if pk != ck {
		return fmt.Errorf("子编号 %s 与父编号 %s 产品 key 不一致", child, parent)
	}
	if len(cseqs) != len(pseqs)+1 {
		return fmt.Errorf("子编号 %s 应为父编号 %s 追加一级", child, parent)
	}
	for i := range pseqs {
		if pseqs[i] != cseqs[i] {
			return fmt.Errorf("子编号 %s 与父编号 %s 前缀不匹配", child, parent)
		}
	}
	return nil
}

// Validate 检查字段级不变量。草稿无编号（转正时才取号），跳过编号校验。
func (t Task) Validate() error {
	if t.ID == "" || t.ProductID == "" || t.IterationID == "" {
		return fmt.Errorf("%w: id、product_id、iteration_id 均不可为空", ErrValidation)
	}
	if !t.IsDraft {
		if err := t.Number.Validate(); err != nil {
			return fmt.Errorf("%w: %w", ErrValidation, err)
		}
	}
	if t.Title == "" {
		return fmt.Errorf("%w: title 为空", ErrValidation)
	}
	if !t.Kind.Valid() {
		return fmt.Errorf("%w: 未知任务类型 %q", ErrValidation, t.Kind)
	}
	if !t.Priority.Valid() {
		return fmt.Errorf("%w: 未知优先级 %q", ErrValidation, t.Priority)
	}
	if err := ValidateSchedule(t.StartsOn, t.EndsOn); err != nil {
		return err
	}
	return nil
}

// Reassign 转派负责人。移除成员前其未终结任务必须转派（不变量 17）。
func (t *Task) Reassign(assigneeID string) error {
	if t.Status.Terminal() {
		return fmt.Errorf("%w: 已终结任务不可转派", ErrValidation)
	}
	if assigneeID == "" {
		return fmt.Errorf("%w: 转派目标为空", ErrValidation)
	}
	t.AssigneeID = assigneeID
	return nil
}

// EnsureChildrenDone 强制不变量 9：任务进入终态前全部子任务必须终结
// （done，或经中止流程 cancelled——已放弃的子工作不阻塞父任务收口；
// 可由模板 require_children_done 关闭）。
func EnsureChildrenDone(children []Task, required bool) error {
	if !required {
		return nil
	}
	for _, c := range children {
		if c.Status != TaskDone && c.Status != TaskCancelled {
			return fmt.Errorf("%w: 子任务 %s 尚未终结，父任务不可进入终态（不变量 9）",
				ErrValidation, c.Number)
		}
	}
	return nil
}

// EnsureIterationClosedCleanly 强制不变量 10：迭代进入终态前，
// 其下未终结任务必须显式转移或取消，不允许静默丢弃。
func EnsureIterationClosedCleanly(tasks []Task) error {
	for _, t := range tasks {
		if !t.Status.Terminal() {
			return fmt.Errorf("%w: 任务 %s 未终结，需显式转移或取消（不变量 10）",
				ErrValidation, t.Number)
		}
	}
	return nil
}

// TaskModuleLink 是任务与模块的多对多关联（一个任务可跨多个模块）。
type TaskModuleLink struct {
	TaskID   string
	ModuleID string
}

// EnsureModuleSameProduct 强制不变量 2：TaskModule 中的模块必须与任务同产品。
func EnsureModuleSameProduct(taskProductID, moduleProductID string) error {
	if taskProductID != moduleProductID {
		return fmt.Errorf("%w: 模块与任务必须同产品（不变量 2）", ErrValidation)
	}
	return nil
}
