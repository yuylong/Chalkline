package app

// catalog_module_test.go：模块 nil 切片归一化的纯函数单测。
// pgx v5 将 nil 切片编码为 SQL NULL，而 modules 的 tech_stack/developers/testers
// 是 TEXT[] NOT NULL——显式写 NULL 触发 23502（MapError 未映射 → INTERNAL_ERROR），
// 且 UpdateModuleInfo 的 COALESCE 会把 NULL 误判为「不清空」。回归见 MCP
// create_module 全字段省略场景（2026-12 修复）。

import "testing"

// TestNormalizeModuleInfo 验证 nil 切片归一为空切片、非 nil 值原样保留。
func TestNormalizeModuleInfo(t *testing.T) {
	in := ModuleInfoInput{Description: "目录模块"}
	normalizeModuleInfo(&in)
	if in.TechStack == nil || in.Developers == nil || in.Testers == nil {
		t.Fatalf("nil 切片应归一为空切片: %+v", in)
	}
	if len(in.TechStack) != 0 || len(in.Developers) != 0 || len(in.Testers) != 0 {
		t.Fatalf("归一后应为空切片: %+v", in)
	}
	if in.Description != "目录模块" {
		t.Fatalf("其他字段不应被改动: %+v", in)
	}

	in2 := ModuleInfoInput{TechStack: []string{"Go"}, Developers: []string{"usr_1"}}
	normalizeModuleInfo(&in2)
	if len(in2.TechStack) != 1 || in2.TechStack[0] != "Go" || len(in2.Developers) != 1 {
		t.Fatalf("非 nil 切片应原样保留: %+v", in2)
	}
	if in2.Testers == nil {
		t.Fatalf("未传的 Testers 仍应归一为空切片: %+v", in2)
	}
}
