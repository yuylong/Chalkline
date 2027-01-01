package notify

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

// SMTP 是邮件通道：只对需要人工关注的事件发送（节点开始/进展、门禁待审批/超期/升级、
// 任务指派、迭代收尾）。只发配置的内网 SMTP（docs/domain/integrations.md「安全」）。
// 收件人按事件解析为「相关成员」的邮箱（Recipients，server 组装层注入 app 层解析）；
// To 只是解析不出相关用户时的兜底（CHALKLINE_NOTIFY_EMAILS）。
// M4 起生效配置可经管理台维护：Resolve 非空时每轮投递前重新解析（保存即生效，
// 无需重启）；nil 则用下方静态字段（环境变量直配，测试同）。
type SMTP struct {
	Host     string // CHALKLINE_SMTP_HOST
	Port     int    // CHALKLINE_SMTP_PORT，默认 25
	Username string // 可选
	Password string // 可选
	From     string // CHALKLINE_SMTP_FROM
	// To 是兜底收件人（CHALKLINE_NOTIFY_EMAILS）：仅在 Recipients 未注入或
	// 解析不出任何相关用户时使用，避免通知静默丢失。
	To      []string
	Timeout time.Duration // 默认 10s

	// TLSMode：none（明文，默认）| starttls（连接后 EHLO 升级）| tls（隐式 TLS，465 常用）。
	TLSMode string // CHALKLINE_SMTP_TLS
	// TLSSkipVerify 跳过证书校验（CHALKLINE_SMTP_TLS_SKIP_VERIFY，内网自签场景）。
	TLSSkipVerify bool
	// AuthMethod：auto（默认，按服务器声明选择）| plain | login | cram-md5（CHALKLINE_SMTP_AUTH_METHOD）。
	AuthMethod string

	// Resolve 运行时解析生效配置（server 组装层注入 app 层合并结果）。
	Resolve func(ctx context.Context) (SMTPRuntime, bool)
	// Recipients 按事件解析收件人（server 组装层注入 app.NotifyRecipients）。
	// 返回 nil 时退化为静态 To（环境变量直配部署 / 解析不出相关用户）；
	// 返回非 nil 空列表（相关用户全部关闭该类型邮件）时不回退 To，直接跳过发送。
	Recipients func(ctx context.Context, ev store.OutboxRow) ([]Recipient, error)
	// TimezoneOfUser 按成员 id 读取个人 IANA 时区偏好（空串 = 未设置/跟随默认；
	// server 组装层注入 app.Service.UserTimezone）。nil 时统一按进程默认时区渲染。
	TimezoneOfUser func(ctx context.Context, userID string) (string, error)
	// Data 按事件解析邮件动态信息（server 组装层注入 app.NotifyEmailData）：
	// 产品名、工作项标题、节点名、操作者显示名等，发送前填入 HTML 模板。
	// nil 或解析失败时回退通用模板（只展示事件元数据，不阻断投递）。
	Data func(ctx context.Context, ev store.OutboxRow) (EmailData, bool)

	// ConsoleURL 是控制台对外地址（CHALKLINE_CONSOLE_URL，静态配置用）；
	// 邮件正文据此生成跳转链接，空 = 只展示纯文本。
	ConsoleURL string
}

// Recipient 是解析出的邮件收件人：Email 为投递地址，UserID 为对应成员 id
// （兜底收件人无对应成员时为空）。
type Recipient struct {
	Email  string
	UserID string
}

// SMTPRuntime 是运行时解析出的生效发件配置。
type SMTPRuntime struct {
	Enabled       bool
	Host          string
	Port          int
	Username      string
	Password      string
	From          string
	TLSMode       string // none / starttls / tls
	TLSSkipVerify bool
	AuthMethod    string // auto / plain / login / cram-md5
	// ConsoleURL 是控制台对外地址（邮件深层链接的根；空 = 不生成链接）。
	ConsoleURL string
}

