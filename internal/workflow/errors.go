package workflow

import (
	"errors"
	"fmt"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

// 引擎错误与 docs/domain/mcp.md 错误码一一对应；
// HTTP 层（internal/api/apierr）负责映射为 {error:{code,message,details,hint,docs}}。
var (
	// ErrNotReady 前驱节点未完成时调 start_step（NOT_READY / 409）。
	ErrNotReady = errors.New("前驱节点未全部通过，节点不可开始")
	// ErrGateBlocked 门禁未满足时调 submit_step（GATE_BLOCKED / 409）。
	ErrGateBlocked = errors.New("节点门禁未满足")
	// ErrInvalidTransition 节点状态不允许该操作（INVALID_TRANSITION / 409）。
	ErrInvalidTransition = errors.New("节点当前状态不允许该操作")
	// ErrStateConflict 节点状态已被并发修改，乐观锁冲突（STATE_CONFLICT / 409）。
	ErrStateConflict = errors.New("节点状态已被并发修改，请刷新后重试")
	// ErrArtifactMissing 提交时缺必需材料（ARTIFACT_MISSING / 422）。
	ErrArtifactMissing = errors.New("提交缺少门禁必需的材料")
	// ErrNodeNotFound 节点不存在于模板（NOT_FOUND / 404）。
	ErrNodeNotFound = errors.New("节点不存在")
)

// ArtifactMissingError 携带缺失材料与节点，供 app 层组装 ARTIFACT_MISSING 的 hint / details。
type ArtifactMissingError struct {
	NodeID  string
	Missing []workitem.ArtifactKind
}

func (e *ArtifactMissingError) Error() string {
	return fmt.Sprintf("%s: 节点 %s 缺少 %v", ErrArtifactMissing, e.NodeID, e.Missing)
}

func (e *ArtifactMissingError) Unwrap() error { return ErrArtifactMissing }

// GateBlockedReason 是收口类门禁阻塞原因。
type GateBlockedReason string

const (
	// GateBlockedChildrenIncomplete 终态节点需全部子任务完成。
	GateBlockedChildrenIncomplete GateBlockedReason = "children_incomplete"
	// GateBlockedIterationTasksOpen 节点需迭代下全部任务终结。
	GateBlockedIterationTasksOpen GateBlockedReason = "iteration_tasks_incomplete"
	// GateBlockedAssignedTasksIncomplete 节点需归属该节点的任务全部终结（不变量 26）。
	GateBlockedAssignedTasksIncomplete GateBlockedReason = "assigned_tasks_incomplete"
)

// GateBlockedError 携带节点与阻塞原因，供 app 层组装 GATE_BLOCKED 的 hint / details。
type GateBlockedError struct {
	NodeID string
	Reason GateBlockedReason
	// OpenTasks 是归属任务未终结数量（GateBlockedAssignedTasksIncomplete 专用）。
	OpenTasks int
}

func (e *GateBlockedError) Error() string {
	switch e.Reason {
	case GateBlockedChildrenIncomplete:
		return fmt.Sprintf("%s: 节点 %s 需全部子任务 done 后才可提交", ErrGateBlocked, e.NodeID)
	case GateBlockedIterationTasksOpen:
		return fmt.Sprintf("%s: 节点 %s 需迭代下全部任务终结后才可提交", ErrGateBlocked, e.NodeID)
	case GateBlockedAssignedTasksIncomplete:
		return fmt.Sprintf("%s: 节点 %s 还有 %d 个归属任务未终结，需全部 done / cancelled 后才可提交",
			ErrGateBlocked, e.NodeID, e.OpenTasks)
	default:
		return fmt.Sprintf("%s: 节点 %s 门禁未满足", ErrGateBlocked, e.NodeID)
	}
}

func (e *GateBlockedError) Unwrap() error { return ErrGateBlocked }
