package workitem

import (
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/identity"
)

func TestIntermediateDocIsMultiKind(t *testing.T) {
	if !KindIntermediateDoc.Valid() {
		t.Fatal("intermediate_doc 应是已定义类型")
	}
	if !KindIntermediateDoc.Multi() {
		t.Error("intermediate_doc 应为台账型（同节点可多份）")
	}
	for _, p := range []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile} {
		if !ProviderAllowed(KindIntermediateDoc, p) {
			t.Errorf("intermediate_doc 应允许来自 %s", p)
		}
	}
	if ProviderAllowed(KindIntermediateDoc, ProviderGit) {
		t.Error("intermediate_doc 不应来自 git")
	}
}

func TestRequirementClarificationIsSingleKind(t *testing.T) {
	if !KindRequirementClarification.Valid() {
		t.Fatal("requirement_clarification 应是已定义类型")
	}
	if KindRequirementClarification.Multi() {
		t.Error("requirement_clarification 应为单份型，不应声明台账语义")
	}
	for _, p := range []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile} {
		if !ProviderAllowed(KindRequirementClarification, p) {
			t.Errorf("requirement_clarification 应允许来自 %s", p)
		}
	}
	if ProviderAllowed(KindRequirementClarification, ProviderGit) {
		t.Error("requirement_clarification 不应来自 git")
	}
}

func TestMeetingMinutesIsMultiKind(t *testing.T) {
	if !KindMeetingMinutes.Valid() {
		t.Fatal("meeting_minutes 应是已定义类型")
	}
	if !KindMeetingMinutes.Multi() {
		t.Error("meeting_minutes 应为台账型（同节点可多份）")
	}
	if KindSpec.Multi() || KindFile.Multi() {
		t.Error("单份类型不应声明多份语义")
	}
	for _, p := range []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile} {
		if !ProviderAllowed(KindMeetingMinutes, p) {
			t.Errorf("meeting_minutes 应允许来自 %s", p)
		}
	}
	if ProviderAllowed(KindMeetingMinutes, ProviderGit) {
		t.Error("meeting_minutes 不应来自 git")
	}
}

func TestKindCatalogMultiKeysExcludesFromRounds(t *testing.T) {
	cat := BuiltinKindCatalog()
	cat[ArtifactKind("customer_note")] = ArtifactKindSpec{
		Key: "customer_note", Label: "客户记录", Multi: true,
		Providers: []ArtifactProvider{ProviderInline},
	}
	got := cat.MultiKeys()
	want := map[string]bool{
		string(KindMeetingMinutes):  true,
		string(KindIntermediateDoc): true,
		"customer_note":             true,
	}
	if len(got) != len(want) {
		t.Fatalf("台账型类型 key 数量不符: got %v want %v", got, want)
	}
	for _, k := range got {
		if !want[k] {
			t.Errorf("不应把 %q 当作台账型类型", k)
		}
		delete(want, k)
	}
	if len(want) != 0 {
		t.Errorf("缺少台账型类型: %v", want)
	}
	// 单份类型不能进入归档排除列表。
	for _, k := range got {
		if k == string(KindSpec) {
			t.Errorf("单份类型 %q 不应出现在 MultiKeys 中", KindSpec)
		}
	}
}

func TestArtifactProviderKindMatrix(t *testing.T) {
	// 不变量 14：pr 只能来自 git / svn。
	if !ProviderAllowed(KindPR, ProviderGit) || !ProviderAllowed(KindPR, ProviderSVN) {
		t.Error("pr 应允许 git/svn")
	}
	if ProviderAllowed(KindPR, ProviderOutline) || ProviderAllowed(KindPR, ProviderInline) {
		t.Error("pr 不允许 outline/inline")
	}
	// pre_review 只承载平台内 Markdown。
	if !ProviderAllowed(KindPreReview, ProviderInline) {
		t.Error("pre_review 应允许 inline")
	}
	if ProviderAllowed(KindPreReview, ProviderURL) || ProviderAllowed(KindPreReview, ProviderGit) {
		t.Error("pre_review 不允许外部 provider")
	}
	for kind := range builtinKindCatalog {
		if ProviderAllowed(kind, ProviderRedmine) {
			t.Errorf("材料 %s 不允许来自 redmine（redmine 仅用于外链）", kind)
		}
	}
}

func TestKindCatalogSupportsCustomKinds(t *testing.T) {
	cat := BuiltinKindCatalog()
	custom := ArtifactKind("customer_note")
	cat[custom] = ArtifactKindSpec{
		Key: custom, Label: "客户记录", Multi: true,
		Providers: []ArtifactProvider{ProviderInline, ProviderFile},
	}
	if !cat.Valid(custom) || !cat.Multi(custom) {
		t.Error("自定义类型应出现在目录中且可声明台账型")
	}
	if !cat.ProviderAllowed(custom, ProviderInline) || cat.ProviderAllowed(custom, ProviderGit) {
		t.Error("自定义类型的来源白名单应生效")
	}
	ref := ref(custom, ProviderInline, "")
	ref.Content = "客户提出的问题"
	if err := ref.ValidateRefWith(cat); err != nil {
		t.Errorf("目录内自定义类型应通过材料校验: %v", err)
	}
	// 不在目录里的类型仍被拒绝（防止绕过注册表）。
	ghost := ref
	ghost.Kind = "ghost_kind"
	if err := ghost.ValidateRefWith(cat); err == nil {
		t.Error("目录外类型应被拒绝")
	}
}

