package app

// preferences_test.go：界面偏好展示形式白名单（非法值须 422，不能落库）。

import "testing"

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
