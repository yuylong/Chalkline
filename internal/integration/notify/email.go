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
	IterationName   string // 所属迭代名（任务事件为所属迭代；迭代事件为迭代自身）
	IterationNumber string // 所属迭代编号（CHK-IT3）
	IterationID     string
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

// Localize 按邮件语言返回对应文案（zh = 中文，en = 英文）。
func (d EmailData) Localize(zh, en string) string {
	if d.IsEnglish() {
		return en
	}
	return zh
}

// label 按邮件语言拼装「显示名（业务编号 / 登录名）」。
func (d EmailData) label(display, extra string) string {
	if !d.IsEnglish() {
		return withLabel(display, extra)
	}
	display = strings.TrimSpace(display)
	extra = strings.TrimSpace(extra)
	switch {
	case display == "":
		return extra
	case extra == "" || display == extra:
		return display
	default:
		return display + " (" + extra + ")"
	}
}

// quote 按邮件语言给名称加书名号 / 引号。
func (d EmailData) quote(s string) string {
	if d.IsEnglish() {
		return `"` + s + `"`
	}
	return "「" + s + "」"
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

// TypeLabel 工作项类型展示名（默认任务）。
func (d EmailData) TypeLabel() string {
	if d.WorkItemType == "iteration" {
		return d.Localize("迭代", "Iteration")
	}
	return d.Localize("任务", "Task")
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

// iterationInfo 归一化所属迭代信息：任务取任务所属迭代，迭代事件取迭代自身。
func (d EmailData) iterationInfo() (name, number, id string) {
	name = strings.TrimSpace(d.IterationName)
	number = strings.TrimSpace(d.IterationNumber)
	id = strings.TrimSpace(d.IterationID)
	if d.WorkItemType == "iteration" {
		if name == "" {
			name = strings.TrimSpace(d.WorkItemTitle)
		}
		if number == "" {
			number = strings.TrimSpace(d.WorkItemNumber)
		}
		if id == "" {
			id = strings.TrimSpace(d.WorkItemID)
		}
	}
	return name, number, id
}

// IterationURL 所属迭代详情页地址（控制台 URL 未配置时为空）。
func (d EmailData) IterationURL() string {
	_, _, id := d.iterationInfo()
	if id == "" {
		return ""
	}
	return d.link("/iterations/" + url.PathEscape(id))
}

// IterationRef 所属迭代展示串（迭代名，缺省回退迭代编号）。
func (d EmailData) IterationRef() emailRef {
	name, number, _ := d.iterationInfo()
	text := name
	if text == "" {
		text = number
	}
	return emailRef{Text: text, URL: d.IterationURL()}
}

// ProductRef 产品展示串：墨线平台（CHK）。括号内为产品编号前缀（key），不用内部 ID。
func (d EmailData) ProductRef() emailRef {
	return emailRef{Text: d.label(d.ProductName, d.ProductKey), URL: d.ProductURL()}
}

// WorkItemRef 工作项展示串：任务 CHK-12「用户登录开发」。
func (d EmailData) WorkItemRef() emailRef {
	title := strings.TrimSpace(d.WorkItemTitle)
	number := strings.TrimSpace(d.WorkItemNumber)
	if title == "" && number == "" {
		return emailRef{}
	}
	body := number
	if title != "" {
		if body != "" && d.IsEnglish() {
			body += " "
		}
		body += d.quote(title)
	}
	return emailRef{Text: strings.TrimSpace(d.TypeLabel() + " " + body), URL: d.WorkItemURL()}
}

// NodeRef 节点展示串：设计评审。节点名无法解析时给「当前节点」，不暴露内部 ID。
func (d EmailData) NodeRef() emailRef {
	name := strings.TrimSpace(d.NodeName)
	if name == "" && strings.TrimSpace(d.NodeID) != "" {
		name = d.Localize("当前节点", "Current node")
	}
	return emailRef{Text: name, URL: d.NodeURL()}
}

// ActorRef 操作者展示串：张三（zhangsan）。括号内为登录名，控制台无成员详情页故不加链接。
func (d EmailData) ActorRef() emailRef {
	return emailRef{Text: d.label(d.ActorName, d.ActorUsername)}
}

// WorkItemSummaryPreview 工作项摘要（任务描述 / 迭代目标）三行预览。
func (d EmailData) WorkItemSummaryPreview() string { return summaryPreview(d.WorkItemSummary) }

// SummaryTitle 摘要块标题：迭代为「迭代目标摘要」，任务为「任务摘要」。
func (d EmailData) SummaryTitle() string {
	if d.WorkItemType == "iteration" {
		return d.Localize("迭代目标摘要", "Iteration goal summary")
	}
	return d.Localize("任务摘要", "Task summary")
}

// OverdueRef 超期时长展示串（无数值时为空，模板据此省略）。
func (d EmailData) OverdueRef() string {
	if d.OverdueHours <= 0 {
		return ""
	}
	return d.Localize(fmt.Sprintf("约 %.1f 小时", d.OverdueHours),
		fmt.Sprintf("about %.1f hours", d.OverdueHours))
}

// StatusLabel 迭代收尾状态展示名。
func (d EmailData) StatusLabel() string {
	if d.IterationStatus == "cancelled" {
		return d.Localize("已取消", "Cancelled")
	}
	return d.Localize("已收尾（关闭）", "Closed")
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

// AddedArtifactRef 新增材料的表格展示串：单条时附文档全屏链接，多条以顿号 / 逗号连接；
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
			title = d.Localize("未命名材料", "Untitled artifact")
		}
		titles = append(titles, title)
	}
	ref := emailRef{Text: strings.Join(titles, d.Localize("、", ", "))}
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
		if title == "" {
			title = d.Localize("未命名材料", "Untitled artifact")
		}
		out = append(out, artifactSummaryView{
			Title: title, Kind: strings.TrimSpace(a.Kind), Preview: preview,
			URL: d.DocumentURL(strings.TrimSpace(a.ID)),
		})
	}
	return out
}

