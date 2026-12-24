// Package platform 提供横切基础设施：配置、日志、数据库迁移、静态凭据加密。
// 它可以被所有层使用，但不得反向 import 业务包（见 docs/structure.md 分层边界）。
package platform

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config 是 chalklined 的全部启动配置。
// 只从环境变量读取（docker compose 注入），无配置文件（docs/tech.md：环境变量 + .env）。
type Config struct {
	// HTTP 监听地址，默认 ":8080"。
	Addr string
	// 数据库连接串，必填；例如 postgres://chalk:pass@localhost:5432/chalkline?sslmode=disable。
	DatabaseURL string
	// 日志级别：debug | info | warn | error，默认 info。
	LogLevel string
	// 数据库初始化失败后的重试间隔，默认 5s。
	DBRetryInterval time.Duration
	// HTTP 服务器读/写超时，默认 30s / 60s。
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	// JWT 签名密钥；未设置时进程启动生成临时密钥并告警（重启后会话失效，生产必须设置）。
	JWTSecret string
	// 控制台会话有效期（JWT TTL），默认 30 天；控制台每次打开会静默续期。
	SessionTTL time.Duration
	// 会话 Cookie 的 Secure 策略：auto（按 TLS/X-Forwarded-Proto，默认）/ always / never。
	SessionCookieSecure string
	// 静态凭据加密密钥（CHALKLINE_SECRET_KEY；未设置回退 JWTSecret）。
	// 用途：SMTP 发件密码加密落库（红线 8 唯一例外，见 secret.go）。
	SecretKey string
	// 首启 admin 引导凭据（可选）：users 表为空且二者非空时自动创建 admin。
	AdminUsername string
	AdminPassword string

	// ---- 集成（integration 模块，M2）：全部可选，凭据只经环境变量，不落库 ----

	// OutboundAllowlist 允许出站的 host 后缀（逗号分隔）；空 = 拒绝一切出站，"*" = 放行全部。
	OutboundAllowlist []string
	// Outline 知识库：baseURL 与 API token（材料快照用，尽力而为）。
	OutlineBaseURL string
	OutlineToken   string
	// Redmine：baseURL 与 API key（issue 标题快照，单向出站不回写）。
	RedmineBaseURL string
	RedmineToken   string
	// Git / SVN 分发凭据：成果物推送到代码库时使用（Git 走 GitLab 兼容 commits API，SVN 走 WebDAV）。
	GitToken string
	SVNToken string
	// Webhook 订阅：URL 与 HMAC-SHA256 签名密钥。
	WebhookURL    string
	WebhookSecret string
	// SMTP 邮件通知：只发内网 SMTP；NotifyEmails 是兜底收件人列表（通知默认按事件发给相关成员邮箱）。
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	// SMTPTLSMode：none（明文，默认）| starttls（连接后升级）| tls（隐式 TLS，465 常用）。
	SMTPTLSMode string
	// SMTPTLSSkipVerify：跳过 TLS 证书校验（仅内网自签证书场景，默认 false）。
	SMTPTLSSkipVerify bool
	// SMTPAuthMethod：auto（默认，按服务器声明选择）| plain | login | cram-md5。
	SMTPAuthMethod string
	// ConsoleURL 是控制台对外访问地址（如 https://chalkline.example.com）：邮件正文里
	// 任务 / 迭代 / 节点等关键信息的深层链接以它为根；空 = 邮件只展示文字。
	// 管理台「邮箱配置」保存的 console_url 优先于它。
	ConsoleURL   string
	NotifyEmails []string
	// OutboxInterval 是通知投递器的轮询间隔，默认 5s。
	OutboxInterval time.Duration

	// ---- 大语言模型（BYOK）配置：全部可选，凭据可只经环境变量，也可在管理台保存 ----

	// LLMEnabled 是环境变量层的启用意图；管理台保存过配置时以库内 enabled 为准。
	LLMEnabled bool
	// LLMBaseURL 是 OpenAI 兼容的 API 根地址（如 https://api.openai.com/v1）。
	LLMBaseURL string
	// LLMAPIKey 是大模型 API Key（只进内存 / 管理台密文，不进日志）。
	LLMAPIKey string
	// LLMHeadersJSON 是自定义请求头 JSON 对象文本（非机密值，如 OpenCode 类网关的额外字段）。
	LLMHeadersJSON string
	// LLMTLSSkipVerify：跳过 TLS 证书校验（仅内网自签证书场景，默认 false）。
	LLMTLSSkipVerify bool
	// LLMModel 是默认模型名。
	LLMModel string
	// LLMProvider 是展示用标识（openai / azure / ollama / 自建）。
	LLMProvider string
	// LLMTemperature 是采样温度（0–2；0 按默认 0.2）。
	LLMTemperature float64
	// LLMMaxTokens 是单次回复上限（0 = 交给模型默认）。
	LLMMaxTokens int
	// LLMTimeout 是单次调用超时，默认 60s。
	LLMTimeout time.Duration

	// ---- M3 规模化 ----

	// ReviewSLA 评审超期阈值：awaiting_review 超过该时长未裁决即提醒评审人，默认 24h。
	ReviewSLA time.Duration
	// ReviewEscalation 升级阈值：超过该时长升级给产品 owner / admin，默认 0 = 3×SLA。
	ReviewEscalation time.Duration
	// ReviewScanInterval SLA 监控器扫描间隔，默认 10m。
	ReviewScanInterval time.Duration
	// EventsInterval SSE 事件尾随轮询间隔，默认 3s。
	EventsInterval time.Duration

	// ---- 节点文件备份（本地磁盘，不变量 25）----

	// FileStorageDir 是文件字节的本地存储根目录（挂载卷）；默认 ./data/files。
	FileStorageDir string
	// FileMaxBytes 是单文件大小上限（字节），默认 50 MiB。
	FileMaxBytes int64
}

