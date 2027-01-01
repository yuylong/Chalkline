package notify

// email.go：事件邮件的 HTML 模板与渲染（docs/domain/integrations.md「投递规则」）。
// 每类邮件事件一个正文模板（evt_<event>），共用统一布局（frame_head / frame_foot）
// 与事实表（facts）。发送前把动态信息填入模板：展示一律用显示名与业务编号
// （产品括号内是 key 如 CHK，人员括号内是登录名），不展示内部 ID；全部动态值经
// html/template 自动转义。正文附带操作对象的三行摘要（任务描述/迭代目标、
// 节点材料摘要），超过三行以 ... 省略，不携带材料正文全文。
// 关键对象（产品 / 工作项 / 节点）与正文底部主按钮渲染为控制台深层链接，收件人
// 点一下就跳到对应页面；ConsoleURL 未配置时自动退化为纯文本（不留死链）。

import (
	"fmt"
	"html/template"
	"mime"
	"net/url"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

// EmailData 是一封事件邮件的动态信息（app 层按事件解析，server 组装层注入）。
// 字段以显示名与业务编号为主；内部 ID 仅用于生成链接路径，不用于展示。
type EmailData struct {
	ProductName     string
	ProductKey      string // 产品编号前缀（如 CHK），展示在括号内
	ProductID       string
	WorkItemTitle   string // 任务标题 / 迭代名
	WorkItemNumber  string // CHK-12 / CHK-IT3
	WorkItemType    string // task | iteration
	WorkItemID      string
	WorkItemSummary string // 任务描述 / 迭代目标（摘要原文，模板做三行预览）
	NodeName        string
	NodeID          string
	ActorName       string // 评审人 / 被指派人显示名
	ActorUsername   string // 评审人 / 被指派人登录名（括号内展示）
	ActorID         string
	OverdueHours    float64 // gate.overdue / gate.escalated 的超期时长
	IterationStatus string  // iteration.closed 的收尾状态
	// ReviewComment 是驳回意见原文：node.rejected 为评审意见，task.cancel_rejected 为驳回理由。
	ReviewComment string
	Artifacts     []EmailArtifactSummary
	// AddedArtifacts 是本次事件新增 / 补挂 / 拷贝的材料（artifact.added 事实表展示用）。
	AddedArtifacts []EmailArtifactSummary
	// Locale 是收件语境语言（取主要操作人的界面语言偏好；空或 zh-CN = 中文，en-US = 英文）。
	// 英文品牌头只显示「Chalkline」，中文在右侧附小号「墨线」。
	Locale string
	// ConsoleURL 是控制台对外地址（CHALKLINE_CONSOLE_URL 或管理台保存值）；空 = 不生成链接。
	ConsoleURL string
}

// EmailArtifactSummary 是邮件里展示的节点材料摘要项。
type EmailArtifactSummary struct {
	ID      string
	Title   string
	Kind    string // 材料类型展示名
	Summary string // 摘要原文（为空时 app 层已回退到正文）
}

// emailRef 是正文里的一处引用：Text 为展示串（模板负责转义），URL 为空则只展示文字。
type emailRef struct {
	Text string
	URL  string
}

// emailCTA 是正文底部的主行动按钮（URL 为空则不渲染）。
type emailCTA struct {
	URL   string
	Label string
	Color string
}

// 主题横幅配色（按事件语义）。
const (
	emailAccentInfo    = "#2563eb" // 蓝：可开始 / 待审批 / 已指派
	emailAccentSuccess = "#16a34a" // 绿：已通过 / 已收尾
	emailAccentWarning = "#d97706" // 橙：超期提醒
	emailAccentDanger  = "#dc2626" // 红：驳回 / 升级
)

// eventAccents 事件类型 → 横幅配色。
var eventAccents = map[string]string{
	"iteration.created":     emailAccentInfo,
	"node.started":          emailAccentInfo,
	"node.ready":            emailAccentInfo,
	"node.passed":           emailAccentSuccess,
	"node.rejected":         emailAccentDanger,
	"gate.pending":          emailAccentInfo,
	"gate.overdue":          emailAccentWarning,
	"gate.escalated":        emailAccentDanger,
	"task.assigned":         emailAccentInfo,
	"task.cancel_requested": emailAccentWarning,
	"task.cancelled":        emailAccentDanger,
	"task.cancel_rejected":  emailAccentDanger,
	"iteration.closed":      emailAccentSuccess,
	"artifact.added":        emailAccentInfo,
}

func eventAccent(eventType string) string {
	if c, ok := eventAccents[eventType]; ok {
		return c
	}
	return emailAccentInfo
}

// withLabel 展示串 + 括号内业务编号/登录名；两者均缺时返回空串。
// 内部 ID 不作为括号内容展示（收件人只关心业务编号与人员姓名）。
func withLabel(display, label string) string {
	display = strings.TrimSpace(display)
	label = strings.TrimSpace(label)
	switch {
	case display == "":
		return label
	case label == "" || display == label:
		return display
	default:
		return display + "（" + label + "）"
	}
}

// summaryPreviewRunesPerLine 是三行摘要预览的单行字符预算（600px 容器、13px 字体近似值）。
const summaryPreviewRunesPerLine = 38

// summaryPreview 把摘要规范为最多 3 行：折叠硬回车与多余空白（与控制台列表一致，
// 避免硬回车白占行高），超过三行预算则截断并以 "..." 省略。
func summaryPreview(raw string) string {
	lines := strings.Split(raw, "\n")
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts = append(parts, line)
	}
	text := strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
	if text == "" {
		return ""
	}
	limit := summaryPreviewRunesPerLine * 3
	r := []rune(text)
	if len(r) <= limit {
		return text
	}
	// 回退到最近的空格，避免截断在英文单词中间；找不到空格时直接按字符截断。
	cut := r[:limit]
	if idx := strings.LastIndex(string(cut), " "); idx > 0 {
		trimmed := strings.TrimSpace(string(cut)[:idx])
		if len([]rune(trimmed)) > 0 {
			return trimmed + "..."
		}
	}
	return strings.TrimSpace(string(cut)) + "..."
}

