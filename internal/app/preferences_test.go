package app

// preferences_test.go：界面偏好展示形式白名单（非法值须 422，不能落库）。

import (
	"strings"
	"testing"
)

func TestValidDisplayMode(t *testing.T) {
	if !validDisplayMode(DisplayCard) || !validDisplayMode(DisplayList) {
		t.Fatal("card / list 应为合法展示形式")
	}
	for _, mode := range []string{"", "board", "CARD", "table"} {
		if validDisplayMode(mode) {
			t.Errorf("%q 不应通过白名单", mode)
		}
	}
}

// TestValidLocale 验证界面语言白名单：仅 zh-CN / en-US 合法，其他值须 422。
func TestValidLocale(t *testing.T) {
	if !validLocale(LocaleZhCN) || !validLocale(LocaleEnUS) {
		t.Fatal("zh-CN / en-US 应为合法界面语言")
	}
	for _, locale := range []string{"", "zh", "en", "zh_cn", "en_US", "ZH-CN", "fr-FR"} {
		if validLocale(locale) {
			t.Errorf("%q 不应通过白名单", locale)
		}
	}
}

// TestNormalizeTimezone 验证个人时区校验：空串表示跟随系统默认，合法 IANA 时区原样保存，
// 非法值（含 Local 与文件路径）须 422。
func TestNormalizeTimezone(t *testing.T) {
	for _, tz := range []string{"", "  ", "UTC", "Asia/Shanghai", "America/New_York", "Etc/GMT+8"} {
		got, err := normalizeTimezone(tz)
		if err != nil {
			t.Errorf("时区 %q 应合法: %v", tz, err)
		}
		if want := strings.TrimSpace(tz); got != want {
			t.Errorf("时区 %q 应归一化去空白: got %q want %q", tz, got, want)
		}
	}
	for _, tz := range []string{"Mars/Olympus", "Local", "local", "/etc/passwd", "../zoneinfo/UTC", "Asia/..", "C:\\Windows"} {
		if _, err := normalizeTimezone(tz); err == nil {
			t.Errorf("时区 %q 应被拒绝", tz)
		}
	}
}

// TestNormalizeEmailEventTypes 验证邮件通知事件类型白名单：nil 表示接收全部，
// 合法列表去重保序，未知事件类型须 422，显式空列表合法（不接收任何事件邮件）。
func TestNormalizeEmailEventTypes(t *testing.T) {
	if got, err := normalizeEmailEventTypes(nil); err != nil || got != nil {
		t.Fatalf("nil 应表示接收全部（保持 nil）: %v %v", got, err)
	}
	got, err := normalizeEmailEventTypes([]string{" node.started ", "artifact.added", "node.started"})
	if err != nil {
		t.Fatalf("合法列表不应报错: %v", err)
	}
	if len(got) != 2 || got[0] != "node.started" || got[1] != "artifact.added" {
		t.Fatalf("应去空白并去重保序，实际 %v", got)
	}
	empty, err := normalizeEmailEventTypes([]string{})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("显式空列表应合法并保持非 nil: %v %v", empty, err)
	}
	if _, err := normalizeEmailEventTypes([]string{"node.started", "unknown.event"}); err == nil {
		t.Fatal("未知事件类型应被拒绝")
	}
}

// TestNormalizeRecentIDs 验证最近查看 id：拒绝空项、去重保序、截断上限。
func TestNormalizeRecentIDs(t *testing.T) {
	got, err := normalizeRecentIDs([]string{"a", "b", "a", "c"})
	if err != nil {
		t.Fatalf("合法列表不应报错: %v", err)
	}
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("应去重保序，实际 %v", got)
	}
	if _, err := normalizeRecentIDs([]string{"a", "  "}); err == nil {
		t.Fatal("空项应被拒绝")
	}
	many := make([]string, MaxRecentViews+5)
	for i := range many {
		many[i] = string(rune('a'+i%26)) + string(rune('0'+i%10)) + string(rune('0'+i/10))
	}
	capped, err := normalizeRecentIDs(many)
	if err != nil {
		t.Fatalf("超长列表不应报错: %v", err)
	}
	if len(capped) != MaxRecentViews {
		t.Fatalf("应截断到 %d 项，实际 %d", MaxRecentViews, len(capped))
	}
}
