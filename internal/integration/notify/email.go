package notify

// email.go：事件邮件的 HTML 模板与渲染（docs/domain/integrations.md「投递规则」）。
// 每类邮件事件一个正文模板（evt_<event>），共用统一布局（frame_head / frame_foot）
// 与事实表（facts）。发送前把动态信息填入模板：展示一律以显示信息为准，内部 ID
// 放在括号里（如「设计评审」（node_review））；全部动态值经 html/template 自动
// 转义。正文只含业务事实的展示形态，不携带材料内容。

import (
	"fmt"
	"html/template"
	"mime"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

// EmailData 是一封事件邮件的动态信息（app 层按事件解析，server 组装层注入）。
// 字段以显示名为主；内部 ID 由各 Ref 方法拼进括号。
type EmailData struct {
	ProductName     string
	ProductID       string
	WorkItemTitle   string // 任务标题 / 迭代名
	WorkItemNumber  string // CHK-12 / CHK-IT3
	WorkItemType    string // task | iteration
	WorkItemID      string
	NodeName        string
	NodeID          string
	ActorName       string // 评审人 / 被指派人显示名
	ActorID         string
	OverdueHours    float64 // gate.overdue / gate.escalated 的超期时长
	IterationStatus string  // iteration.closed 的收尾状态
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
}

func eventAccent(eventType string) string {
	if c, ok := eventAccents[eventType]; ok {
		return c
	}
	return emailAccentInfo
}

// withID 展示串 + 括号内内部 ID；显示名缺失退化为 ID，显示名即 ID 时不重复。
func withID(display, id string) string {
	switch {
	case display == "":
		return id
	case id == "" || display == id:
		return display
	default:
		return display + "（" + id + "）"
	}
}

// TypeLabel 工作项类型中文名（默认任务）。
func (d EmailData) TypeLabel() string {
	if d.WorkItemType == "iteration" {
		return "迭代"
	}
	return "任务"
}

// ProductRef 产品展示串：墨线平台（prd_1）。
func (d EmailData) ProductRef() string { return withID(d.ProductName, d.ProductID) }

// WorkItemRef 工作项展示串：任务 CHK-12「用户登录开发」（tsk_1）。
func (d EmailData) WorkItemRef() string {
	if d.WorkItemTitle == "" && d.WorkItemID == "" {
		return ""
	}
	name := d.WorkItemTitle
	if name != "" {
		name = "「" + name + "」"
	}
	ref := withID(name, d.WorkItemID)
	if d.WorkItemNumber != "" {
		ref = d.WorkItemNumber + ref
	}
	return d.TypeLabel() + " " + ref
}

// NodeRef 节点展示串：设计评审（node_review）。
func (d EmailData) NodeRef() string { return withID(d.NodeName, d.NodeID) }

// ActorRef 操作者展示串：张三（usr_1）。
func (d EmailData) ActorRef() string { return withID(d.ActorName, d.ActorID) }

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

// factRow 是事实表的一行（K/V 均为展示串，模板负责转义）。
type factRow struct {
	K, V string
}

// eventRows 依事件类型组装事实表行（空值行自动省略）。
func eventRows(eventType string, d EmailData) []factRow {
	rows := make([]factRow, 0, 5)
	add := func(k, v string) {
		if v != "" {
			rows = append(rows, factRow{K: k, V: v})
		}
	}
	add("产品", d.ProductRef())
	add("工作项", d.WorkItemRef())
	switch eventType {
	case "node.ready", "node.passed", "node.rejected",
		"gate.pending", "gate.overdue", "gate.escalated":
		add("节点", d.NodeRef())
	case "task.assigned":
		add("负责人", d.ActorRef())
	case "task.cancel_requested", "task.cancelled", "task.cancel_rejected":
		// 中止类事件：工作项行已足够，理由与决策意见在控制台任务详情查看。
	case "iteration.closed":
		add("收尾状态", d.StatusLabel())
	}
	switch eventType {
	case "node.passed", "node.rejected":
		add("评审人", d.ActorRef())
	case "gate.overdue", "gate.escalated":
		add("超期时长", d.OverdueRef())
	}
	return rows
}

// emailView 是全部邮件模板的统一入参：横幅框架 + 事件元数据 + 动态信息 + 事实表。
type emailView struct {
	Title  string // 横幅标题（事件标签）
	Accent string // 横幅配色
	Time   string // 页脚展示的事件产生时间

	EventType   string // 通用模板展示的事件元数据
	SubjectType string
	SubjectID   string

	Data EmailData // 业务动态信息（回退模板时为零值）
	Rows []factRow // 事实表行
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
<span style="font-size:15px;font-weight:bold;color:#ffffff;">墨线 Chalkline</span>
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
如需了解详情或调整通知，请登录 Chalkline 控制台。
</p>
</td></tr>
</table>
</body>
</html>{{end}}

{{define "facts"}}
{{if .}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin-top:12px;border-collapse:collapse;">
{{range .}}
<tr>
<td style="padding:6px 12px;border:1px solid #e4e7ec;background-color:#fafbfc;color:#8a94a0;font-size:13px;white-space:nowrap;width:96px;">{{.K}}</td>
<td style="padding:6px 12px;border:1px solid #e4e7ec;color:#33383f;font-size:13px;">{{.V}}</td>
</tr>
{{end}}
</table>
{{end}}
{{end}}

{{define "evt_node_ready"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的节点 {{.Data.NodeRef}} 已就绪，现在可以开始推进。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_node_passed"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的节点 {{.Data.NodeRef}} 已通过评审，可以继续下一步。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_node_rejected"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的节点 {{.Data.NodeRef}} 被驳回，请按评审意见修改后重新提交。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_gate_pending"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的节点 {{.Data.NodeRef}} 已提交评审，等待审批。请前往控制台查看材料并完成审批。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_gate_overdue"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的节点 {{.Data.NodeRef}} 的评审已超过 SLA{{if .Data.OverdueRef}}（{{.Data.OverdueRef}}）{{end}}，请尽快处理。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_gate_escalated"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的节点 {{.Data.NodeRef}} 的评审超时已升级{{if .Data.OverdueRef}}（已等待{{.Data.OverdueRef}}）{{end}}，请产品 owner 与管理员及时跟进。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_assigned"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 已指派{{if .Data.ActorRef}}给 {{.Data.ActorRef}}{{end}}，请及时开始。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_cancel_requested"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的负责人发起了中止请求，等待产品 owner / pm 审批。请前往控制台任务详情查看理由并裁决。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_cancelled"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 已中止：审批通过，任务转为 cancelled 终态，历史与留痕完整保留。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_task_cancel_rejected"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} 的中止请求被驳回，请查看驳回理由；如仍需终止可修正后重新发起。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_iteration_closed"}}
{{template "frame_head" .}}
<p>{{.Data.WorkItemRef}} {{.Data.StatusLabel}}，感谢本迭代的协作与投入。</p>
{{template "facts" .Rows}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_generic"}}
{{template "frame_head" .}}
<p>Chalkline 事件 <b>{{.EventType}}</b> 已发生，涉及对象：{{.SubjectType}} {{.SubjectID}}。</p>
<p>对象可能已被删除或暂无法解析详情，请登录控制台查看。</p>
{{template "frame_foot" .}}
{{end}}

{{define "evt_test"}}
{{template "frame_head" .}}
<p>这是一封来自 Chalkline 控制台「邮箱配置」页的测试邮件。收到本邮件即表示当前发件配置有效。</p>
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

// renderEventEmail 渲染一封事件邮件：返回已编码主题与 HTML 正文。
// hasData=false（主体已删除或未注入解析器）时用通用模板展示事件元数据。
func renderEventEmail(ev store.OutboxRow, label string, d EmailData, hasData bool) (string, []byte, error) {
	view := emailView{
		Title:       label,
		Accent:      eventAccent(ev.EventType),
		Time:        ev.CreatedAt.Format("2006-01-02 15:04"),
		EventType:   ev.EventType,
		SubjectType: ev.SubjectType,
		SubjectID:   ev.SubjectID,
	}
	if hasData {
		view.Data = d
		view.Rows = eventRows(ev.EventType, d)
	}
	var out strings.Builder
	if err := emailTemplates.ExecuteTemplate(&out, eventTemplate(ev.EventType, hasData), view); err != nil {
		return "", nil, fmt.Errorf("渲染事件邮件失败: %w", err)
	}
	return encodeSubject(emailSubject(label, d, hasData)), []byte(out.String()), nil
}

// renderTestEmail 渲染测试邮件正文（管理台「发送测试邮件」按钮）。
func renderTestEmail() ([]byte, error) {
	view := emailView{Title: "测试邮件", Accent: emailAccentInfo,
		Time: time.Now().Format("2006-01-02 15:04")}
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
	return "[Chalkline] " + label + "：" + d.WorkItemNumber + title
}

// encodeSubject 按 RFC 2047 编码主题（中文主题对旧客户端兼容）。
func encodeSubject(s string) string { return mime.QEncoding.Encode("utf-8", s) }