// isEnglishLocale 报告界面语言是否为英文（en 开头）；其余按中文处理。
func isEnglishLocale(locale string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en")
}

// IsEnglish 报告邮件是否按英文语境渲染（品牌头不显示中文名「墨线」）。
func (d EmailData) IsEnglish() bool { return isEnglishLocale(d.Locale) }

// TypeLabel 工作项类型中文名（默认任务）。
func (d EmailData) TypeLabel() string {
	if d.WorkItemType == "iteration" {
		return "迭代"
	}
	return "任务"
}

// link 拼接控制台深层链接；ConsoleURL 为空或路径为空时返回空串（模板退化为纯文本）。
func (d EmailData) link(path string) string {
	base := strings.TrimRight(strings.TrimSpace(d.ConsoleURL), "/")
	if base == "" || path == "" {
		return ""
	}
	return base + path
}

// workItemPath 工作项详情页路径：任务 → /tasks/:id，迭代 → /iterations/:id。
func (d EmailData) workItemPath() string {
	if d.WorkItemID == "" {
		return ""
	}
	if d.WorkItemType == "iteration" {
		return "/iterations/" + url.PathEscape(d.WorkItemID)
	}
	return "/tasks/" + url.PathEscape(d.WorkItemID)
}

// WorkItemURL 工作项详情页地址（控制台 URL 未配置时为空）。
func (d EmailData) WorkItemURL() string { return d.link(d.workItemPath()) }

// NodeURL 节点所在页面：迭代 → /iterations/:id/node/:nodeId；任务 → 任务详情页。
func (d EmailData) NodeURL() string {
	if d.NodeID == "" {
		return ""
	}
	if d.WorkItemType == "iteration" {
		return d.link(d.workItemPath() + "/node/" + url.PathEscape(d.NodeID))
	}
	return d.WorkItemURL()
}

// ReviewQueueURL 待我审批队列地址（评审相关事件的第二入口）。
func (d EmailData) ReviewQueueURL() string { return d.link("/reviews") }

// ProductURL 产品详情页地址。
func (d EmailData) ProductURL() string {
	if d.ProductID == "" {
		return ""
	}
	return d.link("/products/" + url.PathEscape(d.ProductID))
}

// ProductRef 产品展示串：墨线平台（CHK）。括号内为产品编号前缀（key），不用内部 ID。
func (d EmailData) ProductRef() emailRef {
	return emailRef{Text: withLabel(d.ProductName, d.ProductKey), URL: d.ProductURL()}
}