func TestGateValidateWithCatalog(t *testing.T) {
	cat := BuiltinKindCatalog()
	cat["customer_note"] = ArtifactKindSpec{
		Key: "customer_note", Label: "客户记录",
		Providers: []ArtifactProvider{ProviderInline},
	}
	gate := Gate{Approvals: 1, Roles: []identity.Role{identity.RoleReviewer},
		Artifacts: []ArtifactRequirement{{Kind: "customer_note", Required: true}}}
	if err := gate.ValidateWith(cat); err != nil {
		t.Fatalf("目录内类型应通过门禁校验: %v", err)
	}
	// 结构校验本身不查注册表（运行期可加载含停用类型的旧模板）。
	if err := gate.Validate(); err != nil {
		t.Errorf("结构校验不应依赖类型注册表: %v", err)
	}
	gate.Artifacts[0].Kind = "ghost_kind"
	if err := gate.ValidateWith(cat); err == nil {
		t.Error("目录外类型应在 ValidateWith 被拒绝")
	}
}

func ref(kind ArtifactKind, provider ArtifactProvider, url string) ArtifactRef {
	return ArtifactRef{Kind: kind, Provider: provider, URL: url, NodeID: "n1", SubmittedBy: "usr"}
}

func TestValidateRef(t *testing.T) {
	// 合法：outline 规格。
	if err := ref(KindSpec, ProviderOutline, "https://outline.x.com/d/1").ValidateRef(); err != nil {
		t.Errorf("合法 outline 规格: %v", err)
	}
	// 不变量 14：svn 的 research_report。
	if err := ref(KindResearchReport, ProviderSVN, "https://svn.example.com/r/1").ValidateRef(); err == nil {
		t.Error("research_report 不允许来自 svn")
	}
	// URL 缺失 / 非法。
	if err := ref(KindPR, ProviderGit, "").ValidateRef(); err == nil {
		t.Error("git 材料必须有 URL")
	}
	if err := ref(KindPR, ProviderGit, "not-a-url").ValidateRef(); err == nil {
		t.Error("URL 必须是绝对地址")
	}
	if err := ref(KindPR, ProviderGit, "ftp://example.com/r/1").ValidateRef(); err == nil {
		t.Error("仅支持 http/https")
	}
	// inline 材料带 URL 非法；缺内容非法。
	badInline := ArtifactRef{Kind: KindPreReview, Provider: ProviderInline,
		URL: "https://x.com", NodeID: "n1", SubmittedBy: "usr"}
	if err := badInline.ValidateRef(); err == nil {
		t.Error("inline 材料不应携带 URL")
	}
	if err := (ArtifactRef{Kind: KindPreReview, Provider: ProviderInline, NodeID: "n1", SubmittedBy: "usr"}).ValidateRef(); err == nil {
		t.Error("inline 材料必须有内容")
	}
	// 未绑定节点 / 提交人。
	if err := (ArtifactRef{Kind: KindSpec, Provider: ProviderOutline, URL: "https://o.x/d/1"}).ValidateRef(); err == nil {
		t.Error("材料必须绑定节点与提交人")
	}
}

func TestGateValidate(t *testing.T) {
	valid := Gate{Approvals: 1, Roles: []identity.Role{identity.RoleReviewer}, Mode: GateModeAll,
		Artifacts: []ArtifactRequirement{{Kind: KindSpec, Required: true}}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法门禁: %v", err)
	}
	// any 模式多人审批应拒绝（语义含糊）。
	if err := (Gate{Approvals: 2, Roles: []identity.Role{identity.RoleReviewer}, Mode: GateModeAny}).Validate(); err == nil {
		t.Error("any + approvals>1 应拒绝")
	}
	// 空角色 / 零审批 / 重复材料。
	if err := (Gate{Approvals: 1}).Validate(); err == nil {
		t.Error("缺角色应拒绝")
	}
	if err := (Gate{Approvals: 0, Roles: []identity.Role{identity.RoleReviewer}}).Validate(); err == nil {
		t.Error("零审批应拒绝")
	}
	dup := Gate{Approvals: 1, Roles: []identity.Role{identity.RoleReviewer},
		Artifacts: []ArtifactRequirement{{Kind: KindSpec}, {Kind: KindSpec}}}
	if err := dup.Validate(); err == nil {
		t.Error("重复材料声明应拒绝")
	}
}

func TestReviewDecision(t *testing.T) {
	// 驳回必须写理由。
	r := ReviewDecision{NodeID: "n1", ReviewerID: "u1", Decision: DecisionReject}
	if err := r.Validate(); err == nil {
		t.Error("无理由驳回应拒绝")
	}
	r.Comment = "结论不成立"
	if err := r.Validate(); err != nil {
		t.Errorf("有理由驳回: %v", err)
	}
	if err := (ReviewDecision{NodeID: "n1", ReviewerID: "u1", Decision: Decision("maybe")}).Validate(); err == nil {
		t.Error("未知决策应拒绝")
	}
}

func TestRolesHasAny(t *testing.T) {
	rs := identity.Roles{identity.RoleDev}
	if rs.HasAny(identity.RoleReviewer) {
		t.Error("dev 不含 reviewer")
	}
	if rs.HasAny(identity.RoleAdmin) {
		t.Error("dev 不含 admin")
	}
	admin := identity.Roles{identity.RoleDev, identity.RoleAdmin}
	if !admin.HasAny(identity.RoleReviewer, identity.RolePM) {
		t.Error("admin 应恒有评审权")
	}
}
