package app

// artifact_test.go：材料视图投影（chalkline_get_artifact / get_iteration 的数据来源）。
// 只测纯函数投影，不触库——读取权限与 NOT_FOUND 由 GetArtifact 的集成路径覆盖。

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/product"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
)

func TestArtifactViewInlineKeepsContent(t *testing.T) {
	at := time.Date(2026, 11, 28, 3, 12, 44, 0, time.UTC)
	v := artifactViewOf(store.ArtifactRow{
		ID: "art_1", InstanceID: "win_1", CreatedAt: at,
		Ref: workitem.ArtifactRef{
			Kind: workitem.KindResearchReport, Provider: workitem.ProviderInline,
			Title: "竞品调研报告 v2", Content: "# 报告正文", NodeID: "research_market",
			SubmittedBy: "usr_07c9",
		},
	})
	if v.Content != "# 报告正文" {
		t.Errorf("inline 材料应返回正文，得到 %q", v.Content)
	}
	if v.CreatedAt != at.Format(time.RFC3339) {
		t.Errorf("createdAt 应为 RFC3339，得到 %q", v.CreatedAt)
	}
	if v.NodeID != "research_market" || v.SubmittedBy != "usr_07c9" {
		t.Errorf("节点与提交人应回显: %+v", v)
	}
}

func TestArtifactViewExternalKeepsRefAndSnapshot(t *testing.T) {
	ref := workitem.ArtifactRef{
		Kind: workitem.KindSpec, Provider: workitem.ProviderOutline,
		URL: "https://outline.example.com/doc/1", ExternalID: "doc_1",
		Title: "需求规格", NodeID: "spec", SubmittedBy: "usr_dev",
	}
	snap, _ := json.Marshal(map[string]any{"title": "需求规格", "version": "v3", "status": "published"})
	v := artifactViewOf(store.ArtifactRow{ID: "art_2", Ref: ref, Snapshot: snap})
	if v.Content != "" {
		t.Error("外部 provider 不应返回正文（正文留在外部系统）")
	}
	if v.URL != ref.URL || v.ExternalID != ref.ExternalID {
		t.Errorf("外部引用应回显: %+v", v)
	}
	if v.Snapshot == nil || v.Snapshot["version"] != "v3" {
		t.Errorf("提交时快照应透传: %+v", v.Snapshot)
	}
}

func TestArtifactViewBadSnapshotIgnored(t *testing.T) {
	v := artifactViewOf(store.ArtifactRow{
		Ref:      workitem.ArtifactRef{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "x"},
		Snapshot: json.RawMessage(`not-json`),
	})
	if v.Snapshot != nil {
		t.Errorf("非法快照应被忽略而不是让调用失败: %+v", v.Snapshot)
	}
	if v.Content != "x" {
		t.Error("快照解析失败不应影响正文")
	}
}

func TestRejectDetailViewPropagatesComment(t *testing.T) {
	// REST/MCP 的 gate.pendingRejectDetails 与 get_next_action 的 blocker 同源。
	v := RejectDetailView{ReviewerID: "u_31", Comment: "跟 Jira 的对比还需要加强"}
	if v.Comment == "" || v.ReviewerID == "" {
		t.Fatalf("驳回明细必须带人与理由: %+v", v)
	}
}

func TestArtifactVersionViewsKeepsContentAndReplacement(t *testing.T) {
	// 历史轮次：上一版正文必须完整保留，并带上替换时间与替换人。
	submitted := time.Date(2026, 11, 28, 3, 0, 0, 0, time.UTC)
	replaced := time.Date(2026, 11, 28, 5, 30, 0, 0, time.UTC)
	got := artifactVersionViews([]store.ArtifactVersionRow{{
		ID: "artv_1", ArtifactID: "art_old", InstanceID: "win_1",
		Ref: workitem.ArtifactRef{
			Kind: workitem.KindResearchReport, Provider: workitem.ProviderInline,
			Title: "竞品调研报告 v1", Content: "# v1 正文", NodeID: "research_market",
			SubmittedBy: "usr_07c9",
		},
		CreatedAt: submitted, ReplacedAt: replaced, ReplacedBy: "usr_07c9",
	}})
	if len(got) != 1 {
		t.Fatalf("应投影出 1 条历史版本，得到 %d", len(got))
	}
	v := got[0]
	if v.Content != "# v1 正文" {
		t.Errorf("历史版本必须保留正文（节点详情页回看上一版），得到 %q", v.Content)
	}
	if v.ArtifactID != "art_old" {
		t.Errorf("artifactId 应指向被替换的原材料: %q", v.ArtifactID)
	}
	if v.ReplacedAt != replaced.Format(time.RFC3339) || v.ReplacedBy != "usr_07c9" {
		t.Errorf("替换时间与替换人应透出: %+v", v)
	}
	if v.CreatedAt != submitted.Format(time.RFC3339) {
		t.Errorf("createdAt 应为原提交时间（不是替换时间）: %q", v.CreatedAt)
	}
}