// WorkItemRef 工作项展示串：任务 CHK-12「用户登录开发」。
func (d EmailData) WorkItemRef() emailRef {
	if d.WorkItemTitle == "" && d.WorkItemNumber == "" {
		return emailRef{}
	}
	name := d.WorkItemTitle
	if name != "" {
		name = "「" + name + "」"
	}
	ref := d.WorkItemNumber + name
	if ref == "" {
		ref = d.WorkItemTitle
	}
	return emailRef{Text: strings.TrimSpace(d.TypeLabel() + " " + ref), URL: d.WorkItemURL()}
}

// NodeRef 节点展示串：设计评审。节点名无法解析时给「当前节点」，不暴露内部 ID。
func (d EmailData) NodeRef() emailRef {
	name := strings.TrimSpace(d.NodeName)
	if name == "" && d.NodeID != "" {
		name = "当前节点"
	}
	return emailRef{Text: name, URL: d.NodeURL()}
}

// ActorRef 操作者展示串：张三（zhangsan）。括号内为登录名，控制台无成员详情页故不加链接。
func (d EmailData) ActorRef() emailRef {
	return emailRef{Text: withLabel(d.ActorName, d.ActorUsername)}
}

// WorkItemSummaryPreview 工作项摘要（任务描述 / 迭代目标）三行预览。
func (d EmailData) WorkItemSummaryPreview() string { return summaryPreview(d.WorkItemSummary) }

// SummaryTitle 摘要块标题：迭代为「迭代目标摘要」，任务为「任务摘要」。
func (d EmailData) SummaryTitle() string {
	if d.WorkItemType == "iteration" {
		return "迭代目标摘要"
	}
	return "任务摘要"
}

// OverdueRef 超期时长展示串（无数值时为空，模板据此省略）。
func (d EmailData) OverdueRef() string {
	if d.OverdueHours <= 0 {
		return ""
	}
	return fmt.Sprintf("约 %.1f 小时", d.OverdueHours)
}

// StatusLabel 迭代收尾状态中文名。
func (d EmailData) StatusLabel() string {
	if d.IterationStatus == "cancelled" {
		return "已取消"
	}
	return "已收尾"
}

// DocumentURL 文档全屏展示页地址（/documents/:scope/:workItemId/:artifactId）；
// ConsoleURL 未配置或缺少材料 / 工作项 ID 时为空。
func (d EmailData) DocumentURL(artifactID string) string {
	if artifactID == "" || d.WorkItemID == "" || d.WorkItemType == "" {
		return ""
	}
	return d.link("/documents/" + url.PathEscape(d.WorkItemType) + "/" +
		url.PathEscape(d.WorkItemID) + "/" + url.PathEscape(artifactID))
}

// artifactSummaryView 是模板里的一条材料摘要（三行预览 + 标题/类型/全屏链接）。
type artifactSummaryView struct {
	Title   string
	Kind    string
	Preview string
	URL     string
}

// AddedArtifactRef 新增材料的表格展示串：单条时附文档全屏链接，多条以顿号连接；
// 无新增材料信息时返回空（模板省略该行）。
func (d EmailData) AddedArtifactRef() emailRef {
	if len(d.AddedArtifacts) == 0 {
		return emailRef{}
	}
	titles := make([]string, 0, len(d.AddedArtifacts))
	for _, a := range d.AddedArtifacts {
		title := strings.TrimSpace(a.Title)
		if title == "" {
			title = strings.TrimSpace(a.Kind)
		}
		if title == "" {
			title = "未命名材料"
		}
		titles = append(titles, title)
	}
	ref := emailRef{Text: strings.Join(titles, "、")}
	if len(d.AddedArtifacts) == 1 {
		ref.URL = d.DocumentURL(strings.TrimSpace(d.AddedArtifacts[0].ID))
	}
	return ref
}

// ArtifactSummaries 返回节点材料摘要视图（正文渲染用；空摘要项省略）。
func (d EmailData) ArtifactSummaries() []artifactSummaryView {
	out := make([]artifactSummaryView, 0, len(d.Artifacts))
	for _, a := range d.Artifacts {
		preview := summaryPreview(a.Summary)
		title := strings.TrimSpace(a.Title)
		if preview == "" && title == "" {
			continue
		}
		out = append(out, artifactSummaryView{
			Title: title, Kind: strings.TrimSpace(a.Kind), Preview: preview,
			URL: d.DocumentURL(strings.TrimSpace(a.ID)),
		})
	}
	return out
}

