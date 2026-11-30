package app

// draft_test.go：材料暂存（草稿）的纯函数——入参归一化/校验与视图投影。
// 权限、事务与「提交成功后清除本人草稿」由 submit_step 的集成路径覆盖。

import (
	"strings"
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

func TestNormalizeDraftAllowsHalfWrittenContent(t *testing.T) {
	// 长文档写一半：正文随时可存，不要求满足正式提交的完整校验。
	got, err := normalizeDraft(ArtifactDraftInput{
		Kind: "research_report", Provider: "inline", Content: "  ## 竞品对比\n（待补）",
	})
	if err != nil {
		t.Fatalf("半成品草稿应可暂存: %v", err)
	}
	if got.Content == "" {
		t.Error("inline 草稿必须保留正文")
	}
}

func TestNormalizeDraftTrimsFields(t *testing.T) {
	got, err := normalizeDraft(ArtifactDraftInput{
		Kind: " spec ", Provider: " outline ", Title: " 需求规格 ", URL: " https://outline.example.com/d/1 ",
	})
	if err != nil {
		t.Fatalf("合法草稿: %v", err)
	}
	if got.Kind != "spec" || got.Provider != "outline" {
		t.Errorf("类型与来源应去掉首尾空白: %+v", got)
	}
	if got.Title != "需求规格" || got.URL != "https://outline.example.com/d/1" {
		t.Errorf("标题与 URL 应去掉首尾空白: %+v", got)
	}
}

func TestNormalizeDraftKeepsSummaryAndTrims(t *testing.T) {
	got, err := normalizeDraft(ArtifactDraftInput{
		Kind: "spec", Provider: "inline", Content: "正文", Summary: "  三行摘要  ",
	})
	if err != nil {
		t.Fatalf("合法草稿: %v", err)
	}
	if got.Summary != "三行摘要" {
		t.Errorf("摘要应保留并去掉首尾空白，得到 %q", got.Summary)
	}
	if _, err := normalizeDraft(ArtifactDraftInput{
		Kind: "spec", Provider: "inline", Summary: strings.Repeat("字", ArtifactSummaryMaxRunes+1),
	}); err == nil {
		t.Error("超过摘要字数上限的草稿应被拒绝")
	}
}

func TestNormalizeDraftDropsContentForExternalProvider(t *testing.T) {
	// 外部 provider 的正文留在外部系统：草稿只留定位信息（与 summarizeRef 同源）。
	got, err := normalizeDraft(ArtifactDraftInput{
		Kind: "spec", Provider: "outline", URL: "https://outline.example.com/d/1", Content: "本地副本",
	})
	if err != nil {
		t.Fatalf("合法草稿: %v", err)
	}
	if got.Content != "" {
		t.Errorf("外部 provider 草稿不应保留正文，得到 %q", got.Content)
	}
}

func TestNormalizeDraftRejectsEmptyAndUnknown(t *testing.T) {
	cases := []struct {
		name string
		in   ArtifactDraftInput
	}{
		{"空草稿", ArtifactDraftInput{Kind: "spec", Provider: "inline"}},
		{"未知类型", ArtifactDraftInput{Kind: "nope", Provider: "inline", Content: "x"}},
		{"未知来源", ArtifactDraftInput{Kind: "spec", Provider: "ftp", Content: "x"}},
	}
	for _, c := range cases {
		if _, err := normalizeDraft(c.in); err == nil {
			t.Errorf("%s 应拒绝: %+v", c.name, c.in)
		}
	}
}

func TestNormalizeDraftSkipsKindProviderMatch(t *testing.T) {
	// 不变量 14 的 kind↔provider 匹配留到正式提交时判定：草稿允许先写、后改主意。
	if _, err := normalizeDraft(ArtifactDraftInput{
		Kind: "pr", Provider: "inline", Content: "先占个位置",
	}); err != nil {
		t.Errorf("草稿暂不校验 kind↔provider 匹配（正式提交才判定）: %v", err)
	}
}

func TestArtifactDraftViewOf(t *testing.T) {
	at := time.Date(2026, 11, 28, 8, 5, 0, 0, time.UTC)
	v := artifactDraftViewOf(store.ArtifactDraftRow{
		NodeID: "research_market", Kind: "research_report", Provider: "inline",
		Title: "竞品调研", Content: "# 草稿", UpdatedAt: at,
	})
	if v.NodeID != "research_market" || v.Kind != "research_report" {
		t.Errorf("节点与类型应回显: %+v", v)
	}
	if v.Content != "# 草稿" {
		t.Errorf("草稿正文应回显: %+v", v)
	}
	if v.UpdatedAt != at.Format(time.RFC3339) {
		t.Errorf("updatedAt 应为 RFC3339，得到 %q", v.UpdatedAt)
	}
}