// Load 从环境变量构造配置并校验必填项。
func Load() (Config, error) {
	cfg := Config{
		Addr:                envString("CHALKLINE_ADDR", ":8080"),
		DatabaseURL:         os.Getenv("CHALKLINE_DATABASE_URL"),
		LogLevel:            strings.ToLower(envString("CHALKLINE_LOG_LEVEL", "info")),
		DBRetryInterval:     envDuration("CHALKLINE_DB_RETRY_INTERVAL", 5*time.Second),
		ReadTimeout:         envDuration("CHALKLINE_READ_TIMEOUT", 30*time.Second),
		WriteTimeout:        envDuration("CHALKLINE_WRITE_TIMEOUT", 60*time.Second),
		JWTSecret:           os.Getenv("CHALKLINE_JWT_SECRET"),
		SessionTTL:          envDuration("CHALKLINE_SESSION_TTL", 30*24*time.Hour),
		SessionCookieSecure: strings.ToLower(envString("CHALKLINE_SESSION_COOKIE_SECURE", "auto")),
		SecretKey:           envString("CHALKLINE_SECRET_KEY", os.Getenv("CHALKLINE_JWT_SECRET")),
		AdminUsername:       os.Getenv("CHALKLINE_ADMIN_USERNAME"),
		AdminPassword:       os.Getenv("CHALKLINE_ADMIN_PASSWORD"),

		OutboundAllowlist: envList("CHALKLINE_OUTBOUND_ALLOWLIST"),
		OutlineBaseURL:    os.Getenv("CHALKLINE_OUTLINE_BASE_URL"),
		OutlineToken:      os.Getenv("CHALKLINE_OUTLINE_TOKEN"),
		RedmineBaseURL:    os.Getenv("CHALKLINE_REDMINE_BASE_URL"),
		RedmineToken:      os.Getenv("CHALKLINE_REDMINE_TOKEN"),
		GitToken:          os.Getenv("CHALKLINE_GIT_TOKEN"),
		SVNToken:          os.Getenv("CHALKLINE_SVN_TOKEN"),
		WebhookURL:        os.Getenv("CHALKLINE_WEBHOOK_URL"),
		WebhookSecret:     os.Getenv("CHALKLINE_WEBHOOK_SECRET"),
		SMTPHost:          os.Getenv("CHALKLINE_SMTP_HOST"),
		SMTPPort:          envInt("CHALKLINE_SMTP_PORT", 25),
		SMTPUsername:      os.Getenv("CHALKLINE_SMTP_USERNAME"),
		SMTPPassword:      os.Getenv("CHALKLINE_SMTP_PASSWORD"),
		SMTPFrom:          os.Getenv("CHALKLINE_SMTP_FROM"),
		SMTPTLSMode:       strings.ToLower(envString("CHALKLINE_SMTP_TLS", "none")),
		SMTPTLSSkipVerify: envBool("CHALKLINE_SMTP_TLS_SKIP_VERIFY", false),
		SMTPAuthMethod:    strings.ToLower(envString("CHALKLINE_SMTP_AUTH_METHOD", "auto")),
		ConsoleURL:        strings.TrimRight(strings.TrimSpace(os.Getenv("CHALKLINE_CONSOLE_URL")), "/"),
		NotifyEmails:      envList("CHALKLINE_NOTIFY_EMAILS"),
		OutboxInterval:    envDuration("CHALKLINE_OUTBOX_INTERVAL", 5*time.Second),

		LLMEnabled:       envBool("CHALKLINE_LLM_ENABLED", false),
		LLMBaseURL:       strings.TrimRight(os.Getenv("CHALKLINE_LLM_BASE_URL"), "/"),
		LLMAPIKey:        os.Getenv("CHALKLINE_LLM_API_KEY"),
		LLMHeadersJSON:   os.Getenv("CHALKLINE_LLM_HEADERS"),
		LLMTLSSkipVerify: envBool("CHALKLINE_LLM_TLS_SKIP_VERIFY", false),
		LLMModel:         os.Getenv("CHALKLINE_LLM_MODEL"),
		LLMProvider:      envString("CHALKLINE_LLM_PROVIDER", "openai"),
		LLMTemperature:   envFloat("CHALKLINE_LLM_TEMPERATURE", 0.2),
		LLMMaxTokens:     envInt("CHALKLINE_LLM_MAX_TOKENS", 0),
		LLMTimeout:       envDuration("CHALKLINE_LLM_TIMEOUT", 60*time.Second),

		ReviewSLA:          envDuration("CHALKLINE_REVIEW_SLA", 24*time.Hour),
		ReviewEscalation:   envDuration("CHALKLINE_REVIEW_ESCALATION", 0),
		ReviewScanInterval: envDuration("CHALKLINE_REVIEW_SCAN_INTERVAL", 10*time.Minute),
		EventsInterval:     envDuration("CHALKLINE_EVENTS_INTERVAL", 3*time.Second),

		FileStorageDir: envString("CHALKLINE_FILE_STORAGE_DIR", "./data/files"),
		FileMaxBytes:   envInt64("CHALKLINE_FILE_MAX_BYTES", 50<<20),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("CHALKLINE_DATABASE_URL 未设置")
	}
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return Config{}, fmt.Errorf("CHALKLINE_LOG_LEVEL 非法: %q", cfg.LogLevel)
	}
	switch cfg.SMTPTLSMode {
	case "none", "starttls", "tls":
	default:
		return Config{}, fmt.Errorf("CHALKLINE_SMTP_TLS 非法: %q（应为 none / starttls / tls）", cfg.SMTPTLSMode)
	}
	switch cfg.SMTPAuthMethod {
	case "auto", "plain", "login", "cram-md5":
	default:
		return Config{}, fmt.Errorf("CHALKLINE_SMTP_AUTH_METHOD 非法: %q（应为 auto / plain / login / cram-md5）", cfg.SMTPAuthMethod)
	}
	switch cfg.SessionCookieSecure {
	case "auto", "always", "never":
	default:
		return Config{}, fmt.Errorf("CHALKLINE_SESSION_COOKIE_SECURE 非法: %q（应为 auto / always / never）", cfg.SessionCookieSecure)
	}
	if cfg.ConsoleURL != "" {
		if u, err := url.Parse(cfg.ConsoleURL); err != nil || u.Host == "" ||
			(u.Scheme != "http" && u.Scheme != "https") {
			return Config{}, fmt.Errorf("CHALKLINE_CONSOLE_URL 非法: %q（应为 http(s):// 开头的绝对地址）", cfg.ConsoleURL)
		}
	}
	return cfg, nil
}

func envString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// envInt64 读 int64 环境变量（非法值或非正数取默认）。
func envInt64(key string, def int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// envFloat 读浮点环境变量（非法值或空值取默认）。
func envFloat(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

// envBool 读布尔环境变量（1/t/T/true/TRUE 任一为真，其余为假）。
func envBool(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

// envList 读逗号分隔列表环境变量（空白项忽略）。
func envList(key string) []string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return nil
	}
	out := []string{}
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
