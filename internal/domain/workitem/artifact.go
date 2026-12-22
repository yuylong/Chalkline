package workitem

import (
	"fmt"
	"net/url"
	"strings"
)

// ArtifactKind 是材料类型（docs/domain/model.md Artifact 表）。
type ArtifactKind string

const (
	KindResearchReport           ArtifactKind = "research_report"           // 竞品调研、技术调研
	KindTechSpike                ArtifactKind = "tech_spike"                // 关键技术验证
	KindSpec                     ArtifactKind = "spec"                      // 需求规格
	KindRequirementClarification ArtifactKind = "requirement_clarification" // 需求澄清
	KindDesign                   ArtifactKind = "design"                    // 技术设计
	KindTestPlan                 ArtifactKind = "test_plan"                 // 测试设计
	KindTestCases                ArtifactKind = "test_cases"                // 用例集
	KindTestExecution            ArtifactKind = "test_execution"            // 测试执行记录
	KindTestReport               ArtifactKind = "test_report"               // 测试报告
	KindPR                       ArtifactKind = "pr"                        // 代码改动
	KindSummary                  ArtifactKind = "summary"                   // 迭代/任务总结
	KindMeetingMinutes           ArtifactKind = "meeting_minutes"           // 会议纪要（台账型：同节点可多份）
	KindIntermediateDoc          ArtifactKind = "intermediate_doc"          // 中间文档（台账型：过程结果随时追加）
	KindPreReview                ArtifactKind = "pre_review"                // AI 预评审自查报告（inline）
	KindFile                     ArtifactKind = "file"                      // 其他证据附件
)

// Valid 报告材料类型是否内置定义。
func (k ArtifactKind) Valid() bool {
	_, ok := builtinKindCatalog.Spec(k)
	return ok
}

// ArtifactKindSpec 是材料类型定义：展示名、允许来源、单份/台账语义。
// 内置类型由代码声明（见 builtinArtifactKindSpecs），自定义类型存 artifact_kinds 表。
type ArtifactKindSpec struct {
	Key         ArtifactKind
	Label       string
	Description string
	Providers   []ArtifactProvider
	// Multi 为 true 表示台账型：同节点同类型可多份，提交即追加。
	Multi    bool
	Builtin  bool
	Archived bool
}

// builtinArtifactKindSpecs 是内置材料类型（与 docs/domain/model.md Artifact 表一致）。
var builtinArtifactKindSpecs = []ArtifactKindSpec{
	{Key: KindResearchReport, Label: "调研报告", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindTechSpike, Label: "技术验证", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderGit, ProviderSVN, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindSpec, Label: "需求规格", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindRequirementClarification, Label: "需求澄清", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindDesign, Label: "技术设计", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindTestPlan, Label: "测试设计", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindTestCases, Label: "用例集", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderFile, ProviderInline, ProviderURL}},
	{Key: KindTestExecution, Label: "测试执行记录", Builtin: true,
		Providers: []ArtifactProvider{ProviderFile, ProviderURL, ProviderInline}},
	{Key: KindTestReport, Label: "测试报告", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderFile, ProviderInline, ProviderURL}},
	{Key: KindPR, Label: "代码改动", Builtin: true,
		Providers: []ArtifactProvider{ProviderGit, ProviderSVN}},
	{Key: KindSummary, Label: "总结", Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindMeetingMinutes, Label: "会议纪要", Multi: true, Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	{Key: KindIntermediateDoc, Label: "中间文档", Multi: true, Builtin: true,
		Providers: []ArtifactProvider{ProviderOutline, ProviderInline, ProviderURL, ProviderFile}},
	// pre_review 是提交人侧 Agent 的自查报告，只承载平台内 Markdown（docs/domain/skill.md）。
	{Key: KindPreReview, Label: "AI 自查报告", Builtin: true,
		Providers: []ArtifactProvider{ProviderInline}},
	{Key: KindFile, Label: "附件", Builtin: true,
		Providers: []ArtifactProvider{ProviderFile, ProviderURL}},
}

// KindCatalog 是生效的材料类型注册表（内置 + 库内自定义）。
// 归档类型仍在表内：既有模板与既有材料继续可读，只是不出现在新建下拉框。
type KindCatalog map[ArtifactKind]ArtifactKindSpec

// builtinKindCatalog 由 builtinArtifactKindSpecs 构造（只读）。
var builtinKindCatalog = func() KindCatalog {
	out := make(KindCatalog, len(builtinArtifactKindSpecs))
	for _, s := range builtinArtifactKindSpecs {
		out[s.Key] = s
	}
	return out
}()

// BuiltinKindCatalog 返回内置类型目录的副本（测试与无库场景兜底）。
func BuiltinKindCatalog() KindCatalog {
	out := make(KindCatalog, len(builtinKindCatalog))
	for k, v := range builtinKindCatalog {
		out[k] = v
	}
	return out
}

// Spec 取类型定义。
func (c KindCatalog) Spec(kind ArtifactKind) (ArtifactKindSpec, bool) {
	s, ok := c[kind]
	return s, ok
}

// Valid 报告类型是否已在目录中定义。
func (c KindCatalog) Valid(kind ArtifactKind) bool {
	_, ok := c[kind]
	return ok
}

