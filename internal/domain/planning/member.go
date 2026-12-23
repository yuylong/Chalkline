package planning

import "fmt"

// IterationMemberRole 是迭代级人员角色（docs/domain/model.md「Iteration 成员」）。
// pm：迭代 PM（管理本迭代成员、建任务、推进阶段）；
// tm：测试经理（与 PM 同管理权限，负责测试类门禁审批）；
// dev：开发；test：测试；watcher：跟踪者（访客权限，只读、不可写、不可审批）。
type IterationMemberRole string

const (
	IterationRolePM      IterationMemberRole = "pm"
	IterationRoleDev     IterationMemberRole = "dev"
	IterationRoleTest    IterationMemberRole = "test"
	IterationRoleTM      IterationMemberRole = "tm"
	IterationRoleWatcher IterationMemberRole = "watcher"
)

func (r IterationMemberRole) Valid() bool {
	switch r {
	case IterationRolePM, IterationRoleDev, IterationRoleTest, IterationRoleTM, IterationRoleWatcher:
		return true
	}
	return false
}

// ManagesIteration 报告该迭代角色是否具备 PM 级管理权：迭代 PM 与测试经理（tm）。
func (r IterationMemberRole) ManagesIteration() bool {
	return r == IterationRolePM || r == IterationRoleTM
}

// CanWrite 报告该迭代角色是否具备写权限：watcher 为访客（只读），其余可参与推进。
func (r IterationMemberRole) CanWrite() bool { return r != IterationRoleWatcher }

// TaskMemberRole 是任务级人员角色（docs/domain/model.md「Task 成员」）：
// member：协作成员；watcher：跟踪者——只订阅进展邮件，不影响读写权限
// （任务的编辑 / 推进 / 审批资格由负责人、迭代成员与产品角色决定）。
type TaskMemberRole string

const (
	TaskRoleMember  TaskMemberRole = "member"
	TaskRoleWatcher TaskMemberRole = "watcher"
)

func (r TaskMemberRole) Valid() bool { return r == TaskRoleMember || r == TaskRoleWatcher }

// CanWrite 报告该任务角色是否具备写权限：任务成员均不限制写权限——
// 任务级 watcher 只是订阅标记，权限收敛在迭代成员 / 负责人 / 产品角色上。
func (r TaskMemberRole) CanWrite() bool { return true }

// IterationMember 是迭代成员分配（纯领域形态，不依赖存储）。
type IterationMember struct {
	UserID string
	Role   IterationMemberRole
}

// TaskMember 是任务成员分配（纯领域形态）。
type TaskMember struct {
	UserID string
	Role   TaskMemberRole
}

// ValidateIterationMembers 校验迭代成员列表：用户非空且不重复、角色合法。
func ValidateIterationMembers(members []IterationMember) error {
	seen := make(map[string]struct{}, len(members))
	for _, m := range members {
		if m.UserID == "" {
			return fmt.Errorf("%w: 迭代成员 user_id 不可为空", ErrValidation)
		}
		if !m.Role.Valid() {
			return fmt.Errorf("%w: 迭代成员角色 %q 非法（可选 pm / dev / test / tm / watcher）", ErrValidation, m.Role)
		}
		if _, dup := seen[m.UserID]; dup {
			return fmt.Errorf("%w: 迭代成员 %s 重复指定", ErrValidation, m.UserID)
		}
		seen[m.UserID] = struct{}{}
	}
	return nil
}

// ValidateTaskMembers 校验任务成员列表：用户非空且不重复、角色合法。
func ValidateTaskMembers(members []TaskMember) error {
	seen := make(map[string]struct{}, len(members))
	for _, m := range members {
		if m.UserID == "" {
			return fmt.Errorf("%w: 任务成员 user_id 不可为空", ErrValidation)
		}
		if !m.Role.Valid() {
			return fmt.Errorf("%w: 任务成员角色 %q 非法（可选 member / watcher）", ErrValidation, m.Role)
		}
		if _, dup := seen[m.UserID]; dup {
			return fmt.Errorf("%w: 任务成员 %s 重复指定", ErrValidation, m.UserID)
		}
		seen[m.UserID] = struct{}{}
	}
	return nil
}

// PlanTaskAssigneeMemberChange 计算任务负责人变更引发的成员变动：原负责人转为成员，
// 新负责人若原为成员或跟踪者则移出成员（转为负责人）。两人相同或为空时对应项为空。
func PlanTaskAssigneeMemberChange(oldAssigneeID, newAssigneeID string) (addMemberID, removeMemberID string) {
	if oldAssigneeID == newAssigneeID {
		return "", ""
	}
	if oldAssigneeID != "" {
		addMemberID = oldAssigneeID
	}
	if newAssigneeID != "" {
		removeMemberID = newAssigneeID
	}
	return addMemberID, removeMemberID
}

// EnsureIterationPMMember 保证迭代至少有一位 PM：成员列表里没有 pm 时把创建人
// 加入（或把创建人已有角色提升）为 pm。返回新的列表，不修改入参。
func EnsureIterationPMMember(createdBy string, members []IterationMember) []IterationMember {
	out := make([]IterationMember, len(members))
	copy(out, members)
	for _, m := range out {
		if m.Role == IterationRolePM {
			return out
		}
	}
	if createdBy == "" {
		return out
	}
	for i := range out {
		if out[i].UserID == createdBy {
			out[i].Role = IterationRolePM
			return out
		}
	}
	return append(out, IterationMember{UserID: createdBy, Role: IterationRolePM})
}

// EnsureIterationPMRetained 保证迭代至少保留一位 PM：整组替换成员时若没有任何 pm
// 角色则拒绝（防误清空）。空成员列表在无剩余时同样拒绝。
func EnsureIterationPMRetained(members []IterationMember) error {
	for _, m := range members {
		if m.Role == IterationRolePM {
			return nil
		}
	}
	return fmt.Errorf("%w: 迭代至少需要保留一位 PM", ErrValidation)
}
