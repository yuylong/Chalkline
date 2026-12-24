package app

// workflowsvc_test.go：评审轮次封存判定的回归测试。
// 仅驳回关闭当前轮次；通过必须保留本轮单份文档与审批在当前（成果物列表仍可见）。

import (
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

func TestShouldArchiveReviewedRound(t *testing.T) {
	cases := []struct {
		name          string
		before, after workitem.NodeStatus
		want          bool
	}{
		{"驳回封存当前轮次", workitem.StatusAwaitingReview, workitem.StatusRejected, true},
		{"通过保留当前材料与审批", workitem.StatusAwaitingReview, workitem.StatusPassed, false},
		{"仍待评审不封存", workitem.StatusAwaitingReview, workitem.StatusAwaitingReview, false},
		{"非待评审状态不封存", workitem.StatusInProgress, workitem.StatusRejected, false},
	}
	for _, c := range cases {
		if got := shouldArchiveReviewedRound(c.before, c.after); got != c.want {
			t.Errorf("%s: shouldArchiveReviewedRound(%s, %s)=%v，期望 %v",
				c.name, c.before, c.after, got, c.want)
		}
	}
}

// TestApprovalResetOutcome 覆盖 issue #30 的返回体契约：只有真正作废了既有审批
// （replaced 且原有审批 > 0）才回报 approvalsReset=true、resetScope=node。
func TestApprovalResetOutcome(t *testing.T) {
	cases := []struct {
		name      string
		replaced  bool
		approvals int
		wantReset bool
		wantScope string
	}{
		{"awaiting_review 补挂新单份类型且已有审批 → 作废整节点审批", true, 2, true, "node"},
		{"台账型追加（replaced=false） → 不作废审批", false, 2, false, ""},
		{"单份型替换但原有零审批 → 未作废任何审批", true, 0, false, ""},
		{"无替换无审批 → 不作废审批", false, 0, false, ""},
	}
	for _, c := range cases {
		reset, scope := approvalResetOutcome(c.replaced, c.approvals)
		if reset != c.wantReset || scope != c.wantScope {
			t.Errorf("%s: approvalResetOutcome(%v, %d)=(%v, %q)，期望 (%v, %q)",
				c.name, c.replaced, c.approvals, reset, scope, c.wantReset, c.wantScope)
		}
	}
}
