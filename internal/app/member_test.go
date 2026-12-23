package app

import (
	"context"
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// TestRolesCanApproveAnyGate 校验 CanApprove 计算：命中任一节点门禁 roles 即可（含 tm），
// 未命中任何门禁角色的成员为 false。
func TestRolesCanApproveAnyGate(t *testing.T) {
	def := workflow.Definition{
		Nodes: []workflow.Node{
			{ID: "spec", Gate: &workitem.Gate{Approvals: 1, Roles: []identity.Role{identity.RoleReviewer}}},
			{ID: "test", Gate: &workitem.Gate{Approvals: 1, Roles: []identity.Role{identity.RoleTM}}},
			{ID: "build"},
		},
	}
	if !rolesCanApproveAnyGate(identity.Roles{identity.RoleTM}, def) {
		t.Fatal("tm 应命中测试门禁角色")
	}
	if !rolesCanApproveAnyGate(identity.Roles{identity.RoleAdmin}, def) {
		t.Fatal("admin 恒可审批")
	}
	if rolesCanApproveAnyGate(identity.Roles{identity.RoleDev}, def) {
		t.Fatal("dev 未命中任何门禁角色，不应可审批")
	}
}

func TestWorkItemMemberInfo(t *testing.T) {
	// 任务级 watcher：仅订阅邮件（2026-12 权限模型），不影响读写。
	if !(workItemMemberInfo{TaskRole: planning.TaskRoleWatcher}.isNotificationOnly()) {
		t.Fatal("任务跟踪者应为仅订阅标记")
	}
	if (workItemMemberInfo{TaskRole: planning.TaskRoleMember}).isNotificationOnly() {
		t.Fatal("任务成员不是订阅标记")
	}
	// 迭代成员（pm/tm/dev/test）视为协作成员。
	for _, r := range []planning.IterationMemberRole{
		planning.IterationRolePM, planning.IterationRoleTM, planning.IterationRoleDev, planning.IterationRoleTest,
	} {
		if !(workItemMemberInfo{IterationRole: r}).isMember() {
			t.Fatalf("迭代角色 %q 应为协作成员", r)
		}
	}
	if (workItemMemberInfo{IterationRole: planning.IterationRoleWatcher}).isMember() {
		t.Fatal("迭代跟踪者不应为协作成员")
	}
	// 纯任务成员身份不提供迭代级写权限。
	if (workItemMemberInfo{TaskRole: planning.TaskRoleMember}).isMember() {
		t.Fatal("纯任务成员不应视为迭代协作成员")
	}
	if (workItemMemberInfo{}).isMember() || (workItemMemberInfo{}).isNotificationOnly() {
		t.Fatal("无成员身份不应视为成员或订阅标记")
	}
}

// notifyAudiences 覆盖：迭代创建事件通知产品全体成员，其余事件通知工作项成员
// （任务事件 = 任务成员含跟踪者 + 迭代 PM；迭代事件 = 迭代全部成员）。
func TestNotifyAudiencesAllIncludeMembers(t *testing.T) {
	for event, aud := range notifyAudiences {
		if event == "iteration.created" {
			if !aud.ProductMembers {
				t.Fatal("迭代创建事件应通知产品全体成员")
			}
			continue
		}
		if !aud.Members {
			t.Fatalf("事件 %s 应向工作项成员发送（含 PM / 跟踪者）", event)
		}
	}
}

// TestNotifyMemberIDsSkipsMissingTask 非任务/迭代主体不触发成员查询（提前返回）。
func TestNotifyMemberIDsSkipsMissingTask(t *testing.T) {
	// 仅测试提前返回分支：无数据库不应触发查询。
	s := &Service{}
	got, err := s.notifyMemberIDs(context.Background(), nil, "unknown", "id_1")
	if err != nil || got != nil {
		t.Fatalf("非工作项类型应返回空: %v %v", got, err)
	}
}

var _ = store.MemberAssignmentRow{}
