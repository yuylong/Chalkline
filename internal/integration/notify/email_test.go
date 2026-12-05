package notify

// email_test.go：事件邮件 HTML 模板渲染——动态信息填入、显示名 + 括号内内部 ID、
// 主题编码、降级纯文本、未知事件回退通用模板。

import (
	"mime"
	"strings"
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

// sampleData 是一组典型动态信息（含全部字段形态）。
func sampleData() EmailData {
	return EmailData{
		ProductName: "墨线平台", ProductID: "prd_1",
		WorkItemTitle: "用户登录开发", WorkItemNumber: "CHK-11",
		WorkItemType: "task", WorkItemID: "tsk_11",
		NodeName: "设计评审", NodeID: "node_design",
		ActorName: "张三", ActorID: "usr_1",
		OverdueHours: 26.5,
	}
}

func sampleEv(eventType string) store.OutboxRow {
	return store.OutboxRow{ID: 1, EventType: eventType, SubjectType: "task",
		SubjectID: "tsk_11", Payload: map[string]any{"node": "node_design"},
		CreatedAt: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)}
}

// decodeSubject 解码 RFC 2047 主题（断言用）。
func decodeSubject(s string) string {
	dec := new(mime.WordDecoder)
	out, err := dec.DecodeHeader(s)
	if err != nil {
		return s
	}
	return out
}

// TestRenderEventEmailFillsTemplate 动态信息填入模板：正文含显示信息，
// 内部 ID 放括号里，事实表按事件类型组装。
func TestRenderEventEmailFillsTemplate(t *testing.T) {
	subject, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", sampleData(), true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if s := decodeSubject(subject); s != "[Chalkline] 门禁待审批：CHK-11用户登录开发" {
		t.Fatalf("主题应含事件标签与工作项: %q", s)
	}
	html := string(body)
	for _, want := range []string{
		"任务 CHK-11「用户登录开发」（tsk_11）",
		"设计评审（node_design）",
		"墨线平台（prd_1）",
		"等待审批",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("正文应含 %q: %q", want, html)
		}
	}
	if strings.Contains(html, "张三") {
		t.Fatalf("gate.pending 不应展示评审人: %q", html)
	}
}

