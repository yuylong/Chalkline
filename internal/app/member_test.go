package app

import (
	"context"
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/store"
)

func TestWorkItemMemberInfo(t *testing.T) {
	// watcher 在任务或迭代任一层级都只读。
	if !(workItemMemberInfo{TaskRole: planning.TaskRoleWatcher}.isWatcher()) {
		t.Fatal("任务跟踪者应为只读")
	}
	if !(workItemMemberInfo{IterationRole: planning.IterationRoleWatcher}.isWatcher()) {
		t.Fatal("迭代跟踪者应为只读")
	}
	if (workItemMemberInfo{TaskRole: planning.TaskRoleMember}).isWatcher() {
		t.Fatal("任务成员不应为跟踪者")
	}
	// 任务成员（member）或迭代成员（pm/dev/test）视为协作成员。
	if !(workItemMemberInfo{TaskRole: planning.TaskRoleMember}).isMember() {
		t.Fatal("任务成员应为协作成员")
	}
	for _, r := range []planning.IterationMemberRole{
		planning.IterationRolePM, planning.IterationRoleDev, planning.IterationRoleTest,
	} {
		if !(workItemMemberInfo{IterationRole: r}).isMember() {
			t.Fatalf("迭代角色 %q 应为协作成员", r)
		}
	}
	if (workItemMemberInfo{IterationRole: planning.IterationRoleWatcher}).isMember() {
		t.Fatal("迭代跟踪者不应为协作成员")
	}
	if (workItemMemberInfo{}).isMember() || (workItemMemberInfo{}).isWatcher() {
		t.Fatal("无成员身份不应视为成员或跟踪者")
	}
}

// notifyAudiences 覆盖：迭代创建事件通知产品全体成员，其余事件通知工作项成员（含跟踪者）。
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