// factRow 是事实表的一行（K/V 均为展示串，模板负责转义；V 可带控制台链接）。
type factRow struct {
	K string
	V emailRef
}

// eventRows 依事件类型组装事实表行（空值行自动省略）。
func eventRows(eventType string, d EmailData) []factRow {
	rows := make([]factRow, 0, 5)
	add := func(k string, v emailRef) {
		if v.Text != "" {
			rows = append(rows, factRow{K: k, V: v})
		}
	}
	add("产品", d.ProductRef())
	add("工作项", d.WorkItemRef())
	switch eventType {
	case "node.started", "node.ready", "node.passed", "node.rejected",
		"gate.pending", "gate.overdue", "gate.escalated", "artifact.added":
		add("节点", d.NodeRef())
	case "task.assigned":
		add("负责人", d.ActorRef())
	case "task.cancel_requested", "task.cancelled", "task.cancel_rejected":
		// 中止类事件：工作项行已足够，理由与决策意见在控制台任务详情查看。
	case "iteration.closed":
		add("收尾状态", emailRef{Text: d.StatusLabel()})
	}
	switch eventType {
	case "node.started":
		add("开始人", d.ActorRef())
	case "node.passed", "node.rejected":
		add("评审人", d.ActorRef())
	case "artifact.added":
		add("材料", d.AddedArtifactRef())
		add("操作人", d.ActorRef())
	case "gate.overdue", "gate.escalated":
		add("超期时长", emailRef{Text: d.OverdueRef()})
	}
	return rows
}

// ctaFor 依事件类型给出正文底部的主行动按钮（未配置控制台 URL 时不渲染）。
func (d EmailData) ctaFor(eventType string) emailCTA {
	label, target := "打开"+d.TypeLabel()+"详情", d.WorkItemURL()
	switch eventType {
	case "gate.pending", "gate.overdue", "gate.escalated":
		label = "前往审批"
		if u := d.NodeURL(); u != "" {
			target = u
		}
	case "task.assigned":
		label = "查看任务详情"
	case "artifact.added":
		label = "查看节点"
		if u := d.NodeURL(); u != "" {
			target = u
		}
	case "iteration.created":
		label = "查看迭代详情"
	case "iteration.closed":
		label = "查看迭代详情"
	}
	if target == "" {
		return emailCTA{}
	}
	return emailCTA{URL: target, Label: label, Color: eventAccent(eventType)}
}

// emailView 是全部邮件模板的统一入参：横幅框架 + 事件元数据 + 动态信息 + 事实表。
type emailView struct {
	Title  string        // 横幅标题（事件标签）
	Accent string        // 横幅配色
	Time   template.HTML // 页脚展示的事件产生时间（仅由 time.Time 生成，含 UTC 偏移标注）
	// English 为真时品牌头只显示「Chalkline」，不附中文名「墨线」。
	English bool

	EventType   string // 通用模板展示的事件元数据
	SubjectType string
	SubjectID   string

	Data EmailData // 业务动态信息（回退模板时为零值）
	Rows []factRow // 事实表行
	CTA  emailCTA  // 正文底部主按钮（URL 为空则不渲染）

	// 摘要预览（最多三行；空则不渲染对应块）。
	SummaryTitle    string
	WorkItemSummary string
	Artifacts       []artifactSummaryView

	// CommentTitle 是驳回意见块的标题；ReviewComment 非空时渲染（内容换行保留）。
	CommentTitle  string
	ReviewComment string

	// HomeURL 是控制台首页地址（页脚「登录控制台」链接；空则不渲染链接）。
	HomeURL string
}