// Multi 报告类型是否允许同节点多份（未知类型按单份处理）。
func (c KindCatalog) Multi(kind ArtifactKind) bool {
	s, ok := c[kind]
	return ok && s.Multi
}

// MultiKeys 返回台账型材料类型 key 列表。
// 台账型文档不参与评审轮次（round_no 恒 0）：评审驳回封存归档单份文档时排除这些类型。
func (c KindCatalog) MultiKeys() []string {
	out := make([]string, 0)
	for k, s := range c {
		if s.Multi {
			out = append(out, string(k))
		}
	}
	return out
}

// ProviderAllowed 报告 kind 与 provider 是否匹配（不变量 14）。
func (c KindCatalog) ProviderAllowed(kind ArtifactKind, provider ArtifactProvider) bool {
	s, ok := c[kind]
	if !ok {
		return false
	}
	for _, p := range s.Providers {
		if p == provider {
			return true
		}
	}
	return false
}

// Multi 报告内置类型是否允许同节点多份（追加式台账）。
// 自定义类型请用 KindCatalog.Multi（目录来自 artifact_kinds）。
func (k ArtifactKind) Multi() bool { return builtinKindCatalog.Multi(k) }

// ArtifactProvider 是材料引用的外部来源（docs/domain/model.md）。
type ArtifactProvider string

const (
	ProviderGit     ArtifactProvider = "git"
	ProviderSVN     ArtifactProvider = "svn"
	ProviderOutline ArtifactProvider = "outline"
	ProviderRedmine ArtifactProvider = "redmine"
	ProviderFile    ArtifactProvider = "file"
	ProviderURL     ArtifactProvider = "url"
	ProviderInline  ArtifactProvider = "inline"
)

func (p ArtifactProvider) Valid() bool {
	switch p {
	case ProviderGit, ProviderSVN, ProviderOutline, ProviderRedmine,
		ProviderFile, ProviderURL, ProviderInline:
		return true
	}
	return false
}

// ProviderAllowed 报告内置类型的 kind 与 provider 是否匹配（不变量 14）。
func ProviderAllowed(kind ArtifactKind, provider ArtifactProvider) bool {
	return builtinKindCatalog.ProviderAllowed(kind, provider)
}

// ArtifactMeta 是外部系统的引用快照（标题/版本/状态，docs/domain/model.md Artifact.snapshot）。
// 仅用于展示与审计；外部内容变化不回写（integrations.md「同步方向」）。
type ArtifactMeta struct {
	Title   string
	Version string
	Status  string
}

// ArtifactRef 是材料的引用——不是内容。材料与「提交人 + 提交节点」绑定，不可跨节点复用。
type ArtifactRef struct {
	Kind        ArtifactKind
	Provider    ArtifactProvider
	URL         string // 外部定位；inline 时为空
	ExternalID  string // 外部系统的稳定标识，用于去重与回查，不要求所有 provider 支持
	Title       string // 快照：便于展示与审计，外部内容变化不回写
	Summary     string // 纯文本摘要：控制台列表三行预览；不参与换版与门禁判定
	Content     string // 仅 provider=inline 时承载平台内 Markdown 说明
	NodeID      string // 绑定提交节点
	SubmittedBy string
}

// ValidateRef 校验材料引用存在且格式合法（不变量 14）。
// 门禁只校验引用存在与格式，不要求外部系统实时可访问——外围系统挂了不该阻断评审。
// 无库场景（测试 / 内置逻辑）用内置目录兜底。
func (a ArtifactRef) ValidateRef() error { return a.ValidateRefWith(nil) }

// ValidateRefWith 按给定目录校验材料引用存在且格式合法（不变量 14）。
func (a ArtifactRef) ValidateRefWith(cat KindCatalog) error {
	if cat == nil {
		cat = BuiltinKindCatalog()
	}
	if !cat.Valid(a.Kind) {
		return fmt.Errorf("未知材料类型 %q", a.Kind)
	}
	if !a.Provider.Valid() {
		return fmt.Errorf("未知 provider %q", a.Provider)
	}
	if !cat.ProviderAllowed(a.Kind, a.Provider) {
		return fmt.Errorf("材料 %q 不允许来自 provider %q（不变量 14）", a.Kind, a.Provider)
	}
	if a.NodeID == "" {
		return fmt.Errorf("材料必须绑定提交节点（node_id 为空）")
	}
	if a.SubmittedBy == "" {
		return fmt.Errorf("材料必须绑定提交人（submitted_by 为空）")
	}
	if a.Provider == ProviderInline {
		if strings.TrimSpace(a.Content) == "" {
			return fmt.Errorf("inline 材料必须有内容")
		}
		if a.URL != "" {
			return fmt.Errorf("inline 材料不应携带外部 URL")
		}
		return nil
	}
	if a.URL == "" {
		return fmt.Errorf("provider %q 的材料必须有 URL", a.Provider)
	}
	u, err := url.Parse(a.URL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("材料 URL %q 非法，需为绝对地址", a.URL)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("材料 URL %q 仅支持 http/https", a.URL)
	}
	return nil
}
