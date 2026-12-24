package app

import "testing"

func TestParseMyWorkScope(t *testing.T) {
	cases := []struct {
		in          string
		wantIter    bool
		wantTask    bool
		wantErrCode string
	}{
		{"", true, true, ""},
		{"all", true, true, ""},
		{"iteration", true, false, ""},
		{"task", false, true, ""},
		{"bogus", false, false, "INVALID_PARAMETER"},
	}
	for _, c := range cases {
		wantIter, wantTask, err := parseMyWorkScope(c.in)
		if c.wantErrCode != "" {
			if err == nil || AsError(err).Code != c.wantErrCode {
				t.Fatalf("scope %q 应返回 %s，实际 %v", c.in, c.wantErrCode, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("scope %q 不应报错: %v", c.in, err)
		}
		if wantIter != c.wantIter || wantTask != c.wantTask {
			t.Fatalf("scope %q 解析为 iter=%v task=%v，期望 iter=%v task=%v",
				c.in, wantIter, wantTask, c.wantIter, c.wantTask)
		}
	}
}

func TestParseMyWorkStatus(t *testing.T) {
	cases := []struct {
		in          string
		wantOpen    bool
		wantErrCode string
	}{
		{"", true, ""},
		{"open", true, ""},
		{"all", false, ""},
		{"bogus", false, "INVALID_PARAMETER"},
	}
	for _, c := range cases {
		openOnly, err := parseMyWorkStatus(c.in)
		if c.wantErrCode != "" {
			if err == nil || AsError(err).Code != c.wantErrCode {
				t.Fatalf("status %q 应返回 %s，实际 %v", c.in, c.wantErrCode, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("status %q 不应报错: %v", c.in, err)
		}
		if openOnly != c.wantOpen {
			t.Fatalf("status %q 解析为 openOnly=%v，期望 %v", c.in, openOnly, c.wantOpen)
		}
	}
}

func TestMyWorkRolePriority(t *testing.T) {
	cases := []struct {
		rel  myWorkRelation
		want string
	}{
		{myWorkRelation{Assignee: true, Submitter: true, Reviewer: true}, MyWorkRoleAssignee},
		{myWorkRelation{Submitter: true, Reviewer: true}, MyWorkRoleSubmitter},
		{myWorkRelation{Reviewer: true}, MyWorkRoleReviewer},
		{myWorkRelation{}, MyWorkRoleMember},
	}
	for _, c := range cases {
		if got := myWorkRole(c.rel); got != c.want {
			t.Fatalf("myWorkRole(%+v)=%s，期望 %s", c.rel, got, c.want)
		}
	}
}

func TestSortMyWorkItems(t *testing.T) {
	items := []MyWorkItemView{
		{Type: "task", ID: "t_member", Number: "CHK-1", MyRole: MyWorkRoleMember},
		{Type: "task", ID: "t_assignee", Number: "CHK-2", MyRole: MyWorkRoleAssignee,
			LastActedAt: "2026-12-20T00:00:00Z"},
		{Type: "iteration", ID: "i_submitter", Number: "CHK-IT1", MyRole: MyWorkRoleSubmitter,
			LastActedAt: "2026-12-21T00:00:00Z"},
		{Type: "task", ID: "t_reviewer", Number: "CHK-3", MyRole: MyWorkRoleReviewer,
			LastActedAt: "2026-12-20T00:00:00Z"},
	}
	sortMyWorkItems(items)
	wantOrder := []string{"i_submitter", "t_assignee", "t_reviewer", "t_member"}
	for i, want := range wantOrder {
		if items[i].ID != want {
			t.Fatalf("第 %d 项应为 %s，实际 %s（全部：%+v）", i, want, items[i].ID, items)
		}
	}
}
