package planning

import "testing"

func TestIterationMemberRole(t *testing.T) {
	for _, r := range []IterationMemberRole{IterationRolePM, IterationRoleDev, IterationRoleTest, IterationRoleTM, IterationRoleWatcher} {
		if !r.Valid() {
			t.Fatalf("角色 %q 应合法", r)
		}
	}
	if IterationMemberRole("guest").Valid() {
		t.Fatal("未知角色不应合法")
	}
	if IterationRoleWatcher.CanWrite() {
		t.Fatal("watcher 应为只读")
	}
	for _, r := range []IterationMemberRole{IterationRolePM, IterationRoleDev, IterationRoleTest, IterationRoleTM} {
		if !r.CanWrite() {
			t.Fatalf("%q 应可写", r)
		}
	}
	for _, r := range []IterationMemberRole{IterationRolePM, IterationRoleTM} {
		if !r.ManagesIteration() {
			t.Fatalf("%q 应具备 PM 级管理权", r)
		}
	}
	for _, r := range []IterationMemberRole{IterationRoleDev, IterationRoleTest, IterationRoleWatcher} {
		if r.ManagesIteration() {
			t.Fatalf("%q 不应具备管理权", r)
		}
	}
}

func TestTaskMemberRole(t *testing.T) {
	if !TaskRoleMember.Valid() || !TaskRoleWatcher.Valid() {
		t.Fatal("member / watcher 应合法")
	}
	if TaskMemberRole("pm").Valid() {
		t.Fatal("未知任务成员角色不应合法")
	}
	// 任务级 watcher 只是邮件订阅标记，不限制写权限（权限收敛在迭代成员 / 负责人 / 产品角色）。
	if !TaskRoleWatcher.CanWrite() || !TaskRoleMember.CanWrite() {
		t.Fatal("任务级成员角色均不应限制写权限")
	}
}

func TestValidateIterationMembers(t *testing.T) {
	if err := ValidateIterationMembers([]IterationMember{
		{UserID: "usr_1", Role: IterationRolePM},
		{UserID: "usr_2", Role: IterationRoleWatcher},
	}); err != nil {
		t.Fatalf("合法成员列表不应报错: %v", err)
	}
	if err := ValidateIterationMembers([]IterationMember{{UserID: "", Role: IterationRolePM}}); err == nil {
		t.Fatal("空 user_id 应报错")
	}
	if err := ValidateIterationMembers([]IterationMember{{UserID: "usr_1", Role: "bogus"}}); err == nil {
		t.Fatal("非法角色应报错")
	}
	if err := ValidateIterationMembers([]IterationMember{
		{UserID: "usr_1", Role: IterationRolePM},
		{UserID: "usr_1", Role: IterationRoleDev},
	}); err == nil {
		t.Fatal("重复成员应报错")
	}
}

func TestEnsureIterationPMMember(t *testing.T) {
	// 创建人自动补为 PM（列表里没有 pm）。
	got := EnsureIterationPMMember("usr_creator", []IterationMember{
		{UserID: "usr_2", Role: IterationRoleDev},
	})
	if len(got) != 2 || got[1].UserID != "usr_creator" || got[1].Role != IterationRolePM {
		t.Fatalf("应追加创建人为 PM: %+v", got)
	}
	// 创建人已在列表中但角色不是 pm：提升为 pm。
	got = EnsureIterationPMMember("usr_creator", []IterationMember{
		{UserID: "usr_creator", Role: IterationRoleWatcher},
	})
	if len(got) != 1 || got[0].Role != IterationRolePM {
		t.Fatalf("创建人应被提升为 PM: %+v", got)
	}
	// 已有 pm 时不改动。
	got = EnsureIterationPMMember("usr_creator", []IterationMember{
		{UserID: "usr_pm", Role: IterationRolePM},
	})
	if len(got) != 1 || got[0].UserID != "usr_pm" {
		t.Fatalf("已有 PM 不应改动: %+v", got)
	}
}

func TestEnsureIterationPMRetained(t *testing.T) {
	if err := EnsureIterationPMRetained([]IterationMember{{UserID: "usr_1", Role: IterationRolePM}}); err != nil {
		t.Fatalf("有 PM 应放行: %v", err)
	}
	if err := EnsureIterationPMRetained([]IterationMember{{UserID: "usr_1", Role: IterationRoleDev}}); err == nil {
		t.Fatal("没有 PM 应拒绝")
	}
}

func TestPlanTaskAssigneeMemberChange(t *testing.T) {
	add, remove := PlanTaskAssigneeMemberChange("usr_old", "usr_new")
	if add != "usr_old" || remove != "usr_new" {
		t.Fatalf("换人应原负责人转成员、新负责人移出成员: add=%q remove=%q", add, remove)
	}
	if add, remove := PlanTaskAssigneeMemberChange("usr_same", "usr_same"); add != "" || remove != "" {
		t.Fatalf("未变更不应产生成员变动: add=%q remove=%q", add, remove)
	}
	if add, remove := PlanTaskAssigneeMemberChange("", "usr_new"); add != "" || remove != "usr_new" {
		t.Fatalf("仅新增负责人: add=%q remove=%q", add, remove)
	}
	if add, remove := PlanTaskAssigneeMemberChange("usr_old", ""); add != "usr_old" || remove != "" {
		t.Fatalf("清空负责人应原负责人转成员: add=%q remove=%q", add, remove)
	}
}