// AddedArtifactViews 返回本次新增 / 补挂 / 拷贝的材料清单视图。
func (d EmailData) AddedArtifactViews() []artifactSummaryView {
	out := make([]artifactSummaryView, 0, len(d.AddedArtifacts))
	for _, a := range d.AddedArtifacts {
		title := strings.TrimSpace(a.Title)
		if title == "" {
			title = strings.TrimSpace(a.Kind)
		}
		if title == "" {
			title = d.Localize("未命名材料", "Untitled artifact")
		}
		out = append(out, artifactSummaryView{
			Title: title, Kind: strings.TrimSpace(a.Kind),
			URL: d.DocumentURL(strings.TrimSpace(a.ID)),
		})
	}
	return out
}

// Breadcrumbs 上下文面包屑：产品 › 迭代 › 工作项 › 节点（缺省项自动省略，均带控制台链接）。
func (d EmailData) Breadcrumbs() []emailRef {
	out := make([]emailRef, 0, 4)
	add := func(r emailRef) {
		if strings.TrimSpace(r.Text) != "" {
			out = append(out, r)
		}
	}
	add(d.ProductRef())
	if d.WorkItemType == "iteration" {
		add(d.WorkItemRef())
	} else {
		add(d.IterationRef())
		add(d.WorkItemRef())
	}
	add(d.NodeRef())
	return out
}

// SecondaryLinks 正文底部次级链接：仅保留配置了控制台地址的对象，按 URL 去重。
func (d EmailData) SecondaryLinks() []emailRef {
	out := make([]emailRef, 0, 4)
	seen := map[string]bool{}
	add := func(r emailRef) {
		if strings.TrimSpace(r.URL) == "" || strings.TrimSpace(r.Text) == "" || seen[r.URL] {
			return
		}
		seen[r.URL] = true
		out = append(out, r)
	}
	add(d.ProductRef())
	if d.WorkItemType == "iteration" {
		add(d.WorkItemRef())
	} else {
		add(d.IterationRef())
		add(d.WorkItemRef())
	}
	add(d.NodeRef())
	return out
}

// workItemName 任务 / 迭代对象的展示名（编号 + 标题，缺省自动省略）。
func (d EmailData) workItemName() string {
	number := strings.TrimSpace(d.WorkItemNumber)
	title := strings.TrimSpace(d.WorkItemTitle)
	switch {
	case number == "":
		return title
	case title == "":
		return number
	default:
		return number + " " + title
	}
}

// itemDisplay 事件结论里的工作项展示名：迭代只展示迭代名（不重复编号）。
func (d EmailData) itemDisplay() string {
	if d.WorkItemType == "iteration" {
		if title := strings.TrimSpace(d.WorkItemTitle); title != "" {
			return title
		}
	}
	return d.workItemName()
}

// actorDisplay 事件结论里的操作人展示名（显示名优先，缺省回退登录名）。
func (d EmailData) actorDisplay() string {
	if name := strings.TrimSpace(d.ActorName); name != "" {
		return name
	}
	return strings.TrimSpace(d.ActorUsername)
}

