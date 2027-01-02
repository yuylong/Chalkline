package notify

// email_test.go：事件邮件 HTML 模板渲染——动态信息填入、显示名 + 括号内内部 ID、
// 主题编码、降级纯文本、未知事件回退通用模板。

import (
	"fmt"
	"mime"
	"strings"
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

// sampleData 是一组典型动态信息（含全部字段形态）。
func sampleData() EmailData {
	return EmailData{
		ProductName: "墨线平台", ProductKey: "CHK", ProductID: "prd_1",
		IterationName: "十二月迭代", IterationNumber: "CHK-IT3", IterationID: "itr_3",
		WorkItemTitle: "用户登录开发", WorkItemNumber: "CHK-11",
		WorkItemType: "task", WorkItemID: "tsk_11",
		NodeName: "设计评审", NodeID: "node_design",
		ActorName: "张三", ActorUsername: "zhangsan", ActorID: "usr_1",
		OverdueHours: 26.5,
	}
}

func sampleEv(eventType string) store.OutboxRow {
	return store.OutboxRow{ID: 1, EventType: eventType, SubjectType: "task",
		SubjectID: "tsk_11", Payload: map[string]any{"node": "node_design"},
		CreatedAt: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)}
}

// TestEmailTimeLocalZone 页脚时间按进程本地时区渲染并附 UTC 偏移标注（数据库读出为 UTC）：
// UTC 与本地时区不一致（如 TZ=Asia/Shanghai 的 +8h）时不应原样输出 UTC 串。
func TestEmailTimeLocalZone(t *testing.T) {
	utc := time.Date(2026, 12, 23, 2, 30, 0, 0, time.UTC)
	got := emailTime(utc, nil)
	_, offset := utc.In(time.Local).Zone()
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	want := fmt.Sprintf("%s (UTC%s%02d:%02d)", utc.In(time.Local).Format("2006-01-02 15:04"),
		sign, offset/3600, (offset%3600)/60)
	if got != want {
		t.Fatalf("页脚时间应按本地时区渲染并带偏移标注: got %q want %q", got, want)
	}
	if _, localOffset := time.Now().Zone(); localOffset != 0 && strings.HasPrefix(got, "2026-12-23 02:30") {
		t.Fatalf("非 UTC 时区下不应原样输出 UTC 时间: %q", got)
	}
}

