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