// notifyEvents 是发送邮件的事件集合（其余事件只走 webhook）；
// 具体收件人由 app 层按事件语义解析为相关成员。
var notifyEvents = map[string]string{
	"iteration.created":     "迭代已创建",
	"node.started":          "节点已开始",
	"node.ready":            "节点可开始",
	"node.passed":           "节点已通过",
	"node.rejected":         "节点被驳回",
	"gate.pending":          "门禁待审批",
	"gate.overdue":          "评审超期提醒",
	"gate.escalated":        "评审超时升级",
	"task.assigned":         "任务已指派",
	"task.cancel_requested": "任务中止待审批",
	"task.cancelled":        "任务已中止",
	"task.cancel_rejected":  "任务中止被驳回",
	"iteration.closed":      "迭代已收尾",
	"artifact.added":        "材料已添加",
}

func (m *SMTP) Name() string { return "smtp" }

// Interested 报告事件是否需要发邮件（由 Dispatcher 侧在构造时用于跳过）。
func (m *SMTP) Interested(eventType string) bool { return notifyEvents[eventType] != "" }

func (m *SMTP) port() int {
	if m.Port > 0 {
		return m.Port
	}
	return 25
}

func (m *SMTP) timeout() time.Duration {
	if m.Timeout > 0 {
		return m.Timeout
	}
	return 10 * time.Second
}

// tlsMode 归一化 TLS 模式；空或未知值按 none（明文，保持既有行为）。
func (m *SMTP) tlsMode() string { return normalizeTLSMode(m.TLSMode) }

// normalizeTLSMode 归一化 TLS 模式（none / starttls / tls）。
func normalizeTLSMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "starttls":
		return "starttls"
	case "tls":
		return "tls"
	default:
		return "none"
	}
}

// normalizeAuthMethod 归一化认证方式；空或未知值按 auto（按服务器声明选择）处理。
func normalizeAuthMethod(method string) string {
	switch m := strings.ToLower(strings.TrimSpace(method)); m {
	case "plain", "login", "cram-md5":
		return m
	default:
		return "auto"
	}
}

