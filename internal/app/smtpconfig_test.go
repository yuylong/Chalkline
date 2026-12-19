package app

// smtpconfig_test.go：邮箱配置的纯函数测试——视图合并（环境变量默认值 +
// 库内覆盖）、入参校验。密码永不回显由视图结构保证（无密码字段）。

import (
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/store"
)

func smtpTestService() *Service {
	return &Service{SMTPDefaults: SMTPEnvDefaults{
		Host: "smtp.env.example", Port: 25, Username: "env-user",
		Password: "env-pass", From: "chalk@env.example",
		Recipients: []string{"pm@example.com"},
	}}
}

func TestSMTPViewEnvDefaults(t *testing.T) {
	s := smtpTestService()
	v := s.smtpConfigView(store.SMTPConfigRow{}, false)
	if !v.Enabled {
		t.Fatal("环境变量三要素齐全时默认启用")
	}
	if v.Host != "smtp.env.example" || v.From != "chalk@env.example" || v.Port != 25 {
		t.Fatalf("应展示环境变量默认值: %+v", v)
	}
	if !v.PasswordConfigured {
		t.Fatal("环境变量密码已配置应报 true")
	}
	if v.UpdatedAt != "" || v.UpdatedBy != "" {
		t.Fatal("未保存过不应有更新人/时间")
	}
}