// contextLabel 事件上下文展示串：迭代 › 工作项 · 节点。
func (d EmailData) contextLabel() string {
	iterName, _, _ := d.iterationInfo()
	item := d.itemDisplay()
	if d.WorkItemType == "iteration" {
		iterName = ""
	}
	parts := make([]string, 0, 2)
	if iterName != "" {
		parts = append(parts, iterName)
	}
	if item != "" && item != iterName {
		parts = append(parts, item)
	}
	ctx := strings.Join(parts, " › ")
	if node := strings.TrimSpace(d.NodeName); node != "" {
		if ctx != "" {
			ctx += " · " + node
		} else {
			ctx = node
		}
	} else if strings.TrimSpace(d.NodeID) != "" {
		current := d.Localize("当前节点", "Current node")
		if ctx != "" {
			ctx += " · " + current
		} else {
			ctx = current
		}
	}
	return ctx
}

// eventLead 用一句话概括事件（谁、对什么、做了什么、结果如何）。
// 数据缺失时逐级降级，不产生空句或内部 ID。
func (d EmailData) eventLead(eventType, label string) string {
	actor := d.actorDisplay()
	item := d.itemDisplay()
	itemRef := ""
	if item != "" {
		itemRef = d.quote(item)
	}
	ctxRef := ""
	if ctx := d.contextLabel(); ctx != "" {
		ctxRef = d.quote(ctx)
	}
	overdue := ""
	if ref := d.OverdueRef(); ref != "" {
		overdue = d.Localize("（已等待"+ref+"）", " (waiting "+ref+")")
	}
	switch eventType {
	case "node.started":
		if actor != "" && ctxRef != "" {
			return d.Localize(actor+" 已开始推进"+ctxRef+"节点", actor+" started node "+ctxRef)
		}
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点已开始推进", "Node "+ctxRef+" has started")
		}
	case "node.ready":
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点已就绪，现在可以开始推进", "Node "+ctxRef+" is ready to start")
		}
	case "node.passed":
		if actor != "" && ctxRef != "" {
			return d.Localize(actor+" 通过了"+ctxRef+"节点评审，可以继续下一步",
				actor+" approved node "+ctxRef+"; the workflow can continue")
		}
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点已通过评审，可以继续下一步",
				"Node "+ctxRef+" passed review; the workflow can continue")
		}
	case "node.rejected":
		if actor != "" && ctxRef != "" {
			return d.Localize(actor+" 驳回了"+ctxRef+"节点，请按评审意见修改后重新提交",
				actor+" rejected node "+ctxRef+"; please revise the artifacts and resubmit")
		}
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点被驳回，请按评审意见修改后重新提交",
				"Node "+ctxRef+" was rejected; please revise the artifacts and resubmit")
		}
	case "gate.pending":
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点已提交评审，等待审批",
				"Node "+ctxRef+" was submitted for review and is awaiting approval")
		}
	case "gate.overdue":
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点的评审已超过 SLA"+overdue,
				"Review of node "+ctxRef+" has exceeded SLA"+overdue)
		}
		return d.Localize("评审已超过 SLA"+overdue, "The review has exceeded SLA"+overdue)
	case "gate.escalated":
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点的评审超时已升级"+overdue,
				"Review of node "+ctxRef+" has escalated"+overdue)
		}
		return d.Localize("评审超时已升级"+overdue, "The review has escalated"+overdue)
	case "task.assigned":
		if itemRef != "" && actor != "" {
			return d.Localize("任务"+itemRef+"指派给 "+actor, "Task "+itemRef+" was assigned to "+actor)
		}
		if itemRef != "" {
			return d.Localize("任务"+itemRef+"已指派", "Task "+itemRef+" was assigned")
		}
	case "task.cancel_requested":
		if actor != "" && itemRef != "" {
			return d.Localize(actor+" 发起了任务"+itemRef+"的中止请求，等待审批",
				actor+" requested cancellation of task "+itemRef+"; it is awaiting approval")
		}
		if itemRef != "" {
			return d.Localize("任务"+itemRef+"发起了中止请求，等待审批",
				"Cancellation was requested for task "+itemRef+" and is awaiting approval")
		}
	case "task.cancelled":
		if itemRef != "" {
			return d.Localize("任务"+itemRef+"已中止", "Task "+itemRef+" was cancelled")
		}
	case "task.cancel_rejected":
		if itemRef != "" {
			return d.Localize("任务"+itemRef+"的中止请求被驳回",
				"Cancellation request for task "+itemRef+" was rejected")
		}
	case "artifact.added":
		what := d.Localize("材料", "artifacts")
		if count := len(d.AddedArtifacts); count > 0 {
			what = d.Localize(fmt.Sprintf(" %d 份材料", count), fmt.Sprintf("%d artifacts", count))
		}
		if actor != "" && ctxRef != "" {
			return d.Localize(actor+" 在"+ctxRef+"节点新增了"+what,
				actor+" added "+what+" to node "+ctxRef)
		}
		if ctxRef != "" {
			return d.Localize(ctxRef+"节点新增了"+what, "Node "+ctxRef+" has new "+what)
		}
	case "iteration.created":
		product := strings.TrimSpace(d.ProductName)
		if itemRef != "" && product != "" {
			return d.Localize("产品"+d.quote(product)+"新建了迭代"+itemRef,
				"Product "+d.quote(product)+" created iteration "+itemRef)
		}
		if itemRef != "" {
			return d.Localize("迭代"+itemRef+"已创建", "Iteration "+itemRef+" was created")
		}
	case "iteration.closed":
		if itemRef != "" {
			if d.IterationStatus == "cancelled" {
				return d.Localize("迭代"+itemRef+"已取消", "Iteration "+itemRef+" was cancelled")
			}
			return d.Localize("迭代"+itemRef+"已收尾（关闭）", "Iteration "+itemRef+" was closed")
		}
	}
	if ctxRef != "" {
		return d.Localize("事件"+d.quote(label)+"发生在"+ctxRef, "Event "+d.quote(label)+" occurred in "+ctxRef)
	}
	return d.Localize("事件"+d.quote(label)+"已发生", "Event "+d.quote(label)+" occurred")
}

