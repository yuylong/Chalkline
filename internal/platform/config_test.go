package platform

import (
	"testing"
	"time"
)

// 控制台会话有效期：默认 30 天，CHALKLINE_SESSION_TTL 可覆盖。
func TestLoadSessionTTL(t *testing.T) {
	t.Setenv("CHALKLINE_DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	t.Setenv("CHALKLINE_SESSION_TTL", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SessionTTL != 30*24*time.Hour {
		t.Errorf("默认会话有效期 = %v，期望 %v", cfg.SessionTTL, 30*24*time.Hour)
	}

	t.Setenv("CHALKLINE_SESSION_TTL", "720h")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SessionTTL != 720*time.Hour {
		t.Errorf("会话有效期 = %v，期望 720h", cfg.SessionTTL)
	}
}

// 会话 Cookie 的 Secure 策略：默认 auto，可显式覆盖，非法值启动即报错。
func TestLoadSessionCookieSecure(t *testing.T) {
	t.Setenv("CHALKLINE_DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	t.Setenv("CHALKLINE_SESSION_COOKIE_SECURE", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SessionCookieSecure != "auto" {
		t.Errorf("默认策略 = %q，期望 auto", cfg.SessionCookieSecure)
	}

	t.Setenv("CHALKLINE_SESSION_COOKIE_SECURE", "NEVER")
	if cfg, err = Load(); err != nil || cfg.SessionCookieSecure != "never" {
		t.Errorf("显式策略应归一化为 never，实际 %q err=%v", cfg.SessionCookieSecure, err)
	}

	t.Setenv("CHALKLINE_SESSION_COOKIE_SECURE", "bogus")
	if _, err := Load(); err == nil {
		t.Error("非法策略应报错")
	}
}

// SMTP 认证方式：默认 auto，可显式指定，非法值启动即报错。
func TestLoadSMTPAuthMethod(t *testing.T) {
	t.Setenv("CHALKLINE_DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	t.Setenv("CHALKLINE_SMTP_AUTH_METHOD", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SMTPAuthMethod != "auto" {
		t.Errorf("默认认证方式 = %q，期望 auto", cfg.SMTPAuthMethod)
	}

	t.Setenv("CHALKLINE_SMTP_AUTH_METHOD", "LOGIN")
	if cfg, err = Load(); err != nil || cfg.SMTPAuthMethod != "login" {
		t.Errorf("显式认证方式应归一化为 login，实际 %q err=%v", cfg.SMTPAuthMethod, err)
	}

	t.Setenv("CHALKLINE_SMTP_AUTH_METHOD", "bogus")
	if _, err := Load(); err == nil {
		t.Error("非法认证方式应报错")
	}
}

// 控制台对外地址：去尾斜杠保存，非 http(s) 绝对地址启动即报错。
func TestLoadConsoleURL(t *testing.T) {
	t.Setenv("CHALKLINE_DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	t.Setenv("CHALKLINE_CONSOLE_URL", "")
	if cfg, err := Load(); err != nil || cfg.ConsoleURL != "" {
		t.Fatalf("未设置应为空串: %q err=%v", cfg.ConsoleURL, err)
	}
	t.Setenv("CHALKLINE_CONSOLE_URL", "https://chalk.example.com/")
	if cfg, err := Load(); err != nil || cfg.ConsoleURL != "https://chalk.example.com" {
		t.Fatalf("应去尾斜杠: %q err=%v", cfg.ConsoleURL, err)
	}
	t.Setenv("CHALKLINE_CONSOLE_URL", "chalk.example.com")
	if _, err := Load(); err == nil {
		t.Fatal("缺协议的地址应报错")
	}
}
