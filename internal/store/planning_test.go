package store

import (
	"strings"
	"testing"
)

func TestQualifiedModuleColsMatchesModuleScanner(t *testing.T) {
	cols := qualifiedModuleCols("m")
	if got := len(strings.Split(cols, ",")); got != 11 {
		t.Fatalf("模块扫描需要 11 列，实际 %d 列: %s", got, cols)
	}
	for _, field := range []string{
		"m.id", "m.product_id", "m.parent_id", "m.name", "m.path", "m.sort_order",
		"m.description", "m.tech_stack", "m.owner_id", "m.developers", "m.testers",
	} {
		if !strings.Contains(cols, field) {
			t.Fatalf("模块查询缺少列 %s: %s", field, cols)
		}
	}
}