// emailTodo 是「需要我做什么」待办提示区块。
type emailTodo struct {
	Title string
	Text  string
	CTA   emailCTA
}

// todoFor 依事件类型给出收件人待办提示（无需收件人行动的事件返回 nil）。
func (d EmailData) todoFor(eventType string) *emailTodo {
	var text string
	switch eventType {
	case "gate.pending":
		text = d.Localize("请前往控制台查看节点材料并完成审批。",
			"Review the node artifacts in the console and complete the approval.")
	case "gate.overdue":
		text = d.Localize("评审已超过 SLA，请尽快查看材料并完成审批。",
			"The review has exceeded SLA; please review the artifacts and complete the approval as soon as possible.")
	case "gate.escalated":
		text = d.Localize("评审超时已升级，请产品 owner 与管理员及时跟进并完成审批。",
			"The escalated review needs timely follow-up from the product owner or admin; please complete the approval.")
	case "node.ready":
		text = d.Localize("节点已就绪，请开始推进并提交材料。",
			"The node is ready; please start working on it and submit the artifacts.")
	case "node.rejected":
		text = d.Localize("请按评审意见修改材料后重新提交。",
			"Please revise the artifacts according to the review comment and resubmit.")
	case "task.assigned":
		text = d.Localize("任务已指派给你，请及时开始。",
			"The task has been assigned to you; please start promptly.")
	case "task.cancel_requested":
		text = d.Localize("请查看中止请求理由并完成裁决。",
			"Please review the cancellation request and make a decision.")
	case "task.cancel_rejected":
		text = d.Localize("请查看驳回理由；如仍需终止，可修正后重新发起。",
			"Please check the rejection reason; you can resubmit a corrected cancellation request if needed.")
	case "artifact.added":
		text = d.Localize("请查看本次新增 / 补挂 / 拷贝的材料。",
			"Please review the newly added, attached, or copied artifacts.")
	default:
		return nil
	}
	return &emailTodo{
		Title: d.Localize("需要我做什么", "What you need to do"),
		Text:  text,
		CTA:   d.ctaFor(eventType),
	}
}

// factRow 是事实表的一行（K/V 均为展示串，模板负责转义；V 可带控制台链接）。
type factRow struct {
	K string
	V emailRef
}

// eventRows 依事件类型组装事实表行（空值行自动省略）。
func eventRows(eventType string, d EmailData) []factRow {
	rows := make([]factRow, 0, 6)
	add := func(k string, v emailRef) {
		if strings.TrimSpace(v.Text) != "" {
			rows = append(rows, factRow{K: k, V: v})
		}
	}
	add(d.Localize("产品", "Product"), d.ProductRef())
	if d.WorkItemType == "iteration" {
		add(d.Localize("迭代", "Iteration"), d.WorkItemRef())
	} else {
		add(d.Localize("迭代", "Iteration"), d.IterationRef())
		add(d.Localize("工作项", "Work item"), d.WorkItemRef())
	}
	switch eventType {
	case "node.started", "node.ready", "node.passed", "node.rejected",
		"gate.pending", "gate.overdue", "gate.escalated", "artifact.added":
		add(d.Localize("节点", "Node"), d.NodeRef())
	case "task.assigned":
		add(d.Localize("负责人", "Assignee"), d.ActorRef())
	case "task.cancel_requested", "task.cancelled", "task.cancel_rejected":
		// 中止类事件：工作项行已足够，理由与决策意见在控制台任务详情查看。
	case "iteration.closed":
		add(d.Localize("收尾状态", "Status"), emailRef{Text: d.StatusLabel()})
	}
	switch eventType {
	case "node.started":
		add(d.Localize("开始人", "Started by"), d.ActorRef())
	case "node.passed", "node.rejected":
		add(d.Localize("评审人", "Reviewer"), d.ActorRef())
	case "task.cancel_requested":
		add(d.Localize("发起人", "Requested by"), d.ActorRef())
	case "artifact.added":
		add(d.Localize("材料", "Artifacts"), d.AddedArtifactRef())
		add(d.Localize("操作人", "Actor"), d.ActorRef())
	case "gate.overdue", "gate.escalated":
		add(d.Localize("超期时长", "Overdue"), emailRef{Text: d.OverdueRef()})
	}
	return rows
}

