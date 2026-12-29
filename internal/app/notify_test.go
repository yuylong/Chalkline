package app

// notify_test.go：邮件收件人画像（事件 → 相关用户）与事件载荷解析。
// 收件人邮箱本身来自 users.email（DB 查询），此处覆盖不依赖数据库的判定部分。

import (
	"context"
	"testing"

	"github.com/yuylong/Chalkline/internal/store"
)

// TestNotifyAudiences 事件 → 相关用户群体（任务进展、迭代进展、门禁与升级）。
// 任务事件的 Members 受众 = 任务成员（含跟踪者）+ 迭代 PM（2026-12 权限模型）。
func TestNotifyAudiences(t *testing.T) {
	cases := []struct {
		event string
		want  notifyAudience
	}{
		{"iteration.created", notifyAudience{ProductMembers: true}},
		{"node.started", notifyAudience{Responsible: true, Members: true}},
		{"node.ready", notifyAudience{Responsible: true, Members: true}},
		{"node.passed", notifyAudience{Responsible: true, Owners: true, Members: true}},
		{"node.rejected", notifyAudience{Responsible: true, Owners: true, Members: true}},
		{"gate.pending", notifyAudience{Responsible: true, Reviewers: true, Members: true}},
		{"gate.overdue", notifyAudience{Responsible: true, Reviewers: true, Members: true}},
		{"gate.escalated", notifyAudience{Responsible: true, Reviewers: true, Owners: true, Admins: true, Members: true}},
		{"task.assigned", notifyAudience{Responsible: true, Members: true}},
		{"task.cancel_requested", notifyAudience{Responsible: true, Owners: true, Members: true}},
		{"task.cancelled", notifyAudience{Responsible: true, Owners: true, Members: true}},
		{"task.cancel_rejected", notifyAudience{Responsible: true, Members: true}},
		{"iteration.closed", notifyAudience{Responsible: true, Owners: true, IterationAssignees: true, Members: true}},
		{"artifact.added", notifyAudience{Responsible: true, Reviewers: true, Members: true}},
	}
	if got := len(notifyAudiences); got != len(cases) {
		t.Fatalf("邮件事件数应为 %d，实际 %d", len(cases), got)
	}
	for _, c := range cases {
		if got := notifyAudiences[c.event]; got != c.want {
			t.Fatalf("%s 相关用户应为 %+v，实际 %+v", c.event, c.want, got)
		}
	}
	if _, ok := notifyAudiences["webhook.updated"]; ok {
		t.Fatal("非邮件事件不应有相关用户画像")
	}
}

// TestNotifyRecipientsSkipsUnrelated 非邮件事件与非工作项主体直接返回空（不查库）。
func TestNotifyRecipientsSkipsUnrelated(t *testing.T) {
	s := &Service{} // 无数据库：命中提前返回分支才不会 panic
	ctx := context.Background()

	got, err := s.NotifyRecipients(ctx, store.OutboxRow{
		EventType: "webhook.updated", SubjectType: "webhook", SubjectID: "whk_1"})
	if err != nil || got != nil {
		t.Fatalf("非邮件事件应返回空: %v %v", got, err)
	}

	got, err = s.NotifyRecipients(ctx, store.OutboxRow{
		EventType: "gate.pending", SubjectType: "product", SubjectID: "prd_1"})
	if err != nil || got != nil {
		t.Fatalf("非工作项主体应返回空: %v %v", got, err)
	}
}

func TestPayloadString(t *testing.T) {
	payload := map[string]any{"node": "node_design", "level": 2, "assignee": nil}
	if got := payloadString(payload, "node"); got != "node_design" {
		t.Fatalf("应读出字符串字段，实际 %q", got)
	}
	for _, key := range []string{"missing", "level", "assignee"} {
		if got := payloadString(payload, key); got != "" {
			t.Fatalf("%s 非字符串字段应返回空，实际 %q", key, got)
		}
	}
}

// TestPayloadFloat 数值字段读取（SLA 事件的 hours_overdue）。
func TestPayloadFloat(t *testing.T) {
	payload := map[string]any{"hours_overdue": 26.5, "level": 2, "node": "node_design"}
	if v, ok := payloadFloat(payload, "hours_overdue"); !ok || v != 26.5 {
		t.Fatalf("应读出数值字段，实际 %v %v", v, ok)
	}
	for _, key := range []string{"missing", "node"} {
		if _, ok := payloadFloat(payload, key); ok {
			t.Fatalf("%s 非数值字段应返回 false", key)
		}
	}
}

// TestPayloadAddedArtifacts 解析 artifact.added 载荷里的新增材料条目（id / kind / title）。
func TestPayloadAddedArtifacts(t *testing.T) {
	payload := map[string]any{"artifacts": []any{
		map[string]any{"id": "art_1", "kind": "spec", "title": "  需求规格  "},
		map[string]any{"id": "art_2", "kind": "spec"},
		"not-an-object",
	}}
	got := payloadAddedArtifacts(payload)
	if len(got) != 2 {
		t.Fatalf("应解析出 2 条材料，实际 %+v", got)
	}
	if got[0].ID != "art_1" || got[0].Kind != "spec" || got[0].Title != "需求规格" {
		t.Fatalf("首条材料字段不符: %+v", got[0])
	}
	if got[1].ID != "art_2" || got[1].Title != "" {
		t.Fatalf("缺标题条目应保留空标题交由上层回退: %+v", got[1])
	}
	// 直接构造的 []map 形态（单测/内存事件）同样可读。
	inline := payloadAddedArtifacts(map[string]any{"artifacts": []map[string]any{
		{"id": "art_3", "kind": "meeting_minutes", "title": "评审纪要"},
	}})
	if len(inline) != 1 || inline[0].Title != "评审纪要" {
		t.Fatalf("应支持 []map 载荷形态: %+v", inline)
	}
	if got := payloadAddedArtifacts(map[string]any{"artifacts": "bad"}); got != nil {
		t.Fatalf("非法载荷应返回 nil，实际 %+v", got)
	}
	if got := payloadAddedArtifacts(nil); got != nil {
		t.Fatalf("空载荷应返回 nil，实际 %+v", got)
	}
}
