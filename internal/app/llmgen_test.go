package app

// llmgen_test.go：平台 BYOK 生成能力的纯函数与门禁语义测试——
// 提示词拼装、模型输出清洗、摘要截断降级，以及「模型未配置」的统一错误。
// 说明：GenerateArtifactSummary / GeneratePreReview 依赖数据库与权限，覆盖在
// 集成测试里；这里测不依赖存储的部分。

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

func TestLLMNotConfiguredError(t *testing.T) {
	err := LLMNotConfigured()
	if err.Status != http.StatusServiceUnavailable || err.Code != "LLM_NOT_CONFIGURED" {
		t.Fatalf("应为 503 LLM_NOT_CONFIGURED，实际 %d %s", err.Status, err.Code)
	}
	if !strings.Contains(err.Message, "管理员") {
		t.Fatalf("消息应引导管理员配置，实际 %q", err.Message)
	}
}

func TestLLMCallFailedError(t *testing.T) {
	err := LLMCallFailed(errors.New("401 invalid api key"))
	if err.Status != http.StatusBadGateway || err.Code != "LLM_CALL_FAILED" {
		t.Fatalf("应为 502 LLM_CALL_FAILED，实际 %d %s", err.Status, err.Code)
	}
	if !strings.Contains(err.Message, "401 invalid api key") {
		t.Fatalf("应透出上游原因，实际 %q", err.Message)
	}
}

func TestEnsureLLMReady(t *testing.T) {
	ready := LLMRuntime{Enabled: true, BaseURL: "https://x/v1", Model: "m", APIKey: "k"}
	if err := ensureLLMReady(ready); err != nil {
		t.Fatalf("要素齐全应通过: %v", err)
	}
	for name, rt := range map[string]LLMRuntime{
		"未启用":   {Enabled: false, BaseURL: "https://x/v1", Model: "m", APIKey: "k"},
		"缺地址":   {Enabled: true, Model: "m", APIKey: "k"},
		"缺模型名":  {Enabled: true, BaseURL: "https://x/v1", APIKey: "k"},
		"缺 Key": {Enabled: true, BaseURL: "https://x/v1", Model: "m"},
	} {
		err := ensureLLMReady(rt)
		aerr, ok := err.(*Error)
		if !ok || aerr.Code != "LLM_NOT_CONFIGURED" {
			t.Errorf("%s 应返回 LLM_NOT_CONFIGURED，实际 %v", name, err)
		}
	}
}

func TestCleanModelText(t *testing.T) {
	cases := map[string]string{
		"  纯文本  ":              "纯文本",
		"```markdown\n正文\n```": "正文",
		`"带引号"`:                "带引号",
		"“中文引号”":               "中文引号",
		"「书名号」":                "书名号",
		"保持原样":                 "保持原样",
	}
	for in, want := range cases {
		if got := cleanModelText(in); got != want {
			t.Errorf("cleanModelText(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	s := strings.Repeat("字", 10)
	if got := truncateRunes(s, 5); !strings.HasPrefix(got, strings.Repeat("字", 5)) ||
		!strings.Contains(got, "已截断") {
		t.Fatalf("超长应截断并标注，实际 %q", got)
	}
	if got := truncateRunes(s, 20); got != s {
		t.Fatalf("未超长应原样返回，实际 %q", got)
	}
}

func TestBuildPreReviewPrompt(t *testing.T) {
	c := preReviewContext{
		WorkItemType: "任务", WorkItemTitle: "工作流引擎状态判定", WorkItemNo: "CHK-12",
		Description: "实现引擎判定", NodeName: "规格",
		Requirements: []workitem.ArtifactRequirement{
			{Kind: workitem.KindSpec, Required: true},
			{Kind: workitem.KindPreReview, Required: false},
		},
		Artifacts: []workitem.ArtifactRef{
			{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Title: "接口契约", Content: "正文内容"},
			{Kind: workitem.KindDesign, Provider: workitem.ProviderOutline, URL: "https://outline/x", Summary: "设计摘要"},
		},
	}
	p := buildPreReviewPrompt(c)
	for _, want := range []string{
		"工作项：工作流引擎状态判定（CHK-12）", "当前节点：规格",
		"spec（必需）", "pre_review（可选）",
		"### spec（来源 inline）", "正文内容",
		"### design（来源 outline）", "https://outline/x", "设计摘要",
		"正文：未提供",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("提示词缺少 %q\n---\n%s", want, p)
		}
	}
}

func TestBuildPreReviewPromptEmpty(t *testing.T) {
	p := buildPreReviewPrompt(preReviewContext{WorkItemType: "迭代", WorkItemTitle: "IT1", NodeName: "收尾"})
	for _, want := range []string{"工作项：IT1", "（该节点未声明材料要求）", "（暂无材料）"} {
		if !strings.Contains(p, want) {
			t.Errorf("提示词缺少 %q\n---\n%s", want, p)
		}
	}
	if strings.Contains(p, "（未指定）") {
		t.Errorf("缺编号时不应出现占位括号：%s", p)
	}
}

func TestOrDash(t *testing.T) {
	if orDash("  ") != "（未指定）" {
		t.Fatal("空白应回退占位符")
	}
	if orDash("CHK-1") != "CHK-1" {
		t.Fatal("非空应原样返回")
	}
}