// ctaFor 依事件类型给出正文底部的主行动按钮（未配置控制台 URL 时不渲染）。
func (d EmailData) ctaFor(eventType string) emailCTA {
	label, target := d.Localize("打开"+d.TypeLabel()+"详情", "Open "+strings.ToLower(d.TypeLabel())), d.WorkItemURL()
	switch eventType {
	case "gate.pending", "gate.overdue", "gate.escalated":
		label = d.Localize("前往审批", "Go to review")
		if u := d.NodeURL(); u != "" {
			target = u
		}
	case "node.started", "node.ready", "node.passed", "node.rejected", "artifact.added":
		label = d.Localize("查看节点", "View node")
		if u := d.NodeURL(); u != "" {
			target = u
		}
	case "task.assigned", "task.cancel_requested", "task.cancelled", "task.cancel_rejected":
		label = d.Localize("查看任务", "View task")
	case "iteration.created", "iteration.closed":
		label = d.Localize("查看迭代详情", "View iteration")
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

	// 自上而下的信息层级：面包屑 → 一句话结论 → 待办提示 → 关键信息表 → 详情 → 直达链接。
	Breadcrumb []emailRef // 上下文面包屑（产品 › 迭代 › 工作项 › 节点）
	Lead       string     // 一句话事件结论
	Todo       *emailTodo // 「需要我做什么」待办提示（nil 不渲染）
	Rows       []factRow  // 关键信息表行
	CTA        emailCTA   // 正文底部主按钮（URL 为空则不渲染）
	Secondary  []emailRef // 底部次级链接（仅渲染已配置控制台地址的对象）

	// 摘要预览（最多三行；空则不渲染对应块）。
	SummaryTitle    string
	WorkItemSummary string
	ArtifactsTitle  string
	Artifacts       []artifactSummaryView
	AddedTitle      string
	AddedArtifacts  []artifactSummaryView

	// CommentTitle 是驳回意见块的标题；ReviewComment 非空时渲染（内容换行保留）。
	CommentTitle  string
	ReviewComment string

	SecondaryTitle string // 次级链接区块标题（含冒号）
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
<html lang="{{if .English}}en{{else}}zh-CN{{end}}">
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
{{if .English}}This email was sent automatically by the Chalkline platform for an event ({{.Time}}). Please do not reply.<br>
To view details or adjust notifications, sign in to {{if .HomeURL}}<a href="{{.HomeURL}}" style="color:#2563eb;text-decoration:none;">the Chalkline console</a>{{else}}the Chalkline console{{end}}.
{{else}}此邮件由 Chalkline 平台按事件自动发送（{{.Time}}），请勿直接回复。<br>
如需了解详情或调整通知，请登录{{if .HomeURL}} <a href="{{.HomeURL}}" style="color:#2563eb;text-decoration:none;">Chalkline 控制台</a>{{else}} Chalkline 控制台{{end}}。
{{end}}</p>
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

{{define "breadcrumb"}}{{if .Breadcrumb}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin:0 0 12px 0;">
<tr>
<td style="font-size:12px;line-height:18px;color:#64748b;word-break:break-word;">{{range $i, $c := .Breadcrumb}}{{if $i}} <span style="color:#94a3b8;margin:0 4px;">›</span> {{end}}{{template "ref" $c}}{{end}}</td>
</tr>
</table>
{{end}}{{end}}

{{define "todo"}}{{if .Todo}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin:0 0 12px 0;">
<tr>
<td style="padding:10px 14px;background-color:#f8fafc;border-left:3px solid {{.Accent}};border-radius:4px;">
<div style="margin:0 0 4px 0;font-size:12px;line-height:18px;color:#475569;font-weight:bold;">{{.Todo.Title}}</div>
<div style="margin:0;font-size:13px;line-height:20px;color:#1f2d3d;word-break:break-word;">{{.Todo.Text}}</div>
{{if .Todo.CTA.URL}}<p style="margin:8px 0 0 0;"><a href="{{.Todo.CTA.URL}}" style="display:inline-block;padding:6px 14px;background-color:{{.Todo.CTA.Color}};color:#ffffff;font-size:13px;line-height:18px;text-decoration:none;border-radius:4px;">{{.Todo.CTA.Label}}</a></p>{{end}}
</td>
</tr>
</table>
{{end}}{{end}}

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
<div style="margin:0 0 6px 0;font-size:12px;line-height:18px;color:#64748b;">{{.ArtifactsTitle}}</div>
{{range $i, $a := .Artifacts}}
{{if $i}}<div style="margin:10px 0 6px 0;border-top:1px solid #e2e8f0;"></div>{{end}}
<div style="margin:0 0 2px 0;font-size:13px;line-height:20px;color:#1f2d3d;font-weight:bold;word-break:break-word;">{{if $a.URL}}<a href="{{$a.URL}}" style="color:#1f2d3d;text-decoration:none;">{{$a.Title}}</a>{{else}}{{$a.Title}}{{end}}{{if $a.Kind}} <span style="font-weight:normal;font-size:12px;color:#8a94a0;">· {{$a.Kind}}</span>{{end}}</div>
{{if $a.Preview}}<div style="margin:0;font-size:13px;line-height:20px;color:#475569;word-break:break-word;">{{$a.Preview}}</div>{{end}}
{{end}}
</td>
</tr>
</table>
{{end}}
{{end}}

{{define "added_artifacts"}}{{if .AddedArtifacts}}
<table role="presentation" cellpadding="0" cellspacing="0" border="0" width="100%" style="margin-top:12px;">
<tr>
<td style="padding:10px 14px;background-color:#f8fafc;border-left:3px solid #94a3b8;border-radius:4px;">
<div style="margin:0 0 6px 0;font-size:12px;line-height:18px;color:#64748b;">{{.AddedTitle}}</div>
{{range $i, $a := .AddedArtifacts}}
{{if $i}}<div style="margin:8px 0 6px 0;border-top:1px solid #e2e8f0;"></div>{{end}}
<div style="margin:0;font-size:13px;line-height:20px;color:#1f2d3d;font-weight:bold;word-break:break-word;">{{if $a.URL}}<a href="{{$a.URL}}" style="color:#1f2d3d;text-decoration:none;">{{$a.Title}}</a>{{else}}{{$a.Title}}{{end}}{{if $a.Kind}} <span style="font-weight:normal;font-size:12px;color:#8a94a0;">· {{$a.Kind}}</span>{{end}}</div>
{{end}}
</td>
</tr>
</table>
{{end}}{{end}}

{{define "secondary"}}{{if .Secondary}}
<p style="margin:14px 0 0 0;font-size:12px;line-height:18px;color:#64748b;">
{{.SecondaryTitle}}{{range $i, $c := .Secondary}}{{if $i}} · {{end}}<a href="{{$c.URL}}" style="color:#2563eb;text-decoration:none;">{{$c.Text}}</a>{{end}}
</p>
{{end}}{{end}}

{{define "event_body"}}
{{template "frame_head" .}}
{{template "breadcrumb" .}}
<p style="margin:0 0 12px 0;font-size:15px;line-height:23px;color:#1f2d3d;word-break:break-word;">{{.Lead}}</p>
{{template "todo" .}}
{{template "facts" .Rows}}
{{template "overview" .}}
{{template "added_artifacts" .}}
{{template "review_comment" .}}
{{template "cta" .CTA}}
{{template "secondary" .}}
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

{{define "evt_node_started"}}{{template "event_body" .}}{{end}}
{{define "evt_node_ready"}}{{template "event_body" .}}{{end}}
{{define "evt_node_passed"}}{{template "event_body" .}}{{end}}
{{define "evt_node_rejected"}}{{template "event_body" .}}{{end}}
{{define "evt_gate_pending"}}{{template "event_body" .}}{{end}}
{{define "evt_gate_overdue"}}{{template "event_body" .}}{{end}}
{{define "evt_gate_escalated"}}{{template "event_body" .}}{{end}}
{{define "evt_task_assigned"}}{{template "event_body" .}}{{end}}
{{define "evt_task_cancel_requested"}}{{template "event_body" .}}{{end}}
{{define "evt_task_cancelled"}}{{template "event_body" .}}{{end}}
{{define "evt_task_cancel_rejected"}}{{template "event_body" .}}{{end}}
{{define "evt_artifact_added"}}{{template "event_body" .}}{{end}}
{{define "evt_iteration_created"}}{{template "event_body" .}}{{end}}
{{define "evt_iteration_closed"}}{{template "event_body" .}}{{end}}

{{define "evt_generic"}}
{{template "frame_head" .}}
{{if .English}}<p>Chalkline event <b>{{.EventType}}</b> occurred.</p>
<p>The subject may have been deleted or its details are unavailable. Please check the console.</p>{{else}}<p>Chalkline 事件 <b>{{.EventType}}</b> 已发生。</p>
<p>对象可能已被删除或暂无法解析详情，请登录控制台查看。</p>{{end}}
{{template "cta" .CTA}}
{{template "frame_foot" .}}
{{end}}

{{define "evt_test"}}
{{template "frame_head" .}}
{{if .English}}<p>This is a test email from the "Email settings" page in the Chalkline console. Receiving it means the current sender configuration works.</p>{{else}}<p>这是一封来自 Chalkline 控制台「邮箱配置」页的测试邮件。收到本邮件即表示当前发件配置有效。</p>{{end}}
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

// eventLabelsEN 是英文语境下的事件标签（中文标签沿用 notifyEvents 注入值）。
var eventLabelsEN = map[string]string{
	"iteration.created":     "Iteration created",
	"node.started":          "Node started",
	"node.ready":            "Node ready",
	"node.passed":           "Node passed",
	"node.rejected":         "Node rejected",
	"gate.pending":          "Gate pending review",
	"gate.overdue":          "Review overdue reminder",
	"gate.escalated":        "Review escalation",
	"task.assigned":         "Task assigned",
	"task.cancel_requested": "Task cancellation requested",
	"task.cancelled":        "Task cancelled",
	"task.cancel_rejected":  "Task cancellation rejected",
	"iteration.closed":      "Iteration closed",
	"artifact.added":        "Artifact added",
}

// eventLabel 按邮件语言取事件标签：中文用注入的 label，英文查 eventLabelsEN。
func eventLabel(eventType, label string, english bool) string {
	if english {
		if en, ok := eventLabelsEN[eventType]; ok {
			return en
		}
	}
	return label
}

// renderEventEmail 渲染一封事件邮件：返回已编码主题与 HTML 正文。
// hasData=false（主体已删除或未注入解析器）时用通用模板展示事件元数据；
// loc 为本封邮件正文时间的展示时区（nil = 进程默认时区）。
func renderEventEmail(ev store.OutboxRow, label string, d EmailData, hasData bool, loc *time.Location) (string, []byte, error) {
	english := d.IsEnglish()
	displayLabel := eventLabel(ev.EventType, label, english)
	view := emailView{
		Title:       displayLabel,
		Accent:      eventAccent(ev.EventType),
		Time:        template.HTML(emailTime(ev.CreatedAt, loc)),
		English:     english,
		EventType:   ev.EventType,
		SubjectType: ev.SubjectType,
		SubjectID:   ev.SubjectID,
	}
	if hasData {
		view.Data = d
		view.Breadcrumb = d.Breadcrumbs()
		view.Lead = d.eventLead(ev.EventType, displayLabel)
		view.Todo = d.todoFor(ev.EventType)
		view.Rows = eventRows(ev.EventType, d)
		view.SummaryTitle = d.SummaryTitle()
		view.WorkItemSummary = d.WorkItemSummaryPreview()
		view.ArtifactsTitle = d.Localize("节点材料摘要", "Node artifact summaries")
		view.Artifacts = d.ArtifactSummaries()
		view.AddedTitle = d.Localize("本次新增材料", "Newly added artifacts")
		view.AddedArtifacts = d.AddedArtifactViews()
		view.ReviewComment = strings.TrimSpace(d.ReviewComment)
		view.SecondaryTitle = d.Localize("相关链接：", "Related links: ")
		switch ev.EventType {
		case "node.rejected":
			view.CommentTitle = d.Localize("评审意见", "Review comment")
		case "task.cancel_rejected":
			view.CommentTitle = d.Localize("驳回理由", "Rejection reason")
		}
	}
	view.HomeURL = d.link("/")
	view.CTA = d.ctaFor(ev.EventType)
	view.Secondary = d.SecondaryLinks()
	var out strings.Builder
	if err := emailTemplates.ExecuteTemplate(&out, eventTemplate(ev.EventType, hasData), view); err != nil {
		return "", nil, fmt.Errorf("渲染事件邮件失败: %w", err)
	}
	return encodeSubject(emailSubject(displayLabel, d, hasData)), []byte(out.String()), nil
}

// renderTestEmail 渲染测试邮件正文（管理台「发送测试邮件」按钮）；
// consoleURL 非空时给出「打开控制台」按钮，便于收件人验证链接可用。
func renderTestEmail(consoleURL, locale string, loc *time.Location) ([]byte, error) {
	d := EmailData{ConsoleURL: consoleURL, Locale: locale}
	view := emailView{Title: d.Localize("测试邮件", "Test email"), Accent: emailAccentInfo,
		Time:    template.HTML(emailTime(time.Now(), loc)),
		English: d.IsEnglish(),
		HomeURL: d.link("/"),
		CTA:     emailCTA{URL: d.link("/"), Label: d.Localize("打开控制台", "Open console"), Color: emailAccentInfo}}
	var out strings.Builder
	if err := emailTemplates.ExecuteTemplate(&out, "evt_test", view); err != nil {
		return nil, fmt.Errorf("渲染测试邮件失败: %w", err)
	}
	return []byte(out.String()), nil
}

// emailSubjectMaxRunes 是主题字符预算：优先完整保留产品、事件标签、迭代名、编号与节点名，
// 超长时先截断任务 / 迭代标题并以 … 省略。
const emailSubjectMaxRunes = 100

// truncateRunes 按字符截断并在末尾加 …（结果长度不超过 max）。
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 0 {
		return ""
	}
	if max == 1 {
		return "…"
	}
	return strings.TrimSpace(string(r[:max-1])) + "…"
}

func runeLen(s string) int { return len([]rune(s)) }

// emailSubject 主题：`[产品名] 事件标签：迭代名 › 编号 标题 · 节点名`
// （迭代级省略工作项与节点、无迭代信息时逐级省略；超长先截断标题）。
func emailSubject(label string, d EmailData, hasData bool) string {
	if !hasData {
		return "[Chalkline] " + label
	}
	iterName, _, _ := d.iterationInfo()
	number := strings.TrimSpace(d.WorkItemNumber)
	title := strings.TrimSpace(d.WorkItemTitle)
	node := strings.TrimSpace(d.NodeName)
	if iterName == "" && number == "" && title == "" && node == "" {
		return "[Chalkline] " + label
	}
	product := strings.TrimSpace(d.ProductName)
	if product == "" {
		product = "Chalkline"
	}
	prefix := "[" + product + "] " + label + "："
	if d.IsEnglish() {
		prefix = "[" + product + "] " + label + ": "
	}
	if d.WorkItemType == "iteration" {
		name := iterName
		if name == "" {
			name = number
		}
		suffix := ""
		if node != "" {
			suffix = " · " + node
		}
		if name == "" {
			// 无迭代名时仅展示节点，避免出现空分隔符。
			s := prefix + strings.TrimSpace(node)
			if runeLen(s) > emailSubjectMaxRunes {
				s = truncateRunes(s, emailSubjectMaxRunes)
			}
			return s
		}
		// 迭代事件同样优先保留产品 / 事件 / 节点，迭代名超长时才截断并加 …。
		budget := emailSubjectMaxRunes - runeLen(prefix) - runeLen(suffix)
		if budget >= 2 {
			name = truncateTitleToFit(name, budget)
		} else {
			name = truncateRunes(name, 1)
		}
		s := prefix + name + suffix
		if runeLen(s) > emailSubjectMaxRunes {
			s = truncateRunes(s, emailSubjectMaxRunes)
		}
		return s
	}
	var head strings.Builder
	head.WriteString(prefix)
	if iterName != "" {
		head.WriteString(iterName)
		head.WriteString(" › ")
	}
	if number != "" {
		head.WriteString(number)
		if title != "" {
			head.WriteString(" ")
		}
	}
	suffix := ""
	if node != "" {
		suffix = " · " + node
	}
	// 优先保留前缀 + 迭代 + 编号 + 节点，标题按剩余预算截断。
	title = truncateTitleToFit(title, emailSubjectMaxRunes-runeLen(head.String())-runeLen(suffix))
	s := head.String() + title + suffix
	if runeLen(s) > emailSubjectMaxRunes {
		s = truncateRunes(s, emailSubjectMaxRunes)
	}
	return s
}

// truncateTitleToFit 把标题截到指定预算内（预算不足 2 字符时省略标题）。
func truncateTitleToFit(title string, budget int) string {
	if title == "" {
		return ""
	}
	if budget < 2 {
		return ""
	}
	if runeLen(title) <= budget {
		return title
	}
	return truncateRunes(title, budget)
}

// encodeSubject 按 RFC 2047 编码主题（中文主题对旧客户端兼容）。
func encodeSubject(s string) string { return mime.QEncoding.Encode("utf-8", s) }
