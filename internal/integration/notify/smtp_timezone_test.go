package notify

// smtp_timezone_test.go：邮件正文时间按收件人 / 主要操作人个人时区渲染
// （单收件人取收件人时区；多人取 actor 时区；未设置或无 actor 回退默认时区）。

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

func timezoneEv() store.OutboxRow {
	return store.OutboxRow{ID: 71, EventType: "gate.pending", SubjectType: "task",
		SubjectID: "tsk_11", Payload: map[string]any{"node": "node_design"},
		CreatedAt: time.Date(2026, 12, 23, 2, 30, 0, 0, time.UTC)}
}

func timezoneData(actorID string) EmailData {
	return EmailData{ProductName: "墨线平台", ProductKey: "CHK", ProductID: "prd_1",
		WorkItemTitle: "用户登录开发", WorkItemNumber: "CHK-11",
		WorkItemType: "task", WorkItemID: "tsk_11",
		NodeName: "设计评审", NodeID: "node_design", ActorID: actorID}
}

// TestSMTPEmailTimezoneSingleRecipient 单收件人邮件按该收件人的个人时区渲染。
func TestSMTPEmailTimezoneSingleRecipient(t *testing.T) {
	port, mail, _ := newStubSMTP(t)
	m := &SMTP{Timeout: 2 * time.Second, Resolve: staticRuntime(port),
		Recipients: func(context.Context, store.OutboxRow) ([]Recipient, error) {
			return []Recipient{{Email: "dev@example.com", UserID: "usr_dev"}}, nil
		},
		TimezoneOfUser: func(_ context.Context, userID string) (string, error) {
			if userID == "usr_dev" {
				return "Asia/Tokyo", nil
			}
			return "", nil
		},
		Data: func(context.Context, store.OutboxRow) (EmailData, bool) {
			return timezoneData("usr_actor"), true
		}}
	if err := m.Send(context.Background(), timezoneEv()); err != nil {
		t.Fatalf("投递失败: %v", err)
	}
	if got := mailText(mail.String()); !strings.Contains(got, "2026-12-23 11:30 (UTC+09:00)") {
		t.Fatalf("单收件人应按其时区 Asia/Tokyo 渲染: %q", got)
	}
}

// TestSMTPEmailTimezoneMultipleRecipientsUsesActor 多人共收按主要操作人时区渲染，
// 单封群发不拆分；操作人未设置时区时回退默认时区。
func TestSMTPEmailTimezoneMultipleRecipientsUsesActor(t *testing.T) {
	port, mail, _ := newStubSMTP(t)
	m := &SMTP{Timeout: 2 * time.Second, Resolve: staticRuntime(port),
		Recipients: func(context.Context, store.OutboxRow) ([]Recipient, error) {
			return []Recipient{
				{Email: "dev@example.com", UserID: "usr_dev"},
				{Email: "qa@example.com", UserID: "usr_qa"},
			}, nil
		},
		TimezoneOfUser: func(_ context.Context, userID string) (string, error) {
			switch userID {
			case "usr_actor":
				return "America/New_York", nil
			case "usr_dev":
				return "Asia/Tokyo", nil
			default:
				return "", nil
			}
		},
		Data: func(context.Context, store.OutboxRow) (EmailData, bool) {
			return timezoneData("usr_actor"), true
		}}
	if err := m.Send(context.Background(), timezoneEv()); err != nil {
		t.Fatalf("投递失败: %v", err)
	}
	got := mailText(mail.String())
	if !strings.Contains(got, "2026-12-22 21:30 (UTC-05:00)") {
		t.Fatalf("多人邮件应按 actor 时区 America/New_York 渲染: %q", got)
	}
	if strings.Contains(got, "2026-12-23 11:30 (UTC+09:00)") {
		t.Fatalf("多人邮件不应按单个收件人时区拆分渲染: %q", got)
	}
}

// TestSMTPEmailTimezoneFallback 未设置时区、无操作人、无时区读取器时均回退进程默认时区。
func TestSMTPEmailTimezoneFallback(t *testing.T) {
	want := emailTime(timezoneEv().CreatedAt, nil)
	cases := []struct {
		name    string
		actorID string
		lookup  func(context.Context, string) (string, error)
	}{
		{"unset timezone", "usr_actor", func(context.Context, string) (string, error) { return "", nil }},
		{"no actor", "", func(context.Context, string) (string, error) { return "Asia/Tokyo", nil }},
		{"no lookup", "usr_actor", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			port, mail, _ := newStubSMTP(t)
			m := &SMTP{Timeout: 2 * time.Second, Resolve: staticRuntime(port),
				Recipients: func(context.Context, store.OutboxRow) ([]Recipient, error) {
					return []Recipient{
						{Email: "dev@example.com", UserID: "usr_dev"},
						{Email: "qa@example.com", UserID: "usr_qa"},
					}, nil
				},
				TimezoneOfUser: c.lookup,
				Data: func(context.Context, store.OutboxRow) (EmailData, bool) {
					return timezoneData(c.actorID), true
				}}
			if err := m.Send(context.Background(), timezoneEv()); err != nil {
				t.Fatalf("投递失败: %v", err)
			}
			if got := mailText(mail.String()); !strings.Contains(got, want) {
				t.Fatalf("应回退默认时区 %q: %q", want, got)
			}
		})
	}
}