// advertisedAuth 取服务器 EHLO 声明的 AUTH 机制（大写，如 PLAIN LOGIN）；未声明返回 nil。
// 兼容旧式 `AUTH=LOGIN PLAIN` 扩展名（部分 Exchange / Coremail 服务使用）。
func advertisedAuth(c *smtp.Client) []string {
	var out []string
	seen := map[string]bool{}
	add := func(mechs ...string) {
		for _, m := range mechs {
			m = strings.ToUpper(strings.TrimSpace(m))
			if m != "" && !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	if ok, ext := c.Extension("AUTH"); ok {
		add(strings.Fields(ext)...)
	}
	for _, mech := range []string{"PLAIN", "LOGIN", "CRAM-MD5"} {
		if ok, _ := c.Extension("AUTH=" + mech); ok {
			add(mech)
		}
	}
	return out
}

// pickSMTPAuth 按配置选择认证机制：
// - auto：优先 PLAIN，其次 LOGIN、CRAM-MD5（仅从服务器声明的机制里挑）；服务器未声明时回退 PLAIN（兼容旧行为）。
// - plain / login / cram-md5：强制使用对应机制（服务器声明不完整时也能显式指定）。
func pickSMTPAuth(method, host, username, password string, advertised []string) (smtp.Auth, string) {
	switch normalizeAuthMethod(method) {
	case "plain":
		return smtp.PlainAuth("", username, password, host), "PLAIN"
	case "login":
		return &loginAuth{host: host, username: username, password: password}, "LOGIN"
	case "cram-md5":
		return smtp.CRAMMD5Auth(username, password), "CRAM-MD5"
	default:
		if len(advertised) == 0 {
			return smtp.PlainAuth("", username, password, host), "PLAIN"
		}
		switch {
		case hasAuthMechanism(advertised, "PLAIN"):
			return smtp.PlainAuth("", username, password, host), "PLAIN"
		case hasAuthMechanism(advertised, "LOGIN"):
			return &loginAuth{host: host, username: username, password: password}, "LOGIN"
		case hasAuthMechanism(advertised, "CRAM-MD5"):
			return smtp.CRAMMD5Auth(username, password), "CRAM-MD5"
		default:
			// 服务器只声明了不支持的机制：仍尝试 PLAIN，让错误信息带出服务器响应。
			return smtp.PlainAuth("", username, password, host), "PLAIN"
		}
	}
}

func hasAuthMechanism(advertised []string, mech string) bool {
	for _, m := range advertised {
		if strings.EqualFold(m, mech) {
			return true
		}
	}
	return false
}

func authMechanismsLabel(advertised []string) string {
	if len(advertised) == 0 {
		return "（未声明）"
	}
	return strings.Join(advertised, " ")
}

func isLocalSMTPHost(name string) bool {
	return name == "localhost" || name == "127.0.0.1" || name == "::1"
}

// loginAuth 实现 RFC 4616 兼容之外的 AUTH LOGIN（用户名、密码分两步 base64 发送）：
// 常见于 163/QQ/Exchange 等只支持 LOGIN 的邮件服务；TLS 保护要求与 PlainAuth 一致。
type loginAuth struct {
	host     string
	username string
	password string
	step     int
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !isLocalSMTPHost(server.Name) {
		return "", nil, errors.New("unencrypted connection")
	}
	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}
	a.step = 0
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	var resp string
	switch a.step {
	case 0:
		resp = a.username
	case 1:
		resp = a.password
	default:
		return nil, errors.New("unexpected server challenge")
	}
	a.step++
	return []byte(resp), nil
}

func (m *SMTP) Send(ctx context.Context, ev store.OutboxRow) error {
	label, ok := notifyEvents[ev.EventType]
	if !ok {
		return nil // 非邮件事件：视为成功，交给其他通道
	}
	host, port, username, password, from := m.Host, m.port(), m.Username, m.Password, m.From
	tlsMode, skipVerify := m.tlsMode(), m.TLSSkipVerify
	authMethod := normalizeAuthMethod(m.AuthMethod)
	consoleURL := m.ConsoleURL
	if m.Resolve != nil {
		cfg, ok := m.Resolve(ctx)
		if !ok || !cfg.Enabled {
			return nil // 未启用：静默跳过，不阻断其他通道
		}
		host, port, username, password, from = cfg.Host, cfg.Port, cfg.Username, cfg.Password, cfg.From
		tlsMode, skipVerify = cfg.TLSMode, cfg.TLSSkipVerify
		authMethod = normalizeAuthMethod(cfg.AuthMethod)
		consoleURL = cfg.ConsoleURL
		if port == 0 {
			port = 25
		}
	}
	if host == "" || from == "" {
		// 邮件未配置完整：门禁事件也不该因此阻断 webhook 投递。
		return nil
	}
	recipients, err := m.recipients(ctx, ev)
	if err != nil {
		return err
	}
	if len(recipients) == 0 {
		return nil // 无相关用户且无兜底收件人：静默跳过
	}
	data, hasData := m.emailData(ctx, ev)
	data.ConsoleURL = consoleURL // 链接根由生效配置决定（不依赖 app 层解析）
	loc := m.emailLocation(ctx, data, recipients)
	subject, body, err := renderEventEmail(ev, label, data, hasData, loc)
	if err != nil {
		return err
	}
	emails := recipientEmails(recipients)
	msg := buildHTMLMessage(from, emails, subject, body)
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	return m.sendMail(ctx, addr, host, username, password, from, tlsMode, skipVerify, authMethod, emails, msg)
}

// emailLocation 决定本封邮件正文时间的展示时区：
// 单收件人取该收件人的个人时区；多人取事件主要操作人（EmailData.ActorID）的个人时区；
// 未设置、无操作人或解析失败时返回 nil（回退进程默认时区 time.Local）。
// 一封邮件仍只渲染一次正文、单封群发，不做逐收件人拆分。
func (m *SMTP) emailLocation(ctx context.Context, d EmailData, recipients []Recipient) *time.Location {
	if m.TimezoneOfUser == nil {
		return nil
	}
	userID := ""
	if len(recipients) == 1 {
		userID = recipients[0].UserID
	} else if d.ActorID != "" {
		userID = d.ActorID
	}
	if userID == "" {
		return nil
	}
	tz, err := m.TimezoneOfUser(ctx, userID)
	if err != nil {
		return nil
	}
	return loadLocation(tz)
}

// recipientEmails 取收件人地址列表（保持解析顺序）。
func recipientEmails(recipients []Recipient) []string {
	out := make([]string, 0, len(recipients))
	for _, r := range recipients {
		out = append(out, r.Email)
	}
	return out
}

// emailData 解析本封邮件的动态信息：注入 Data 时按事件解析（主体已删除等
// 情况返回 ok=false）；未注入时同样回退通用模板，不阻断投递。
func (m *SMTP) emailData(ctx context.Context, ev store.OutboxRow) (EmailData, bool) {
	if m.Data == nil {
		return EmailData{}, false
	}
	return m.Data(ctx, ev)
}

// recipients 解析本封邮件的收件人：注入 Recipients 时按事件解析相关成员邮箱；
// nil 结果（解析不出相关用户）或未注入时回退静态兜底列表 To。
// 非 nil 空列表表示相关用户存在但全部主动关闭了该类型邮件，不回退兜底
// （Send 中按无收件人静默跳过）。
func (m *SMTP) recipients(ctx context.Context, ev store.OutboxRow) ([]Recipient, error) {
	if m.Recipients != nil {
		list, err := m.Recipients(ctx, ev)
		if err != nil {
			return nil, fmt.Errorf("解析通知收件人失败: %w", err)
		}
		if list != nil {
			return list, nil
		}
	}
	out := make([]Recipient, 0, len(m.To))
	for _, email := range m.To {
		out = append(out, Recipient{Email: email})
	}
	return out, nil
}

// SendTest 发送测试邮件（管理台「发送测试邮件」按钮）：走与事件投递完全相同的
// 拨号 / TLS / 认证路径，收件人由调用方给定（当前登录账号的邮箱），失败直接返回错误。
// locale / timezone 为当前登录管理员的界面语言与个人时区偏好。
func (m *SMTP) SendTest(ctx context.Context, cfg SMTPRuntime, to []string, locale, timezone string) error {
	port := cfg.Port
	if port == 0 {
		port = 25
	}
	msg, err := m.buildTestMessage(cfg.From, to, cfg.ConsoleURL, locale, timezone)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", port))
	return m.sendMail(ctx, addr, cfg.Host, cfg.Username, cfg.Password, cfg.From,
		normalizeTLSMode(cfg.TLSMode), cfg.TLSSkipVerify, normalizeAuthMethod(cfg.AuthMethod), to, msg)
}

// buildTestMessage 构造测试邮件（HTML 模板渲染，便于收件人一眼识别来源）。
func (m *SMTP) buildTestMessage(from string, to []string, consoleURL, locale, timezone string) ([]byte, error) {
	body, err := renderTestEmail(consoleURL, locale, loadLocation(timezone))
	if err != nil {
		return nil, err
	}
	return buildHTMLMessage(from, to, encodeSubject("[Chalkline] 测试邮件"), body), nil
}

// buildHTMLMessage 组装 HTML 邮件：multipart/alternative 外层 + text/plain 降级
// 正文 + text/html 正文。降级正文给不支持 HTML 的客户端，内容与 HTML 版一致。
func buildHTMLMessage(from string, to []string, subject string, html []byte) []byte {
	alt := "multipart/alternative; boundary=\"_chalkline_alt_\""
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: " + alt + "\r\n")
	b.WriteString("\r\n")
	b.WriteString("--_chalkline_alt_\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("\r\n")
	b.WriteString(encodeBase64Lines(plainAlternative(html)))
	b.WriteString("\r\n--_chalkline_alt_\r\n")
	b.WriteString("Content-Type: text/html; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("\r\n")
	b.WriteString(encodeBase64Lines(html))
	b.WriteString("\r\n--_chalkline_alt_--\r\n")
	return []byte(b.String())
}

// plainAlternative 从 HTML 正文提取降级纯文本：剥掉标签、还原关键实体、
// 每行去首尾空白。收件端不支持 HTML 时仍能读到全部事实。
func plainAlternative(html []byte) []byte {
	text := string(html)
	if start := strings.Index(text, "<body"); start >= 0 {
		if end := strings.Index(text[start:], ">"); end >= 0 {
			text = text[start+end+1:]
		}
	}
	if end := strings.Index(text, "</body>"); end >= 0 {
		text = text[:end]
	}
	text = strings.ReplaceAll(text, "</p>", "\n")
	text = strings.ReplaceAll(text, "</tr>", "\n")
	text = strings.ReplaceAll(text, "</td>", " | ")
	text = strings.ReplaceAll(text, "</h1>", "\n")
	text = strings.ReplaceAll(text, "<br>", "\n")
	text = stripTags(text)
	text = htmlUnescape(text)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return []byte(strings.Join(lines, "\n"))
}

// stripTags 删除全部 HTML 标签（降级正文用，不做完整解析）。
func stripTags(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch {
		case r == '<':
			depth++
		case r == '>':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// htmlUnescape 还原模板转义产生的常见实体（降级正文可读性）。
func htmlUnescape(s string) string {
	replacer := strings.NewReplacer(
		"&lt;", "<", "&gt;", ">", "&quot;", "\"", "&#39;", "'", "&#34;", "\"", "&amp;", "&",
	)
	return replacer.Replace(s)
}

// encodeBase64Lines 按 RFC 2045 每行 76 字符输出 base64（CRLF 结尾）。
func encodeBase64Lines(body []byte) string {
	const lineLen = 76
	enc := base64.StdEncoding.EncodeToString(body)
	var b strings.Builder
	for len(enc) > lineLen {
		b.WriteString(enc[:lineLen])
		b.WriteString("\r\n")
		enc = enc[lineLen:]
	}
	b.WriteString(enc)
	b.WriteString("\r\n")
	return b.String()
}

// sendMail 带 deadline 的 SMTP 投递（net/smtp.SendMail 无超时控制，自行实现拨号）。
// tlsMode：none = 明文；starttls = EHLO 后协商升级；tls = 隐式 TLS（连接即 TLS）。
// skipVerify 仅建议内网自签证书场景使用，公网必须校验。
func (m *SMTP) sendMail(ctx context.Context, addr, host, username, password, from string,
	tlsMode string, skipVerify bool, authMethod string, to []string, msg []byte) error {
	tlsCfg := &tls.Config{ServerName: host, InsecureSkipVerify: skipVerify} //nolint:gosec // 内网自签场景由管理台显式开启
	var conn net.Conn
	var err error
	if tlsMode == "tls" {
		d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: m.timeout()}, Config: tlsCfg}
		conn, err = d.DialContext(ctx, "tcp", addr)
	} else {
		d := net.Dialer{Timeout: m.timeout()}
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp 拨号失败: %w", err)
	}
	deadline := time.Now().Add(m.timeout())
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp 握手失败: %w", err)
	}
	defer func() { _ = c.Quit() }()

	if tlsMode == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("smtp 服务器不支持 STARTTLS")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("smtp STARTTLS 升级失败: %w", err)
		}
	}
	if username != "" {
		advertised := advertisedAuth(c)
		auth, mech := pickSMTPAuth(authMethod, host, username, password, advertised)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("smtp 认证失败（机制 %s；服务器声明支持：%s；可在管理台切换认证方式）: %w",
				mech, authMechanismsLabel(advertised), err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("smtp MAIL FROM 失败: %w", err)
	}
	for _, rcpt := range to {
		if err := c.Rcpt(rcpt); err != nil {
			return fmt.Errorf("smtp RCPT TO %s 失败: %w", rcpt, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA 失败: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp 写信失败: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp 结束信体失败: %w", err)
	}
	return nil
}