// CommentLines 把驳回意见按行拆分，模板经 html/template 逐行转义并用 <br> 保留换行。
func (v emailView) CommentLines() []string {
	raw := strings.ReplaceAll(v.ReviewComment, "\r\n", "\n")
	parts := strings.Split(raw, "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// emailTemplateSrc 是全部邮件模板：统一布局 + 按事件正文 + 事实表。
// 布局用表格与内联样式（邮件客户端普遍不加载 <style> 与外部资源）。
const emailTemplateSrc = `
{{define "frame_head"}}<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.Title}}</title>
</head>
<body style="margin:0;padding:0;background-color:#f4f5f7;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#f4f5f7;padding:24px 12px;font-family:'Segoe UI','PingFang SC','Microsoft YaHei',Helvetica,Arial,sans-serif;">
<tr><td align="center">
<table role="presentation" width="600" cellpadding="0" cellspacing="0" border="0" style="max-width:600px;width:100%;background-color:#ffffff;border:1px solid #e4e7ec;border-radius:8px;overflow:hidden;">
<tr><td style="padding:14px 24px;background-color:#1f2d3d;">
<span style="font-size:15px;font-weight:bold;color:#ffffff;">Chalkline</span>{{if not .English}}<span style="font-size:12px;font-weight:normal;color:#cbd5e1;margin-left:6px;">墨线</span>{{end}}
</td></tr>
<tr><td style="padding:20px 24px 0 24px;">
<h1 style="margin:0;font-size:18px;line-height:26px;color:{{.Accent}};">{{.Title}}</h1>
</td></tr>
<tr><td style="padding:12px 24px 20px 24px;font-size:14px;line-height:22px;color:#33383f;">
{{end}}

{{define "frame_foot"}}
</td></tr>
</table>
<p style="max-width:600px;margin:12px auto 0 auto;font-size:12px;line-height:18px;color:#8a94a0;">
此邮件由 Chalkline 平台按事件自动发送（{{.Time}}），请勿直接回复。<br>
如需了解详情或调整通知，请登录{{if .HomeURL}} <a href="{{.HomeURL}}" style="color:#2563eb;text-decoration:none;">Chalkline 控制台</a>{{else}} Chalkline 控制台{{end}}。
</p>
</td></tr>
</table>
</body>
</html>{{end}}

{{define "ref"}}{{if .URL}}<a href="{{.URL}}" style="color:#2563eb;text-decoration:none;">{{.Text}}</a>{{else}}{{.Text}}{{end}}{{end}}

{{define "cta"}}{{if .URL}}<p style="margin:16px 0 0 0;"><a href="{{.URL}}" style="display:inline-block;padding:8px 18px;background-color:{{.Color}};color:#ffffff;font-size:14px;line-height:20px;text-decoration:none;border-radius:4px;">{{.Label}}</a></p>{{end}}{{end}}

{{define "facts"}}
{{if .}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin-top:12px;border-collapse:collapse;">
{{range .}}
<tr>
<td style="padding:6px 12px;border:1px solid #e4e7ec;background-color:#fafbfc;color:#8a94a0;font-size:13px;white-space:nowrap;width:96px;">{{.K}}</td>
<td style="padding:6px 12px;border:1px solid #e4e7ec;color:#33383f;font-size:13px;">{{template "ref" .V}}</td>
</tr>
{{end}}
</table>
{{end}}
{{end}}

{{define "overview"}}
{{if .WorkItemSummary}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin-top:12px;">
<tr>
<td style="padding:10px 14px;background-color:#f8fafc;border-left:3px solid #94a3b8;border-radius:4px;">
<div style="margin:0 0 4px 0;font-size:12px;line-height:18px;color:#64748b;">{{.SummaryTitle}}</div>
<div style="margin:0;font-size:13px;line-height:20px;color:#33383f;word-break:break-word;">{{.WorkItemSummary}}</div>
</td>
</tr>
</table>
{{end}}
{{if .Artifacts}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin-top:12px;">
<tr>
<td style="padding:10px 14px;background-color:#f8fafc;border-left:3px solid #94a3b8;border-radius:4px;">
<div style="margin:0 0 6px 0;font-size:12px;line-height:18px;color:#64748b;">节点材料摘要</div>
{{range $i, $a := .Artifacts}}
{{if $i}}<div style="margin:10px 0 6px 0;border-top:1px solid #e2e8f0;"></div>{{end}}
<div style="margin:0 0 2px 0;font-size:13px;line-height:20px;color:#1f2d3d;font-weight:bold;word-break:break-word;">{{if $a.URL}}<a href="{{$a.URL}}" style="color:#1f2d3d;text-decoration:none;">{{if $a.Title}}{{$a.Title}}{{else}}未命名材料{{end}}</a>{{else}}{{if $a.Title}}{{$a.Title}}{{else}}未命名材料{{end}}{{end}}{{if $a.Kind}} <span style="font-weight:normal;font-size:12px;color:#8a94a0;">· {{$a.Kind}}</span>{{end}}</div>
{{if $a.Preview}}<div style="margin:0;font-size:13px;line-height:20px;color:#475569;word-break:break-word;">{{$a.Preview}}</div>{{end}}
{{end}}
</td>
</tr>
</table>
{{end}}
{{end}}

{{define "evt_node_started"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 已开始推进{{if .Data.ActorRef.Text}}（开始人：{{template "ref" .Data.ActorRef}}）{{end}}。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_node_ready"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 已就绪，现在可以开始推进。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_node_passed"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 已通过评审，可以继续下一步。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "review_comment"}}
{{if .CommentLines}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin-top:12px;">
<tr>
<td style="padding:10px 14px;background-color:#fef2f2;border-left:3px solid #dc2626;border-radius:4px;">
<div style="margin:0 0 4px 0;font-size:12px;line-height:18px;color:#b91c1c;">{{.CommentTitle}}</div>
<div style="margin:0;font-size:13px;line-height:20px;color:#33383f;word-break:break-word;">{{range $i, $l := .CommentLines}}{{if $i}}<br>{{end}}{{$l}}{{end}}</div>
</td>
</tr>
</table>
{{end}}
{{end}}

{{define "evt_node_rejected"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 被驳回，请按评审意见修改后重新提交。</p>
{{template "review_comment" .}}
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_gate_pending"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 已提交评审，等待审批。请前往控制台查看材料并完成审批{{if .Data.ReviewQueueURL}}（也可在 <a href="{{.Data.ReviewQueueURL}}" style="color:#2563eb;text-decoration:none;">待我审批</a> 队列处理）{{end}}。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_gate_overdue"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 的评审已超过 SLA{{if .Data.OverdueRef}}（{{.Data.OverdueRef}}）{{end}}，请尽快处理{{if .Data.ReviewQueueURL}}（可在 <a href="{{.Data.ReviewQueueURL}}" style="color:#2563eb;text-decoration:none;">待我审批</a> 队列查看）{{end}}。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_gate_escalated"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 的评审超时已升级{{if .Data.OverdueRef}}（已等待{{.Data.OverdueRef}}）{{end}}，请产品 owner 与管理员及时跟进{{if .Data.ReviewQueueURL}}（可在 <a href="{{.Data.ReviewQueueURL}}" style="color:#2563eb;text-decoration:none;">待我审批</a> 队列查看）{{end}}。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_assigned"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 已指派{{if .Data.ActorRef.Text}}给 {{template "ref" .Data.ActorRef}}{{end}}，请及时开始。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_cancel_requested"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的负责人发起了中止请求，等待产品 owner / pm 审批。请前往控制台任务详情查看理由并裁决。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_cancelled"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 已中止：审批通过，任务转为 cancelled 终态，历史与留痕完整保留。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_cancel_rejected"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的中止请求被驳回，请查看驳回理由；如仍需终止可修正后重新发起。</p>
{{template "review_comment" .}}
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_artifact_added"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} 的节点 {{template "ref" .Data.NodeRef}} 新增了材料{{if .Data.ActorRef.Text}}（操作人：{{template "ref" .Data.ActorRef}}）{{end}}。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_iteration_created"}}
{{template "frame_head" .}}
<p>产品 {{template "ref" .Data.ProductRef}} 新建了迭代 {{template "ref" .Data.WorkItemRef}}，请前往控制台查看。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_iteration_closed"}}
{{template "frame_head" .}}
<p>{{template "ref" .Data.WorkItemRef}} {{.Data.StatusLabel}}，感谢本迭代的协作与投入。</p>
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_generic"}}
{{template "frame_head" .}}
<p>Chalkline 事件 <b>{{.EventType}}</b> 已发生。</p>
<p>对象可能已被删除或暂无法解析详情，请登录控制台查看。</p>
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_test"}}
{{template "frame_head" .}}
<p>这是一封来自 Chalkline 控制台「邮箱配置」页的测试邮件。收到本邮件即表示当前发件配置有效。</p>
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}
`

// emailTemplates 是解析好的模板集（启动时一次性解析，之后只读）。
var emailTemplates = template.Must(template.New("email").Parse(emailTemplateSrc))

// eventTemplate 事件类型 → 正文模板名；无动态信息或未知事件回退通用模板。
func eventTemplate(eventType string, hasData bool) string {
	if !hasData {
		return "evt_generic"
	}
	name := "evt_" + strings.ReplaceAll(eventType, ".", "_")
	if emailTemplates.Lookup(name) == nil {
		return "evt_generic"
	}
	return name
}

// loadLocation 把 IANA 时区名转为 *time.Location；空串或非法值返回 nil（回退 time.Local）。
func loadLocation(tz string) *time.Location {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil
	}
	return loc
}

// emailTime 把事件时间转到目标时区后格式化并附 UTC 偏移标注（数据库读出为 UTC）。
// loc 为 nil 时回退进程本地时区（容器部署由 TZ 控制，compose 默认 Asia/Shanghai；未设置回退 UTC）。
func emailTime(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	local := t.In(loc)
	_, offset := local.Zone()
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	return fmt.Sprintf("%s (UTC%s%02d:%02d)", local.Format("2006-01-02 15:04"),
		sign, offset/3600, (offset%3600)/60)
}

// renderEventEmail 渲染一封事件邮件：返回已编码主题与 HTML 正文。
// hasData=false（主体已删除或未注入解析器）时用通用模板展示事件元数据；
// loc 为本封邮件正文时间的展示时区（nil = 进程默认时区）。
func renderEventEmail(ev store.OutboxRow, label string, d EmailData, hasData bool, loc *time.Location) (string, []byte, error) {
	view := emailView{
		Title:       label,
		Accent:      eventAccent(ev.EventType),
		Time:        template.HTML(emailTime(ev.CreatedAt, loc)),
		English:     d.IsEnglish(),
		EventType:   ev.EventType,
		SubjectType: ev.SubjectType,
		SubjectID:   ev.SubjectID,
	}
	if hasData {
		view.Data = d
		view.Rows = eventRows(ev.EventType, d)
		view.SummaryTitle = d.SummaryTitle()
		view.WorkItemSummary = d.WorkItemSummaryPreview()
		view.Artifacts = d.ArtifactSummaries()
		view.ReviewComment = strings.TrimSpace(d.ReviewComment)
		switch ev.EventType {
		case "node.rejected":
			view.CommentTitle = "评审意见"
		case "task.cancel_rejected":
			view.CommentTitle = "驳回理由"
		}
	}
	view.HomeURL = d.link("/")
	view.CTA = d.ctaFor(ev.EventType)
	var out strings.Builder
	if err := emailTemplates.ExecuteTemplate(&out, eventTemplate(ev.EventType, hasData), view); err != nil {
		return "", nil, fmt.Errorf("渲染事件邮件失败: %w", err)
	}
	return encodeSubject(emailSubject(label, d, hasData)), []byte(out.String()), nil
}

// renderTestEmail 渲染测试邮件正文（管理台「发送测试邮件」按钮）；
// consoleURL 非空时给出「打开控制台」按钮，便于收件人验证链接可用。
func renderTestEmail(consoleURL, locale string, loc *time.Location) ([]byte, error) {
	d := EmailData{ConsoleURL: consoleURL}
	view := emailView{Title: "测试邮件", Accent: emailAccentInfo,
		Time:    template.HTML(emailTime(time.Now(), loc)),
		English: isEnglishLocale(locale),
		HomeURL: d.link("/"),
		CTA:     emailCTA{URL: d.link("/"), Label: "打开控制台", Color: emailAccentInfo}}
	var out strings.Builder
	if err := emailTemplates.ExecuteTemplate(&out, "evt_test", view); err != nil {
		return nil, fmt.Errorf("渲染测试邮件失败: %w", err)
	}
	return []byte(out.String()), nil
}

// emailSubject 主题：标签 + 工作项编号与标题（超长标题截断，保持主题可读）。
func emailSubject(label string, d EmailData, hasData bool) string {
	if !hasData || d.WorkItemNumber == "" {
		return "[Chalkline] " + label
	}
	title := d.WorkItemTitle
	if r := []rune(title); len(r) > 24 {
		title = string(r[:24]) + "…"
	}
	if title == "" {
		return "[Chalkline] " + label + "：" + d.WorkItemNumber
	}
	return "[Chalkline] " + label + "：" + d.WorkItemNumber + " " + title
}

// encodeSubject 按 RFC 2047 编码主题（中文主题对旧客户端兼容）。
func encodeSubject(s string) string { return mime.QEncoding.Encode("utf-8", s) }
