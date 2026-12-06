package app

// artifactkind_test.go：材料类型注册表的纯函数——入参归一化、key 约束、
// 模板保存时按注册表校验门禁类型。权限、事务与删除守卫由集成路径覆盖。

import (
	"strings"
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

func TestNormalizeKindProvidersDedupesAndValidates(t *testing.T) {
	got, err := normalizeKindProviders([]string{" inline ", "outline", "inline"})
	if err != nil {
		t.Fatalf("合法来源: %v", err)
	}
	if len(got) != 2 || got[0] != "inline" || got[1] != "outline" {
		t.Errorf("应去空白、去重并保持顺序: %v", got)
	}
	if _, err := normalizeKindProviders(nil); err == nil {
		t.Error("空来源应被拒绝")
	}
	// redmine 仅用于流程记录，不承载材料。
	if _, err := normalizeKindProviders([]string{"redmine"}); err == nil {
		t.Error("redmine 不应作为材料来源")
	}
	if _, err := normalizeKindProviders([]string{"ftp"}); err == nil {
		t.Error("未知来源应被拒绝")
	}
}

func TestArtifactKindKeyPattern(t *testing.T) {
	for _, ok := range []string{"customer_note", "a1", "meeting_minutes"} {
		if !artifactKindKeyPattern.MatchString(ok) {
			t.Errorf("%q 应是合法 key", ok)
		}
	}
	for _, bad := range []string{"", "A1", "1a", "x", "a-b", "a b", strings.Repeat("a", 51)} {
		if artifactKindKeyPattern.MatchString(bad) {
			t.Errorf("%q 不应是合法 key", bad)
		}
	}
}

func TestParseTemplateYAMLUsesKindCatalog(t *testing.T) {
	cat := workitem.BuiltinKindCatalog()
	cat["customer_note"] = workitem.ArtifactKindSpec{
		Key: "customer_note", Label: "客户记录",
		Providers: []workitem.ArtifactProvider{workitem.ProviderInline},
	}
	tmpl := func(kind string) []byte {
		return []byte(`id: wf-test
name: 测试模板
scope: task
version: 1
nodes:
  - id: n1
    name: 设计
    type: terminal
    gate: { approvals: 1, roles: [reviewer], artifacts: [{ kind: ` + kind + `, required: true }] }
`)
	}
	if _, err := parseTemplateYAML(tmpl("customer_note"), cat); err != nil {
		t.Fatalf("注册表内的自定义类型应通过模板校验: %v", err)
	}
	if _, err := parseTemplateYAML(tmpl("ghost_kind"), cat); err == nil {
		t.Error("注册表外类型应被拒绝")
	}
}

func TestMergeNodeArtifactsCustomMultiKind(t *testing.T) {
	cat := workitem.BuiltinKindCatalog()
	cat["customer_note"] = workitem.ArtifactKindSpec{
		Key: "customer_note", Label: "客户记录", Multi: true,
		Providers: []workitem.ArtifactProvider{workitem.ProviderInline},
	}
	first := workitem.ArtifactRef{Kind: "customer_note", Provider: workitem.ProviderInline, Content: "a"}
	second := workitem.ArtifactRef{Kind: "customer_note", Provider: workitem.ProviderInline, Content: "b"}
	effective, persist, replaced := mergeNodeArtifacts(
		[]workitem.ArtifactRef{first}, []workitem.ArtifactRef{second}, cat)
	if len(effective) != 2 || len(persist) != 1 || replaced {
		t.Errorf("自定义台账型应追加且不作废审批: effective=%d persist=%v replaced=%v",
			len(effective), persist, replaced)
	}
}