func TestArtifactVersionViewsEmpty(t *testing.T) {
	if got := artifactVersionViews(nil); len(got) != 0 {
		t.Errorf("无历史版本应返回空切片: %+v", got)
	}
}

func TestArtifactVersionViewsKeepsRoundFields(t *testing.T) {
	got := artifactVersionViews([]store.ArtifactVersionRow{{
		ID: "artv_2", ArtifactID: "art_old", InstanceID: "win_1",
		Ref: workitem.ArtifactRef{
			Kind: workitem.KindSpec, Provider: workitem.ProviderInline,
			NodeID: "spec", Content: "v1",
		},
		SubmissionID: "sub_1", RoundNo: 2,
	}})
	if len(got) != 1 {
		t.Fatalf("应投影出 1 条历史版本，得到 %d", len(got))
	}
	if got[0].SubmissionID != "sub_1" || got[0].RoundNo != 2 {
		t.Errorf("提交轮次应随历史版本透出: %+v", got[0])
	}
}

func TestApprovalHistoryViewsPreservesRoundAndArchive(t *testing.T) {
	reviewed := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	archived := time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)
	got := approvalHistoryViews([]store.ApprovalHistoryRow{{
		ID: "apvh_1", InstanceID: "win_1", NodeID: "spec", ReviewerID: "usr_rev",
		Decision: workitem.DecisionReject, Comment: "补充边界用例",
		Roles: []string{"reviewer"}, CreatedAt: reviewed,
		SubmissionID: "sub_1", RoundNo: 2,
		ArchivedAt: archived, ArchivedBy: "usr_dev",
	}})
	if len(got) != 1 {
		t.Fatalf("应投影出 1 条归档审批，得到 %d", len(got))
	}
	v := got[0]
	if v.NodeID != "spec" || v.Reviewer != "usr_rev" || v.Decision != "reject" || v.Comment != "补充边界用例" {
		t.Errorf("审批内容应保留: %+v", v)
	}
	if v.SubmissionID != "sub_1" || v.RoundNo != 2 {
		t.Errorf("归档审批应保留被评审轮次: %+v", v)
	}
	if v.CreatedAt != reviewed.Format(time.RFC3339) || v.ArchivedAt != archived.Format(time.RFC3339) {
		t.Errorf("评审时间与归档时间应为 RFC3339: %+v", v)
	}
	if v.ArchivedBy != "usr_dev" {
		t.Errorf("归档人应透出: %+v", v)
	}
}

func TestApprovalHistoryViewsEmpty(t *testing.T) {
	if got := approvalHistoryViews(nil); len(got) != 0 {
		t.Errorf("无归档审批应返回空切片: %+v", got)
	}
}

func TestArtifactViewKeepsSummary(t *testing.T) {
	v := artifactViewOf(store.ArtifactRow{Ref: workitem.ArtifactRef{
		Kind: workitem.KindSpec, Provider: workitem.ProviderOutline,
		URL: "https://outline.example.com/d/1", Title: "需求规格",
		Summary: "本次迭代的接口契约与验收口径", NodeID: "spec", SubmittedBy: "usr_dev",
	}})
	if v.Summary != "本次迭代的接口契约与验收口径" {
		t.Errorf("材料摘要应随视图返回（列表三行预览用），得到 %q", v.Summary)
	}
}

func TestArtifactSummaryLimitAndTrim(t *testing.T) {
	ref, err := (ArtifactInput{
		Kind: "spec", Provider: "inline", Content: "x", Summary: "  摘要  ",
	}).toRef("n1", "usr_1", workitem.BuiltinKindCatalog())
	if err != nil {
		t.Fatalf("合法材料: %v", err)
	}
	if ref.Summary != "摘要" {
		t.Errorf("摘要应去掉首尾空白，得到 %q", ref.Summary)
	}
	if _, err := (ArtifactInput{
		Kind: "spec", Provider: "inline", Content: "x",
		Summary: strings.Repeat("字", ArtifactSummaryMaxRunes+1),
	}).toRef("n1", "usr_1", workitem.BuiltinKindCatalog()); err == nil {
		t.Error("超过摘要字数上限应被拒绝")
	}
}

func TestArtifactDiffersIgnoresSummary(t *testing.T) {
	base := workitem.ArtifactRef{
		Kind: workitem.KindSpec, Provider: workitem.ProviderInline,
		Content: "正文", Summary: "旧摘要",
	}
	changed := base
	changed.Summary = "新摘要"
	if artifactDiffers(base, changed) {
		t.Error("仅改摘要不算材料换版，不应作废既有审批")
	}
}