// TestEmailTimeLocation 指定 IANA 时区时按该时区渲染并标注 UTC 偏移（含负偏移与半小时偏移）。
func TestEmailTimeLocation(t *testing.T) {
	utc := time.Date(2026, 12, 23, 2, 30, 0, 0, time.UTC)
	cases := []struct {
		tz   string
		want string
	}{
		{"UTC", "2026-12-23 02:30 (UTC+00:00)"},
		{"Asia/Shanghai", "2026-12-23 10:30 (UTC+08:00)"},
		{"Asia/Tokyo", "2026-12-23 11:30 (UTC+09:00)"},
		{"Asia/Kolkata", "2026-12-23 08:00 (UTC+05:30)"},
		{"America/New_York", "2026-12-22 21:30 (UTC-05:00)"},
	}
	for _, c := range cases {
		loc := loadLocation(c.tz)
		if loc == nil {
			t.Fatalf("时区 %q 应可加载", c.tz)
		}
		if got := emailTime(utc, loc); got != c.want {
			t.Errorf("emailTime(%q): got %q want %q", c.tz, got, c.want)
		}
		_, body, err := renderEventEmail(timezoneEv(), "门禁待审批", sampleData(), true, loc)
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if !strings.Contains(string(body), c.want) {
			t.Errorf("正文页脚应含 %q", c.want)
		}
	}
	if loadLocation("") != nil || loadLocation("Mars/Olympus") != nil {
		t.Fatal("空串与非法时区应回退 nil（进程默认时区）")
	}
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

// TestRenderEventEmailFillsTemplate 动态信息填入模板：正文含显示名，产品用
// 编号前缀做括号标注；不向收件人展示内部 ID，事实表按事件类型组装。
func TestRenderEventEmailFillsTemplate(t *testing.T) {
	subject, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", sampleData(), true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if s := decodeSubject(subject); s != "[墨线平台] 门禁待审批：十二月迭代 › CHK-11 用户登录开发 · 设计评审" {
		t.Fatalf("主题应含产品、迭代、任务与节点: %q", s)
	}
	html := string(body)
	for _, want := range []string{
		"墨线平台（CHK）",
		"十二月迭代",
		"任务 CHK-11「用户登录开发」",
		"设计评审",
		"节点已提交评审，等待审批",
		"需要我做什么",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("正文应含 %q: %q", want, html)
		}
	}
	for _, no := range []string{"tsk_11）", "node_design）", "prd_1）", "usr_1）"} {
		if strings.Contains(html, no) {
			t.Fatalf("正文不应展示内部 ID %q: %q", no, html)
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
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`href="https://chalk.example.com/tasks/tsk_11"`,     // 工作项 / 节点（任务详情页）
		`href="https://chalk.example.com/products/prd_1"`,   // 产品
		`href="https://chalk.example.com/iterations/itr_3"`, // 所属迭代
		`>任务 CHK-11「用户登录开发」</a>`,                            // 链接文字仍是展示串
		`href="https://chalk.example.com/"`,                 // 页脚控制台入口
		`>前往审批</a>`,                                         // 主行动按钮
		`相关链接：`,                                             // 底部次级链接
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
	_, body, err = renderEventEmail(ev, "门禁待审批", it, true, nil)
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
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", sampleData(), true, nil)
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
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true, nil)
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
		{"node.started", "节点已开始",
			[]string{"已开始推进", "张三（zhangsan）", ">开始人</td>"}, []string{"usr_1"}},
		{"node.ready", "节点可开始",
			[]string{"已就绪", "现在可以开始推进"}, nil},
		{"node.passed", "节点已通过",
			[]string{"通过了", "张三（zhangsan）"}, []string{"usr_1"}},
		{"node.rejected", "节点被驳回",
			[]string{"驳回了", "重新提交"}, nil},
		{"gate.pending", "门禁待审批", []string{"等待审批"}, []string{"张三"}},
		{"gate.overdue", "评审超期提醒",
			[]string{"超过 SLA", "约 26.5 小时"}, nil},
		{"gate.escalated", "评审超时升级",
			[]string{"已升级", "约 26.5 小时"}, nil},
		{"task.assigned", "任务已指派",
			[]string{"指派给 张三", "张三（zhangsan）"}, []string{"usr_1"}},
		{"artifact.added", "材料已添加",
			[]string{"新增了材料", ">操作人</td>", "张三（zhangsan）"}, []string{"usr_1"}},
	}
	for _, c := range cases {
		d := sampleData()
		_, body, err := renderEventEmail(sampleEv(c.event), c.label, d, true, nil)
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

// TestRenderArtifactAddedTableListsTitle artifact.added 事实表列出新增材料标题：
// 单条材料附文档全屏链接；多条材料以顿号连接（不强行链到其中一条）。
func TestRenderArtifactAddedTableListsTitle(t *testing.T) {
	d := sampleData()
	d.ConsoleURL = "https://chalkline.example.com"
	d.AddedArtifacts = []EmailArtifactSummary{
		{ID: "art_9", Title: "接口设计文档", Kind: "技术设计"},
	}
	_, body, err := renderEventEmail(sampleEv("artifact.added"), "材料已添加", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"新增了 1 份材料",
		">材料</td>",
		"本次新增材料",
		`href="https://chalkline.example.com/documents/task/tsk_11/art_9"`,
		">接口设计文档</a>",
		">操作人</td>",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("正文应含 %q: %q", want, html)
		}
	}

	d.AddedArtifacts = []EmailArtifactSummary{
		{ID: "art_9", Title: "接口设计文档"},
		{ID: "art_10", Title: "验收用例"},
	}
	_, body, err = renderEventEmail(sampleEv("artifact.added"), "材料已添加", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html = string(body)
	if !strings.Contains(html, "新增了 2 份材料") {
		t.Fatalf("多条材料应按数量展示: %q", html)
	}
	if !strings.Contains(html, "接口设计文档、验收用例") {
		t.Fatalf("多条材料标题应以顿号连接: %q", html)
	}
	// 新增材料清单逐条附文档全屏链接。
	for _, want := range []string{
		`href="https://chalkline.example.com/documents/task/tsk_11/art_9"`,
		`href="https://chalkline.example.com/documents/task/tsk_11/art_10"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("本次新增材料清单应含链接 %q: %q", want, html)
		}
	}

	// 标题缺失时回退展示名 / 未命名材料，表格行仍可读。
	d.AddedArtifacts = []EmailArtifactSummary{{ID: "art_11", Kind: "技术设计"}, {ID: "art_12"}}
	_, body, err = renderEventEmail(sampleEv("artifact.added"), "材料已添加", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if html = string(body); !strings.Contains(html, "技术设计、未命名材料") {
		t.Fatalf("缺标题材料应回退类型名 / 未命名材料: %q", html)
	}
}

// TestRenderIterationCreated 迭代创建：通知产品全体成员，正文含产品与迭代引用。
func TestRenderIterationCreated(t *testing.T) {
	ev := store.OutboxRow{ID: 4, EventType: "iteration.created", SubjectType: "iteration",
		SubjectID: "itr_9", Payload: map[string]any{"number": "CHK-IT9", "name": "十二月迭代"},
		CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	d := sampleData()
	d.WorkItemType, d.WorkItemID = "iteration", "itr_9"
	d.WorkItemTitle, d.WorkItemNumber = "十二月迭代", "CHK-IT9"
	_, body, err := renderEventEmail(ev, "迭代已创建", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{"新建了迭代", "迭代 CHK-IT9「十二月迭代」", "墨线平台（CHK）"} {
		if !strings.Contains(html, want) {
			t.Fatalf("正文应含 %q: %q", want, html)
		}
	}
	if strings.Contains(html, "itr_9）") {
		t.Fatalf("正文不应展示内部 ID: %q", html)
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
	_, body, err := renderEventEmail(ev, "迭代已收尾", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	if !strings.Contains(html, "迭代 CHK-IT3「十一月迭代」") {
		t.Fatalf("迭代工作项应按迭代形态展示: %q", html)
	}
	if !strings.Contains(html, "已收尾") {
		t.Fatalf("收尾状态应展示中文: %q", html)
	}
}

// TestRenderGenericFallback 无动态信息（主体已删除）时回退通用模板：
// 只展示事件标签，不出现空括号、占位残缺或内部 ID。
func TestRenderGenericFallback(t *testing.T) {
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", EmailData{}, false, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	if !strings.Contains(html, "gate.pending") {
		t.Fatalf("通用模板应含事件类型: %q", html)
	}
	for _, no := range []string{"tsk_11", "task tsk", "（）", "「」"} {
		if strings.Contains(html, no) {
			t.Fatalf("通用模板不应暴露内部 ID 或空占位 %q: %q", no, html)
		}
	}
}

// TestRenderUnknownEventTemplate 未知事件类型回退通用模板（不 panic）。
func TestRenderUnknownEventTemplate(t *testing.T) {
	ev := sampleEv("workflow.updated")
	_, body, err := renderEventEmail(ev, "模板更新", sampleData(), true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(string(body), "workflow.updated") {
		t.Fatalf("未知事件应回退通用模板: %q", string(body))
	}
}

// TestWithLabel 显示串 + 括号内业务编号/登录名的拼装规则。
func TestWithLabel(t *testing.T) {
	cases := []struct {
		display, label, want string
	}{
		{"墨线平台", "CHK", "墨线平台（CHK）"},
		{"张三", "zhangsan", "张三（zhangsan）"},
		{"CHK", "CHK", "CHK"},
		{"设计评审", "", "设计评审"},
		{"", "CHK", "CHK"},
	}
	for _, c := range cases {
		if got := withLabel(c.display, c.label); got != c.want {
			t.Fatalf("withLabel(%q, %q) = %q, want %q", c.display, c.label, got, c.want)
		}
	}
}

// TestSummaryPreviewThreeLines 摘要预览：折叠换行与空白，超出三行预算以 ... 省略。
func TestSummaryPreviewThreeLines(t *testing.T) {
	if got := summaryPreview("第一行\n\n  第二行  "); got != "第一行 第二行" {
		t.Fatalf("摘要应折叠空行与换行: %q", got)
	}
	long := strings.Repeat("这是一段很长的摘要内容", 40)
	got := summaryPreview(long)
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("超长摘要应以 ... 结尾: %q", got)
	}
	limit := summaryPreviewRunesPerLine*3 + len("...")
	if n := len([]rune(got)); n > limit {
		t.Fatalf("摘要应限制在三行预算内: %d > %d", n, limit)
	}
}

// TestRenderBrandHeader 品牌头：中文为「Chalkline」+ 右侧小号「墨线」；
// 英文（en-US）不显示中文名「墨线」。
func TestRenderBrandHeader(t *testing.T) {
	d := sampleData()
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	if strings.Contains(html, "墨线 Chalkline") {
		t.Fatalf("不应再出现旧品牌文案「墨线 Chalkline」: %q", html)
	}
	if !strings.Contains(html, `>Chalkline</span>`) {
		t.Fatalf("品牌头应含主标题 Chalkline: %q", html)
	}
	if !strings.Contains(html,
		`<span style="font-size:12px;font-weight:normal;color:#cbd5e1;margin-left:6px;">墨线</span>`) {
		t.Fatalf("中文品牌头应在右侧显示小号墨线: %q", html)
	}

	d.Locale = "en-US"
	_, body, err = renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html = string(body)
	if strings.Contains(html, ">墨线</span>") {
		t.Fatalf("英文语境不应显示墨线: %q", html)
	}
	if !strings.Contains(html, `>Chalkline</span>`) {
		t.Fatalf("英文品牌头应保留 Chalkline: %q", html)
	}

	// 测试邮件沿用同一品牌头：中文带墨线，英文不带。
	zh, err := renderTestEmail("", "", nil)
	if err != nil || !strings.Contains(string(zh), ">墨线</span>") {
		t.Fatalf("中文测试邮件应显示墨线: %v %q", err, string(zh))
	}
	en, err := renderTestEmail("", "en-US", nil)
	if err != nil || strings.Contains(string(en), ">墨线</span>") {
		t.Fatalf("英文测试邮件不应显示墨线: %v %q", err, string(en))
	}
}

// TestRenderEventEmailSummaries 正文附带操作对象摘要与节点材料摘要（三行预览）。
func TestRenderEventEmailSummaries(t *testing.T) {
	d := sampleData()
	d.WorkItemSummary = "实现登录能力：\n账号密码登录、会话续期与登出。"
	d.ConsoleURL = "https://chalkline.example.com"
	d.Artifacts = []EmailArtifactSummary{
		{ID: "art_1", Title: "接口设计文档", Kind: "技术设计", Summary: "接口契约与鉴权流程。"},
		{ID: "art_2", Title: "验收用例", Kind: "用例集", Summary: strings.Repeat("超长内容", 60)},
	}
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"任务摘要",
		"实现登录能力： 账号密码登录、会话续期与登出。",
		"节点材料摘要",
		"接口设计文档",
		"接口契约与鉴权流程。",
		`href="https://chalkline.example.com/documents/task/tsk_11/art_1"`,
		"...",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("正文应含摘要 %q: %q", want, html)
		}
	}
}

// TestDocumentURL 文档全屏链接按工作项范围与材料 ID 拼装；缺 ConsoleURL 或 ID 时为空。
func TestDocumentURL(t *testing.T) {
	d := sampleData()
	d.ConsoleURL = "https://chalkline.example.com/"
	if got := d.DocumentURL("art_1"); got != "https://chalkline.example.com/documents/task/tsk_11/art_1" {
		t.Fatalf("任务文档链接不符: %q", got)
	}
	d.WorkItemType = "iteration"
	if got := d.DocumentURL("art_1"); got != "https://chalkline.example.com/documents/iteration/tsk_11/art_1" {
		t.Fatalf("迭代文档链接不符: %q", got)
	}
	if got := d.DocumentURL(""); got != "" {
		t.Fatalf("缺材料 ID 时不应生成链接: %q", got)
	}
	d.ConsoleURL = ""
	if got := d.DocumentURL("art_1"); got != "" {
		t.Fatalf("未配置控制台地址时不应生成链接: %q", got)
	}
}

// TestNodeRefHidesInternalID 节点名缺失时不回显内部节点 ID，退化为「当前节点」。
func TestNodeRefHidesInternalID(t *testing.T) {
	d := sampleData()
	d.NodeName = ""
	d.ActorName, d.ActorUsername = "", ""
	if got := d.NodeRef().Text; got != "当前节点" || strings.Contains(got, "node_design") {
		t.Fatalf("节点展示串不应包含内部 ID: %q", got)
	}
	if got := d.ActorRef().Text; got != "" {
		t.Fatalf("人员显示名与登录名均缺时不应回退内部 ID: %q", got)
	}
}

// TestEmailSubject 主题拼装：产品 → 事件 → 迭代 → 工作项 → 节点；超长标题截断；无编号回退。
func TestEmailSubject(t *testing.T) {
	d := sampleData()
	want := "[墨线平台] 门禁待审批：十二月迭代 › CHK-11 用户登录开发 · 设计评审"
	if got := emailSubject("门禁待审批", d, true); got != want {
		t.Fatalf("主题不符: got %q want %q", got, want)
	}

	// 迭代级事件：只展示产品、事件与迭代名，不重复工作项。
	it := EmailData{ProductName: "墨线平台", ProductKey: "CHK",
		WorkItemType: "iteration", WorkItemTitle: "十二月迭代", WorkItemNumber: "CHK-IT3"}
	if got := emailSubject("迭代已收尾", it, true); got != "[墨线平台] 迭代已收尾：十二月迭代" {
		t.Fatalf("迭代主题不符: %q", got)
	}
	it.NodeName = "发布"
	if got := emailSubject("门禁待审批", it, true); got != "[墨线平台] 门禁待审批：十二月迭代 · 发布" {
		t.Fatalf("迭代节点主题应带节点名: %q", got)
	}

	// 任务级事件缺所属迭代时省略迭代段。
	noIter := d
	noIter.IterationName, noIter.IterationNumber, noIter.IterationID = "", "", ""
	if got := emailSubject("门禁待审批", noIter, true); got != "[墨线平台] 门禁待审批：CHK-11 用户登录开发 · 设计评审" {
		t.Fatalf("缺迭代时主题不符: %q", got)
	}

	// 超长标题优先截断标题，保留产品 / 事件 / 迭代 / 编号 / 节点。
	long := d
	long.WorkItemTitle = strings.Repeat("标", 200)
	got := emailSubject("门禁待审批", long, true)
	for _, keep := range []string{"[墨线平台] 门禁待审批：十二月迭代 › CHK-11", "· 设计评审", "…"} {
		if !strings.Contains(got, keep) {
			t.Fatalf("截断后应保留 %q: %q", keep, got)
		}
	}
	if runeLen(got) > emailSubjectMaxRunes {
		t.Fatalf("主题应限制在 %d 字符内: %d %q", emailSubjectMaxRunes, runeLen(got), got)
	}

	// 英文语境：事件标签与分隔符本地化。
	en := d
	en.Locale = "en-US"
	if got := emailSubject("Gate pending review", en, true); got != "[墨线平台] Gate pending review: 十二月迭代 › CHK-11 用户登录开发 · 设计评审" {
		t.Fatalf("英文主题不符: %q", got)
	}

	if got := emailSubject("门禁待审批", EmailData{}, false); got != "[Chalkline] 门禁待审批" {
		t.Fatalf("无动态信息时主题应只有标签: %q", got)
	}
	if got := emailSubject("门禁待审批", EmailData{}, true); got != "[Chalkline] 门禁待审批" {
		t.Fatalf("空动态信息时主题应回退标签: %q", got)
	}
}

// TestPlainAlternative 降级纯文本：剥标签、还原实体、保留事实。
func TestPlainAlternative(t *testing.T) {
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", sampleData(), true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	text := string(plainAlternative(body))
	for _, want := range []string{
		"任务 CHK-11「用户登录开发」",
		"设计评审",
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

// TestEventRows 关键信息表按事件类型组装：含迭代行，空值行省略。
func TestEventRows(t *testing.T) {
	d := sampleData()
	rows := eventRows("gate.pending", d)
	if len(rows) != 4 { // 产品 / 迭代 / 工作项 / 节点
		t.Fatalf("gate.pending 应有 4 行事实，实际 %d: %+v", len(rows), rows)
	}
	rows = eventRows("task.assigned", d)
	if len(rows) != 4 { // 产品 / 迭代 / 工作项 / 负责人
		t.Fatalf("task.assigned 应有 4 行事实，实际 %d: %+v", len(rows), rows)
	}
	it := EmailData{ProductName: "墨线平台", WorkItemType: "iteration",
		WorkItemTitle: "十二月迭代", WorkItemNumber: "CHK-IT3", NodeName: "发布"}
	rows = eventRows("gate.pending", it)
	if len(rows) != 3 { // 产品 / 迭代 / 节点
		t.Fatalf("迭代事件应有 3 行事实，实际 %d: %+v", len(rows), rows)
	}
	empty := eventRows("node.ready", EmailData{})
	if len(empty) != 0 {
		t.Fatalf("空动态信息不应产生事实行: %+v", empty)
	}
}

// TestRenderRejectedEmailIncludesComment 驳回邮件正文必须包含评审意见 / 驳回理由原文，
// 且多行意见保留换行；无意见时不渲染意见块（不留空占位）。
func TestRenderRejectedEmailIncludesComment(t *testing.T) {
	d := sampleData()
	d.ReviewComment = "接口契约缺少错误码定义\n鉴权流程需补充时序图"
	_, body, err := renderEventEmail(sampleEv("node.rejected"), "节点被驳回", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		"评审意见",
		"接口契约缺少错误码定义",
		"鉴权流程需补充时序图",
		"接口契约缺少错误码定义<br>鉴权流程需补充时序图",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("驳回邮件正文应含 %q: %q", want, html)
		}
	}

	// 中止请求被驳回：正文渲染「驳回理由」。
	d2 := sampleData()
	d2.ReviewComment = "该任务已进入测试阶段，不满足中止条件"
	_, body, err = renderEventEmail(sampleEv("task.cancel_rejected"), "任务中止被驳回", d2, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html = string(body)
	for _, want := range []string{"驳回理由", "该任务已进入测试阶段，不满足中止条件"} {
		if !strings.Contains(html, want) {
			t.Fatalf("中止驳回邮件正文应含 %q: %q", want, html)
		}
	}

	// 非驳回事件：即使携带意见也不渲染意见块（模板不引用）。
	d3 := sampleData()
	d3.ReviewComment = "不应出现"
	_, body, err = renderEventEmail(sampleEv("node.passed"), "节点已通过", d3, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Contains(string(body), "评审意见") {
		t.Fatalf("通过邮件不应渲染评审意见块: %q", string(body))
	}
}

// TestRenderBreadcrumbConclusionAndTodo 正文信息层级：面包屑 → 一句话结论 → 待办提示 → 事实表 → 链接。
func TestRenderBreadcrumbConclusionAndTodo(t *testing.T) {
	d := sampleData()
	d.ConsoleURL = "https://chalk.example.com"
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`href="https://chalk.example.com/products/prd_1"`,
		`href="https://chalk.example.com/iterations/itr_3"`,
		`href="https://chalk.example.com/tasks/tsk_11"`,
		`「十二月迭代 › CHK-11 用户登录开发 · 设计评审」节点已提交评审，等待审批`,
		`需要我做什么`,
		`请前往控制台查看节点材料并完成审批。`,
		`>前往审批</a>`,
		`相关链接：`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("正文应含 %q: %q", want, html)
		}
	}
	// 顺序：面包屑在结论之前，结论在事实表之前，待办在事实表之前。
	crumbIdx := strings.Index(html, `›</span>`)
	leadIdx := strings.Index(html, `「十二月迭代 › CHK-11 用户登录开发 · 设计评审」节点已提交评审`)
	todoIdx := strings.Index(html, `需要我做什么`)
	factsIdx := strings.Index(html, `>产品</td>`)
	if crumbIdx < 0 || leadIdx < 0 || todoIdx < 0 || factsIdx < 0 {
		t.Fatalf("正文缺少结构区块: %q", html)
	}
	if !(crumbIdx < leadIdx && leadIdx < todoIdx && todoIdx < factsIdx) {
		t.Fatalf("正文信息层级顺序不符: crumb=%d lead=%d todo=%d facts=%d",
			crumbIdx, leadIdx, todoIdx, factsIdx)
	}

	// 未配置控制台地址时面包屑退化为纯文本，不留死链。
	plain := sampleData()
	_, body, err = renderEventEmail(sampleEv("gate.pending"), "门禁待审批", plain, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html = string(body)
	if strings.Contains(html, "href=") {
		t.Fatalf("未配置控制台地址不应出现链接: %q", html)
	}
	if !strings.Contains(html, "十二月迭代") || !strings.Contains(html, "设计评审") {
		t.Fatalf("纯文本面包屑仍应展示上下文: %q", html)
	}
}

// TestEventLeadPerEvent 一句话结论覆盖全部事件类型，使用显示名与业务编号，无内部 ID。
func TestEventLeadPerEvent(t *testing.T) {
	d := sampleData()
	ctx := "「十二月迭代 › CHK-11 用户登录开发 · 设计评审」"
	cases := []struct{ event, want string }{
		{"node.started", "张三 已开始推进" + ctx + "节点"},
		{"node.ready", ctx + "节点已就绪，现在可以开始推进"},
		{"node.passed", "张三 通过了" + ctx + "节点评审，可以继续下一步"},
		{"node.rejected", "张三 驳回了" + ctx + "节点，请按评审意见修改后重新提交"},
		{"gate.pending", ctx + "节点已提交评审，等待审批"},
		{"gate.overdue", ctx + "节点的评审已超过 SLA（已等待约 26.5 小时）"},
		{"gate.escalated", ctx + "节点的评审超时已升级（已等待约 26.5 小时）"},
		{"task.assigned", "任务「CHK-11 用户登录开发」指派给 张三"},
		{"task.cancel_requested", "张三 发起了任务「CHK-11 用户登录开发」的中止请求，等待审批"},
		{"task.cancelled", "任务「CHK-11 用户登录开发」已中止"},
		{"task.cancel_rejected", "任务「CHK-11 用户登录开发」的中止请求被驳回"},
		{"artifact.added", "张三 在" + ctx + "节点新增了材料"},
	}
	for _, c := range cases {
		got := d.eventLead(c.event, "事件标签")
		if got != c.want {
			t.Errorf("%s 结论不符: got %q want %q", c.event, got, c.want)
		}
		if strings.Contains(got, "tsk_11") || strings.Contains(got, "node_design") ||
			strings.Contains(got, "itr_3") || strings.Contains(got, "usr_1") {
			t.Errorf("%s 结论不应包含内部 ID: %q", c.event, got)
		}
	}

	it := EmailData{ProductName: "墨线平台", ProductKey: "CHK",
		WorkItemType: "iteration", WorkItemTitle: "十二月迭代", WorkItemNumber: "CHK-IT3",
		IterationStatus: "closed"}
	if got := it.eventLead("iteration.created", "迭代已创建"); got != "产品「墨线平台」新建了迭代「十二月迭代」" {
		t.Errorf("迭代创建结论不符: %q", got)
	}
	if got := it.eventLead("iteration.closed", "迭代已收尾"); got != "迭代「十二月迭代」已收尾（关闭）" {
		t.Errorf("迭代收尾结论不符: %q", got)
	}
	it.IterationStatus = "cancelled"
	if got := it.eventLead("iteration.closed", "迭代已收尾"); got != "迭代「十二月迭代」已取消" {
		t.Errorf("迭代取消结论不符: %q", got)
	}

	// 数据缺失时给出可读降级文案，不出现空句。
	if got := (EmailData{}).eventLead("gate.pending", "门禁待审批"); got != "事件「门禁待审批」已发生" {
		t.Fatalf("空数据结论降级不符: %q", got)
	}

	// 无操作人时不出现空的操作人前缀。
	noActor := sampleData()
	noActor.ActorName, noActor.ActorUsername = "", ""
	if got := noActor.eventLead("node.ready", "节点可开始"); got != ctx+"节点已就绪，现在可以开始推进" {
		t.Errorf("无操作人结论不符: %q", got)
	}
	if got := noActor.eventLead("task.assigned", "任务已指派"); got != "任务「CHK-11 用户登录开发」已指派" {
		t.Errorf("无操作人指派结论不符: %q", got)
	}
}

// TestTodoBlockByEvent 「需要我做什么」只对需要收件人行动的事件渲染，并带直达按钮。
func TestTodoBlockByEvent(t *testing.T) {
	d := sampleData()
	for _, ev := range []string{"gate.pending", "gate.overdue", "gate.escalated",
		"node.ready", "node.rejected", "task.assigned",
		"task.cancel_requested", "task.cancel_rejected", "artifact.added"} {
		todo := d.todoFor(ev)
		if todo == nil || todo.Title != "需要我做什么" || todo.Text == "" {
			t.Fatalf("%s 应有待办提示: %+v", ev, todo)
		}
	}
	for _, ev := range []string{"node.started", "node.passed", "iteration.created",
		"iteration.closed", "task.cancelled"} {
		if todo := d.todoFor(ev); todo != nil {
			t.Fatalf("%s 不应有待办提示: %+v", ev, todo)
		}
	}

	// 未配置控制台地址时待办保留文案但不渲染按钮。
	plain := sampleData()
	todo := plain.todoFor("gate.pending")
	if todo == nil || todo.Text == "" || todo.CTA.URL != "" {
		t.Fatalf("无控制台地址时待办应退化为纯文本: %+v", todo)
	}

	d.ConsoleURL = "https://chalk.example.com"
	_, body, err := renderEventEmail(sampleEv("node.passed"), "节点已通过", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if strings.Contains(string(body), "需要我做什么") {
		t.Fatalf("节点通过事件不应渲染待办提示: %q", string(body))
	}
}

// TestRenderEventEmailEnglish 英文语境：主题、标题、结论、待办、事实表、按钮与页脚同步本地化。
func TestRenderEventEmailEnglish(t *testing.T) {
	d := sampleData()
	d.Locale = "en-US"
	d.ConsoleURL = "https://chalk.example.com"
	subject, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", d, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if got := decodeSubject(subject); got != "[墨线平台] Gate pending review: 十二月迭代 › CHK-11 用户登录开发 · 设计评审" {
		t.Fatalf("英文主题不符: %q", got)
	}
	html := string(body)
	for _, want := range []string{
		"Gate pending review",
		"What you need to do",
		"Review the node artifacts in the console and complete the approval.",
		">Product</td>",
		">Iteration</td>",
		">Work item</td>",
		">Node</td>",
		"Go to review",
		"Related links: ",
		"This email was sent automatically by the Chalkline platform",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("英文正文应含 %q: %q", want, html)
		}
	}
	for _, no := range []string{">墨线</span>", "需要我做什么", ">产品</td>", "前往审批"} {
		if strings.Contains(html, no) {
			t.Fatalf("英文正文不应含中文文案 %q: %q", no, html)
		}
	}
}

// TestRenderEventEmailEmptyDataFallback 有事件但动态数据为空时给出可读降级，不出现空占位或内部 ID。
func TestRenderEventEmailEmptyDataFallback(t *testing.T) {
	_, body, err := renderEventEmail(sampleEv("gate.pending"), "门禁待审批", EmailData{}, true, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	html := string(body)
	if !strings.Contains(html, "事件「门禁待审批」已发生") {
		t.Fatalf("空数据应给可读降级结论: %q", html)
	}
	for _, bad := range []string{"tsk_11", "（）", "「」", "· ·"} {
		if strings.Contains(html, bad) {
			t.Fatalf("降级正文不应含空占位或内部 ID %q: %q", bad, html)
		}
	}
}
