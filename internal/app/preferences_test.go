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