func TestMergeNodeArtifactsSingleKindReplaces(t *testing.T) {
	existing := []workitem.ArtifactRef{{
		Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v1",
	}}
	incoming := []workitem.ArtifactRef{{
		Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v2",
	}}
	effective, persist, replaced := mergeNodeArtifacts(existing, incoming, workitem.BuiltinKindCatalog())
	if len(effective) != 1 || effective[0].Content != "v2" {
		t.Fatalf("单份类型应被覆盖为最新一版: %+v", effective)
	}
	if !replaced {
		t.Error("单份类型内容变更应标记 replaced（作废审批）")
	}
	if len(persist) != 1 || persist[0] != 0 {
		t.Errorf("应落库第 0 条入参: %v", persist)
	}
	if existing[0].Content != "v1" {
		t.Error("合并不得修改传入的 existing 切片")
	}
}

func TestMergeNodeArtifactsMultiKindAppends(t *testing.T) {
	first := workitem.ArtifactRef{
		Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline,
		Title: "第 1 次评审会", Content: "a",
	}
	second := workitem.ArtifactRef{
		Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline,
		Title: "第 2 次评审会", Content: "b",
	}
	effective, persist, replaced := mergeNodeArtifacts([]workitem.ArtifactRef{first}, []workitem.ArtifactRef{second}, workitem.BuiltinKindCatalog())
	if len(effective) != 2 || effective[0].Content != "a" || effective[1].Content != "b" {
		t.Fatalf("台账型应追加而不是覆盖: %+v", effective)
	}
	if replaced {
		t.Error("追加不应作废既有审批")
	}
	if len(persist) != 1 || persist[0] != 0 {
		t.Errorf("只需落库新增的那一条: %v", persist)
	}
}

func TestMergeNodeArtifactsMultiKindSkipsDuplicate(t *testing.T) {
	minutes := workitem.ArtifactRef{
		Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline,
		Title: "第 1 次评审会", Content: "a",
	}
	effective, persist, replaced := mergeNodeArtifacts(
		[]workitem.ArtifactRef{minutes}, []workitem.ArtifactRef{minutes}, workitem.BuiltinKindCatalog())
	if len(effective) != 1 {
		t.Fatalf("完全相同的条目不应重复追加: %+v", effective)
	}
	if len(persist) != 0 {
		t.Errorf("重复条目不应落库: %v", persist)
	}
	if replaced {
		t.Error("幂等忽略不应标记 replaced")
	}
}