// TestRenderEventEmailLinks 配置控制台地址后关键对象渲染为深层链接：
// 工作项 / 节点 / 产品指向控制台对应页面，正文底部给主行动按钮。
func TestRenderEventEmailLinks(t *testing.T) {
	d := sampleData()
	d.ConsoleURL = "https://chalk.example.com/"
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`href="https://chalk.example.com/tasks/tsk_11"`,   // 工作项 / 节点（任务详情页）
		`href="https://chalk.example.com/products/prd_1"`, // 产品
		`>任务 CHK-11「用户登录开发」（tsk_11）</a>`,                  // 链接文字仍是展示串
		`href="https://chalk.example.com/"`,               // 页脚控制台入口
		`>前往审批</a>`,                                       // 主行动按钮
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("正文应含 %q: %q", want, html)
		}
	}

	// 迭代事件的节点链接指向迭代节点页。
	it := EmailData{ProductName: "墨线平台", ProductID: "prd_1",
		WorkItemTitle: "十一月迭代", WorkItemNumber: "CHK-IT3",
		WorkItemType: "iteration", WorkItemID: "itr_3",
		NodeName: "设计评审", NodeID: "node_design", ConsoleURL: "https://chalk.example.com"}
	ev := store.OutboxRow{ID: 3, EventType: "gate.pending", SubjectType: "iteration",
		SubjectID: "itr_3", CreatedAt: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)}
	_, body, err = renderEventEmail(ev, "门禁待审批", it, true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html = string(body)
	for _, want := range []string{
		`href="https://chalk.example.com/iterations/itr_3"`,
		`href="https://chalk.example.com/iterations/itr_3/node/node_design"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("迭代正文应含 %q: %q", want, html)
		}
	}
}

// TestRenderEventEmailNoConsoleURL 未配置控制台地址时不生成链接（退化纯文本，不留死链）。
func TestRenderEventEmailNoConsoleURL(t *testing.T) {
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", sampleData(), true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Contains(string(body), "href=") {
		t.Fatalf("未配置控制台地址时不应出现链接: %q", string(body))
	}
}

// TestRenderEventEmailEscapesHTML 动态信息含 HTML 时经模板转义（防注入）。
func TestRenderEventEmailEscapesHTML(t *testing.T) {
	d := sampleData()
	d.WorkItemTitle = "<script>alert(1)</script>"
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	if strings.Contains(html, "<script>") {
		t.Fatalf("标题应被转义: %q", html)
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatalf("转义结果应出现在正文: %q", html)
	}
}

// TestRenderEventEmailPerEvent 各事件模板语义正确（正文与事实表行）。
func TestRenderEventEmailPerEvent(t *testing.T) {
	cases := []struct {
		event   string
		label   string
		wants   []string
		nofinds []string
	}{
		{"node.ready", "节点可开始",
			[]string{"已就绪", "现在可以开始推进"}, nil},
		{"node.passed", "节点已通过",
			[]string{"已通过评审", "张三（usr_1）"}, nil},
		{"node.rejected", "节点被驳回",
			[]string{"被驳回", "重新提交"}, nil},
		{"gate.pending", "门禁待审批", []string{"等待审批"}, []string{"张三"}},
		{"gate.overdue", "评审超期提醒",
			[]string{"超过 SLA", "约 26.5 小时"}, nil},
		{"gate.escalated", "评审超时升级",
			[]string{"已升级", "约 26.5 小时"}, nil},
		{"task.assigned", "任务已指派",
			[]string{"已指派", "张三（usr_1）"}, nil},
	}
	for _, c := range cases {
		d := sampleData()
		_, body, err := renderEventEmail(sampleEv(c.event), c.label, d, true)
		if err != nil {
			t.Fatalf("%s 渲染失败: %v", c.event, err)
		}
		html := string(body)
		for _, w := range c.wants {
			if !strings.Contains(html, w) {
				t.Fatalf("%s 正文应含 %q: %q", c.event, w, html)
			}
		}
		for _, w := range c.nofinds {
			if strings.Contains(html, w) {
				t.Fatalf("%s 正文不应含 %q: %q", c.event, w, html)
			}
		}
	}
}

// TestRenderIterationClosed 迭代收尾：类型为迭代、状态展示中文。
func TestRenderIterationClosed(t *testing.T) {
	ev := store.OutboxRow{ID: 2, EventType: "iteration.closed", SubjectType: "iteration",
		SubjectID: "itr_3", Payload: map[string]any{"status": "closed"},
		CreatedAt: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)}
	d := EmailData{ProductName: "墨线平台", ProductID: "prd_1",
		WorkItemTitle: "十一月迭代", WorkItemNumber: "CHK-IT3",
		WorkItemType: "iteration", WorkItemID: "itr_3", IterationStatus: "closed"}
	_, body, err := renderEventEmail(ev, "迭代已收尾", d, true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	if !strings.Contains(html, "迭代 CHK-IT3「十一月迭代」（itr_3）") {
		t.Fatalf("迭代工作项应按迭代形态展示: %q", html)
	}
	if !strings.Contains(html, "已收尾") {
		t.Fatalf("收尾状态应展示中文: %q", html)
	}
}

// TestRenderGenericFallback 无动态信息（主体已删除）时回退通用模板：
// 只展示事件元数据，不出现空括号或占位残缺。
func TestRenderGenericFallback(t *testing.T) {
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", EmailData{}, false)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{"gate.pending", "task", "tsk_11"} {
		if !strings.Contains(html, want) {
			t.Fatalf("通用模板应含事件元数据 %q: %q", want, html)
		}
	}
	if strings.Contains(html, "（）") || strings.Contains(html, "「」") {
		t.Fatalf("通用模板不应出现空占位: %q", html)
	}
}

// TestRenderUnknownEventTemplate 未知事件类型回退通用模板（不 panic）。
func TestRenderUnknownEventTemplate(t *testing.T) {
	ev := sampleEv("workflow.updated")
	_, body, err := renderEventEmail(ev, "模板更新", sampleData(), true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(string(body), "workflow.updated") {
		t.Fatalf("未知事件应回退通用模板: %q", string(body))
	}
}

// TestWithID 显示串 + 括号内内部 ID 的拼装规则。
func TestWithID(t *testing.T) {
	cases := []struct {
		display, id, want string
	}{
		{"设计评审", "node_design", "设计评审（node_design）"},
		{"", "node_design", "node_design"},
		{"node_design", "node_design", "node_design"},
		{"设计评审", "", "设计评审"},
	}
	for _, c := range cases {
		if got := withID(c.display, c.id); got != c.want {
			t.Fatalf("withID(%q, %q) = %q, want %q", c.display, c.id, got, c.want)
		}
	}
}

// TestEmailSubject 主题拼装：编号 + 截断标题；无编号时只有标签。
func TestEmailSubject(t *testing.T) {
	d := sampleData()
	if got := emailSubject("门禁待审批", d, true); got != "[Chalkline] 门禁待审批：CHK-11用户登录开发" {
		t.Fatalf("主题不符: %q", got)
	}
	long := d
	long.WorkItemTitle = strings.Repeat("标", 30)
	if got := emailSubject("门禁待审批", long, true); !strings.Contains(got, "…") {
		t.Fatalf("超长标题应截断: %q", got)
	}
	if got := emailSubject("门禁待审批", EmailData{}, false); got != "[Chalkline] 门禁待审批" {
		t.Fatalf("无动态信息时主题应只有标签: %q", got)
	}
}

// TestPlainAlternative 降级纯文本：剥标签、还原实体、保留事实。
func TestPlainAlternative(t *testing.T) {
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", sampleData(), true)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	text := string(plainAlternative(body))
	for _, want := range []string{
		"任务 CHK-11「用户登录开发」（tsk_11）",
		"设计评审（node_design）",
		"等待审批",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("降级正文应含 %q: %q", want, text)
		}
	}
	if strings.Contains(text, "<") {
		t.Fatalf("降级正文不应残留标签: %q", text)
	}
}

// TestBuildHTMLMessage 邮件结构：multipart/alternative + base64 编码段。
func TestBuildHTMLMessage(t *testing.T) {
	msg := string(buildHTMLMessage("chalk@example.com", []string{"pm@example.com"},
		encodeSubject("[Chalkline] 测试邮件"), []byte("<html><body><p>正文</p></body></html>")))
	for _, want := range []string{
		"From: chalk@example.com",
		"To: pm@example.com",
		"MIME-Version: 1.0",
		"Content-Type: multipart/alternative",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Type: text/html; charset=utf-8",
		"Content-Transfer-Encoding: base64",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("邮件结构应含 %q: %q", want, msg)
		}
	}
	if !strings.HasSuffix(msg, "--_chalkline_alt_--\r\n") {
		t.Fatalf("multipart 应以结束边界收尾: %q", msg)
	}
}

// TestEventRows 事实表按事件类型组装：空值行省略。
func TestEventRows(t *testing.T) {
	d := sampleData()
	rows := eventRows("gate.pending", d)
	if len(rows) != 3 { // 产品 / 工作项 / 节点
		t.Fatalf("gate.pending 应有 3 行事实，实际 %d: %+v", len(rows), rows)
	}
	rows = eventRows("task.assigned", d)
	if len(rows) != 3 { // 产品 / 工作项 / 负责人
		t.Fatalf("task.assigned 应有 3 行事实，实际 %d: %+v", len(rows), rows)
	}
	empty := eventRows("node.ready", EmailData{})
	if len(empty) != 0 {
		t.Fatalf("空动态信息不应产生事实行: %+v", empty)
	}
}