func TestSMTPViewRowOverrides(t *testing.T) {
	s := smtpTestService()
	skip := true
	row := store.SMTPConfigRow{
		Enabled: false, Host: "smtp.console.example", Port: 465,
		Username: "console-user", PasswordEnc: "enc:v1:xxx", FromAddr: "chalk@console.example",
		TLSMode: "tls", TLSSkipVerify: &skip,
		UpdatedBy: "usr_1", UpdatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	v := s.smtpConfigView(row, true)
	if v.Enabled {
		t.Fatal("库内 enabled 应覆盖默认启用")
	}
	if v.Host != "smtp.console.example" || v.Port != 465 ||
		v.Username != "console-user" || v.From != "chalk@console.example" {
		t.Fatalf("库内非空字段应覆盖环境变量: %+v", v)
	}
	if v.TLSMode != "tls" || !v.TLSSkipVerify {
		t.Fatalf("库内 TLS 设置应覆盖环境变量: %+v", v)
	}
	if !v.PasswordConfigured {
		t.Fatal("库内密文存在应报已配置")
	}
	if v.EnvHost != "smtp.env.example" {
		t.Fatal("环境变量默认值应保留为只读提示")
	}
}

func TestSMTPViewRowEmptyFallsBackToEnv(t *testing.T) {
	s := smtpTestService()
	row := store.SMTPConfigRow{Enabled: true, Port: 0} // 全部留空 = 沿用环境变量
	v := s.smtpConfigView(row, true)
	if v.Host != "smtp.env.example" || v.Port != 25 || v.From != "chalk@env.example" {
		t.Fatalf("空字段应回退环境变量: %+v", v)
	}
	if v.TLSMode != "none" || v.TLSSkipVerify {
		t.Fatalf("空 TLS 字段应回退环境变量（none / false）: %+v", v)
	}
	if !v.PasswordConfigured {
		t.Fatal("库内无密文但环境变量有密码应报已配置")
	}
}

func TestSMTPViewNoEnvNoRow(t *testing.T) {
	s := &Service{}
	v := s.smtpConfigView(store.SMTPConfigRow{}, false)
	if v.Enabled {
		t.Fatal("环境变量未配置齐全时默认不启用")
	}
	if v.Port != 25 {
		t.Fatalf("端口缺省应为 25，实际 %d", v.Port)
	}
	if v.PasswordConfigured {
		t.Fatal("无任何密码来源应报未配置")
	}
	if v.EnvRecipients == nil {
		t.Fatal("收件人列表应为空切片而非 null")
	}
}

func TestValidateSMTPInput(t *testing.T) {
	if err := validateSMTPInput(SMTPConfigInput{}); err == nil {
		t.Fatal("空入参应报错")
	}
	str := func(v string) *string { return &v }
	num := func(v int) *int { return &v }
	bol := func(v bool) *bool { return &v }

	if err := validateSMTPInput(SMTPConfigInput{Host: str("smtp://x")}); err == nil {
		t.Fatal("带协议的 host 应报错")
	}
	if err := validateSMTPInput(SMTPConfigInput{Host: str("smtp.example.com")}); err != nil {
		t.Fatalf("纯主机名应通过: %v", err)
	}
	if err := validateSMTPInput(SMTPConfigInput{Port: num(65536)}); err == nil {
		t.Fatal("越界端口应报错")
	}
	if err := validateSMTPInput(SMTPConfigInput{Port: num(0)}); err != nil {
		t.Fatalf("0（默认 25）应通过: %v", err)
	}
	if err := validateSMTPInput(SMTPConfigInput{From: str("not-an-email")}); err == nil {
		t.Fatal("非法发件人应报错")
	}
	if err := validateSMTPInput(SMTPConfigInput{From: str("chalk@example.com")}); err != nil {
		t.Fatalf("合法发件人应通过: %v", err)
	}
	if err := validateSMTPInput(SMTPConfigInput{Enabled: bol(true)}); err != nil {
		t.Fatalf("仅改开关应通过: %v", err)
	}
}

func TestValidateSMTPInputTLS(t *testing.T) {
	str := func(v string) *string { return &v }
	for _, mode := range []string{"none", "starttls", "tls", ""} {
		if err := validateSMTPInput(SMTPConfigInput{TLSMode: str(mode)}); err != nil {
			t.Fatalf("tlsMode %q 应通过: %v", mode, err)
		}
	}
	if err := validateSMTPInput(SMTPConfigInput{TLSMode: str("ssl")}); err == nil {
		t.Fatal("非法 tlsMode 应报错")
	}
	skip := true
	if err := validateSMTPInput(SMTPConfigInput{TLSSkipVerify: &skip}); err != nil {
		t.Fatalf("仅改跳过证书校验应通过: %v", err)
	}
}

// TestValidateSMTPInputTLS 校验 tlsMode 与认证方式取值（空串 = 清除库内设置回退环境变量）。
func TestValidateSMTPInputAuthMethod(t *testing.T) {
	str := func(v string) *string { return &v }
	for _, mode := range []string{"auto", "plain", "login", "cram-md5", "LOGIN", ""} {
		if err := validateSMTPInput(SMTPConfigInput{AuthMethod: str(mode)}); err != nil {
			t.Fatalf("authMethod %q 应通过: %v", mode, err)
		}
	}
	if err := validateSMTPInput(SMTPConfigInput{AuthMethod: str("ntlm")}); err == nil {
		t.Fatal("非法 authMethod 应报错")
	}
}

// TestSMTPViewAuthMethod 认证方式：默认 auto，库内非空覆盖，空串回退环境变量。
func TestSMTPViewAuthMethod(t *testing.T) {
	s := smtpTestService()
	if v := s.smtpConfigView(store.SMTPConfigRow{}, false); v.AuthMethod != "auto" ||
		v.EnvAuthMethod != "auto" {
		t.Fatalf("默认认证方式应为 auto: %+v", v)
	}
	s.SMTPDefaults.AuthMethod = "login"
	if v := s.smtpConfigView(store.SMTPConfigRow{}, false); v.AuthMethod != "login" ||
		v.EnvAuthMethod != "login" {
		t.Fatalf("环境变量认证方式应生效: %+v", v)
	}
	row := store.SMTPConfigRow{AuthMethod: "cram-md5"}
	if v := s.smtpConfigView(row, true); v.AuthMethod != "cram-md5" {
		t.Fatalf("库内认证方式应覆盖环境变量: %+v", v)
	}
	if v := s.smtpConfigView(store.SMTPConfigRow{AuthMethod: ""}, true); v.AuthMethod != "login" {
		t.Fatalf("库内空认证方式应回退环境变量: %+v", v)
	}
}

func TestValidateSMTPTest(t *testing.T) {
	base := SMTPRuntime{Enabled: true, Host: "smtp.example.com", From: "chalk@example.com"}
	rcpt := []string{"pm@example.com"}

	if err := validateSMTPTest(SMTPRuntime{Enabled: false, Host: "smtp.example.com", From: "chalk@example.com"}, rcpt); err == nil {
		t.Fatal("未启用应报错")
	}
	if err := validateSMTPTest(SMTPRuntime{Enabled: true, From: "chalk@example.com"}, rcpt); err == nil {
		t.Fatal("host 缺失应报错")
	}
	if err := validateSMTPTest(SMTPRuntime{Enabled: true, Host: "smtp.example.com"}, rcpt); err == nil {
		t.Fatal("发件人缺失应报错")
	}
	if err := validateSMTPTest(base, nil); err == nil {
		t.Fatal("无收件人应报错")
	}
	if err := validateSMTPTest(base, rcpt); err != nil {
		t.Fatalf("配置齐全应通过: %v", err)
	}
}

// TestSMTPViewConsoleURL 控制台地址：环境变量默认值、库内覆盖、尾斜杠归一化。
func TestSMTPViewConsoleURL(t *testing.T) {
	s := smtpTestService()
	s.SMTPDefaults.ConsoleURL = "https://env.example.com/"
	if v := s.smtpConfigView(store.SMTPConfigRow{}, false); v.ConsoleURL != "https://env.example.com" ||
		v.EnvConsoleURL != "https://env.example.com" {
		t.Fatalf("应展示环境变量控制台地址（去尾斜杠）: %+v", v)
	}
	row := store.SMTPConfigRow{ConsoleURL: "https://console.example.com/"}
	if v := s.smtpConfigView(row, true); v.ConsoleURL != "https://console.example.com" {
		t.Fatalf("库内地址应覆盖环境变量: %+v", v)
	}
}

// TestNormalizeConsoleURL 控制台地址校验：空串合法，必须是 http(s) 绝对地址且无查询/锚点/凭据。
func TestNormalizeConsoleURL(t *testing.T) {
	str := func(v string) *string { return &v }

	if v, err := normalizeConsoleURL("  https://chalk.example.com/  "); err != nil || v != "https://chalk.example.com" {
		t.Fatalf("合法地址应去空白与尾斜杠: %q %v", v, err)
	}
	if v, err := normalizeConsoleURL(""); err != nil || v != "" {
		t.Fatalf("空串应合法（= 不生成链接）: %q %v", v, err)
	}
	for _, bad := range []string{
		"chalk.example.com", "ftp://chalk.example.com",
		"https://chalk.example.com/?x=1", "https://chalk.example.com/#a",
		"https://u:p@chalk.example.com",
	} {
		if err := validateSMTPInput(SMTPConfigInput{ConsoleURL: str(bad)}); err == nil {
			t.Fatalf("非法控制台地址 %q 应报错", bad)
		}
	}
	if err := validateSMTPInput(SMTPConfigInput{ConsoleURL: str("https://chalk.example.com")}); err != nil {
		t.Fatalf("合法控制台地址应通过: %v", err)
	}
	// 仅改控制台地址也是合法入参（不被「至少提供一个字段」拒绝）。
	if err := validateSMTPInput(SMTPConfigInput{ConsoleURL: str("")}); err != nil {
		t.Fatalf("清空控制台地址应通过: %v", err)
	}
}

// TestSMTPViewEnvWithoutRecipients 收件人已按事件解析：环境变量缺兜底列表仍默认启用。
func TestSMTPViewEnvWithoutRecipients(t *testing.T) {
	s := &Service{SMTPDefaults: SMTPEnvDefaults{
		Host: "smtp.env.example", From: "chalk@env.example",
	}}
	if v := s.smtpConfigView(store.SMTPConfigRow{}, false); !v.Enabled {
		t.Fatal("host 与发件人齐全即默认启用（兜底收件人非必需）")
	}
}