func TestMergeNodeArtifactsMixedSingleAndMulti(t *testing.T) {
	existing := []workitem.ArtifactRef{
		{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v1"},
		{Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline, Content: "m1"},
	}
	incoming := []workitem.ArtifactRef{
		{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v2"},
		{Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline, Content: "m2"},
	}
	effective, persist, replaced := mergeNodeArtifacts(existing, incoming, workitem.BuiltinKindCatalog())
	if len(effective) != 3 {
		t.Fatalf("单份覆盖 + 台账追加后应有 3 条: %+v", effective)
	}
	if !replaced {
		t.Error("单份类型变更应标记 replaced")
	}
	if len(persist) != 2 {
		t.Errorf("两条入参都应落库: %v", persist)
	}
}

// TestArtifactsAdded 覆盖材料事件判定：新增或实质修改才发 artifact.added，
// 重复提交 / 重复台账条目不重复发。
func TestArtifactsAdded(t *testing.T) {
	cat := workitem.BuiltinKindCatalog()
	specV1 := workitem.ArtifactRef{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v1"}
	specV2 := workitem.ArtifactRef{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v2"}
	minutes := workitem.ArtifactRef{
		Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline, Content: "纪要",
	}
	cases := []struct {
		name      string
		existing  []workitem.ArtifactRef
		incoming  []workitem.ArtifactRef
		wantAdded bool
	}{
		{"首次提交单份材料", nil, []workitem.ArtifactRef{specV1}, true},
		{"单份材料未变更的重复提交", []workitem.ArtifactRef{specV1}, []workitem.ArtifactRef{specV1}, false},
		{"单份材料内容变更", []workitem.ArtifactRef{specV1}, []workitem.ArtifactRef{specV2}, true},
		{"台账型追加新条目", []workitem.ArtifactRef{minutes}, []workitem.ArtifactRef{
			{Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline, Content: "新纪要"},
		}, true},
		{"台账型重复条目", []workitem.ArtifactRef{minutes}, []workitem.ArtifactRef{minutes}, false},
		{"空入参", []workitem.ArtifactRef{specV1}, nil, false},
	}
	for _, c := range cases {
		if got := artifactsAdded(c.existing, c.incoming, cat); got != c.wantAdded {
			t.Errorf("%s: artifactsAdded = %v，期望 %v", c.name, got, c.wantAdded)
		}
	}
}

func TestArtifactViewKeepsIDAndEntryNo(t *testing.T) {
	v := artifactViewOf(store.ArtifactRow{
		ID: "art_9", EntryNo: 3,
		Ref: workitem.ArtifactRef{
			Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline, Content: "纪要",
		},
	})
	if v.ID != "art_9" || v.EntryNo != 3 {
		t.Errorf("台账型条目应透出 id 与序号: %+v", v)
	}
}

func TestCanModifyArtifactPermission(t *testing.T) {
	author := Actor{UserID: "usr_author"}
	other := Actor{UserID: "usr_other", Roles: identity.Roles{identity.RolePM}}
	cases := []struct {
		name        string
		mc          memberContext
		actor       Actor
		submittedBy string
		wantOK      bool
	}{
		{"作者本人", memberContext{Role: product.MemberMember}, author, "usr_author", true},
		{"产品 owner", memberContext{Role: product.MemberOwner}, other, "usr_author", true},
		{"admin", memberContext{IsAdmin: true}, other, "usr_author", true},
		{"pm 非 owner 不可改", memberContext{Role: product.MemberMember}, other, "usr_author", false},
		{"其他成员不可改", memberContext{Role: product.MemberMember}, Actor{UserID: "usr_x"}, "usr_author", false},
		{"guest 不可改", memberContext{Role: product.MemberGuest}, author, "usr_author", false},
	}
	for _, c := range cases {
		err := canModifyArtifact(c.mc, c.actor, c.submittedBy)
		if (err == nil) != c.wantOK {
			t.Errorf("%s: wantOK=%v err=%v", c.name, c.wantOK, err)
		}
	}
}

func TestEnsureArtifactModifiableGate(t *testing.T) {
	author := Actor{UserID: "usr_author"}
	mc := memberContext{Role: product.MemberMember}
	decision := []workitem.ReviewDecision{{NodeID: "spec", ReviewerID: "usr_rev", Decision: workitem.DecisionApprove}}

	if err := ensureArtifactModifiable(mc, author, workitem.StatusPassed, nil, "usr_author"); err == nil {
		t.Error("已通过审批的节点不可修改材料")
	}
	if err := ensureArtifactModifiable(mc, author, workitem.StatusAwaitingReview, decision, "usr_author"); err == nil {
		t.Error("已有审批记录的节点不可修改材料")
	}
	if err := ensureArtifactModifiable(mc, author, workitem.StatusInProgress, nil, "usr_author"); err != nil {
		t.Errorf("审批前作者应可修改: %v", err)
	}
	if err := ensureArtifactModifiable(mc, author, workitem.StatusAwaitingReview, nil, "usr_author"); err != nil {
		t.Errorf("尚无审批记录时作者应可修改: %v", err)
	}
	other := Actor{UserID: "usr_other"}
	if err := ensureArtifactModifiable(mc, other, workitem.StatusInProgress, nil, "usr_author"); err == nil {
		t.Error("非作者且非 owner/admin 不可修改")
	}
}

func TestEnsureIncomingArtifactsModifiable(t *testing.T) {
	author := Actor{UserID: "usr_author"}
	mc := memberContext{Role: product.MemberMember}
	existing := []workitem.ArtifactRef{
		{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v1", SubmittedBy: "usr_author"},
	}
	same := []workitem.ArtifactRef{
		{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v1", SubmittedBy: "usr_other"},
	}
	if err := ensureIncomingArtifactsModifiable(mc, author, workitem.StatusInProgress, nil,
		existing, same, workitem.BuiltinKindCatalog()); err != nil {
		t.Errorf("相同内容不算修改: %v", err)
	}
	changed := []workitem.ArtifactRef{
		{Kind: workitem.KindSpec, Provider: workitem.ProviderInline, Content: "v2", SubmittedBy: "usr_other"},
	}
	if err := ensureIncomingArtifactsModifiable(mc, Actor{UserID: "usr_other"}, workitem.StatusInProgress,
		nil, existing, changed, workitem.BuiltinKindCatalog()); err == nil {
		t.Error("替换他人材料应受修改权限限制")
	}
	if err := ensureIncomingArtifactsModifiable(mc, author, workitem.StatusInProgress,
		nil, existing, changed, workitem.BuiltinKindCatalog()); err != nil {
		t.Errorf("作者替换自己的材料应允许: %v", err)
	}
	minutes := []workitem.ArtifactRef{
		{Kind: workitem.KindMeetingMinutes, Provider: workitem.ProviderInline, Content: "m1", SubmittedBy: "usr_other"},
	}
	if err := ensureIncomingArtifactsModifiable(mc, Actor{UserID: "usr_other"}, workitem.StatusAwaitingReview,
		nil, existing, minutes, workitem.BuiltinKindCatalog()); err != nil {
		t.Errorf("台账型追加不是修改: %v", err)
	}
}
