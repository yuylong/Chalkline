package notify

// smtp_auth_test.go：SMTP 认证方式（auto / plain / login / cram-md5）与 STARTTLS 组合。
// 桩服务器只声明 AUTH LOGIN（常见 163/QQ/Exchange 行为），验证 auto 会自动改用 LOGIN；
// 也验证显式 login 与 STARTTLS + LOGIN 的完整投递路径。

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

const (
	stubSMTPUser = "chalk-user"
	stubSMTPPass = "secret-pw"
)

// serveSMTPAuthStub 处理一条连接：EHLO 声明 STARTTLS（requireStartTLS 时）与
// mechanisms 里的 AUTH 机制；支持 LOGIN / PLAIN / CRAM-MD5 握手并校验凭据。
// 成功的认证机制追加到 authLog（按行），信体写入 mail。
func serveSMTPAuthStub(l net.Listener, cert *tls.Certificate, mechanisms []string,
	requireStartTLS, legacyAuthEquals bool, mail, authLog *safeBuffer) {
	conn, err := l.Accept()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	r := bufio.NewReader(conn)
	write := func(s string) { _, _ = fmt.Fprint(conn, s+"\r\n") }
	write("220 stub SMTP ready")

	tlsActive := false
	inData := false
	authMode := "" // login / cram
	authStep := 0

	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		if inData {
			if line == ".\r\n" || line == ".\n" {
				inData = false
				write("250 OK: queued")
				continue
			}
			_, _ = mail.Write([]byte(line))
			continue
		}
		if authStep > 0 {
			b, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
			if derr != nil {
				write("501 invalid base64")
				return
			}
			switch authMode {
			case "login":
				if authStep == 1 {
					if string(b) != stubSMTPUser {
						write("535 5.7.8 authentication failed")
						return
					}
					authStep = 2
					write("334 UGFzc3dvcmQ6")
					continue
				}
				if string(b) != stubSMTPPass {
					write("535 5.7.8 authentication failed")
					return
				}
				authStep = 0
				authMode = ""
				_, _ = authLog.Write([]byte("LOGIN\n"))
				write("235 2.7.0 accepted")
			case "cram":
				user, sum, ok := strings.Cut(string(b), " ")
				mac := hmac.New(md5.New, []byte(stubSMTPPass))
				mac.Write([]byte("challenge"))
				want := hex.EncodeToString(mac.Sum(nil))
				if !ok || user != stubSMTPUser || !strings.EqualFold(sum, want) {
					write("535 5.7.8 authentication failed")
					return
				}
				authStep = 0
				authMode = ""
				_, _ = authLog.Write([]byte("CRAM-MD5\n"))
				write("235 2.7.0 accepted")
			}
			continue
		}
		switch {
		case starts(line, "EHLO"), starts(line, "HELO"):
			write("250-stub")
			if requireStartTLS && !tlsActive {
				write("250-STARTTLS")
				write("250 OK")
			} else if legacyAuthEquals && len(mechanisms) > 0 {
				write("250-AUTH=" + strings.Join(mechanisms, " "))
				write("250 OK")
			} else {
				write("250-AUTH " + strings.Join(mechanisms, " "))
				write("250 OK")
			}
		case starts(line, "STARTTLS"):
			if cert == nil {
				write("454 TLS not available")
				continue
			}
			write("220 Ready to start TLS")
			conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*cert}})
			r = bufio.NewReader(conn)
			tlsActive = true
		case starts(line, "AUTH"):
			if requireStartTLS && !tlsActive {
				write("530 5.7.0 Must issue a STARTTLS command first")
				continue
			}
			parts := strings.Fields(strings.TrimSpace(line))
			if len(parts) < 2 {
				write("501 invalid AUTH")
				continue
			}
			mech := strings.ToUpper(parts[1])
			allowed := false
			for _, declared := range mechanisms {
				if strings.EqualFold(declared, mech) {
					allowed = true
					break
				}
			}
			if !allowed {
				write("504 5.7.4 Unrecognized authentication type")
				continue
			}
			switch mech {
			case "LOGIN":
				if len(parts) >= 3 {
					write("504 initial response not supported for LOGIN")
					continue
				}
				authMode = "login"
				authStep = 1
				write("334 VXNlcm5hbWU6")
			case "PLAIN":
				if len(parts) < 3 {
					write("501 missing PLAIN response")
					continue
				}
				b, derr := base64.StdEncoding.DecodeString(parts[2])
				if derr != nil {
					write("501 invalid base64")
					continue
				}
				fields := strings.Split(string(b), "\x00")
				if len(fields) != 3 || fields[1] != stubSMTPUser || fields[2] != stubSMTPPass {
					write("535 5.7.8 authentication failed")
					continue
				}
				_, _ = authLog.Write([]byte("PLAIN\n"))
				write("235 2.7.0 accepted")
			case "CRAM-MD5":
				authMode = "cram"
				authStep = 1
				write("334 " + base64.StdEncoding.EncodeToString([]byte("challenge")))
			default:
				write("504 5.7.4 Unrecognized authentication type")
			}
		case starts(line, "MAIL FROM"):
			write("250 OK")
		case starts(line, "RCPT TO"):
			write("250 OK")
		case starts(line, "DATA"):
			inData = true
			write("354 End data with <CR><LF>.<CR><LF>")
		case starts(line, "QUIT"):
			write("221 Bye")
			return
		default:
			write("250 OK")
		}
	}
}

func startAuthStub(t *testing.T, cert *tls.Certificate, mechanisms []string, requireStartTLS bool) (
	port int, mail, authLog *safeBuffer) {
	return startAuthStubWithMode(t, cert, mechanisms, requireStartTLS, false)
}

func startAuthStubWithMode(t *testing.T, cert *tls.Certificate, mechanisms []string,
	requireStartTLS, legacyAuthEquals bool) (port int, mail, authLog *safeBuffer) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("起桩失败: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	mail, authLog = &safeBuffer{}, &safeBuffer{}
	go serveSMTPAuthStub(l, cert, mechanisms, requireStartTLS, legacyAuthEquals, mail, authLog) //nolint:errcheck // 测试桩
	return l.Addr().(*net.TCPAddr).Port, mail, authLog
}

func sendViaAuthStub(t *testing.T, cfg SMTPRuntime) error {
	t.Helper()
	m := &SMTP{To: []string{"pm@example.com"}, Timeout: 2 * time.Second,
		Resolve: func(context.Context) (SMTPRuntime, bool) { return cfg, true }}
	return m.Send(context.Background(), ev(51, 0))
}

// TestSMTPAuthAutoSelectsLogin 服务器只声明 AUTH LOGIN：auto 应自动改用 LOGIN 并认证成功。
func TestSMTPAuthAutoSelectsLogin(t *testing.T) {
	port, mail, authLog := startAuthStub(t, nil, []string{"LOGIN"}, false)
	err := sendViaAuthStub(t, SMTPRuntime{
		Enabled: true, Host: "127.0.0.1", Port: port, From: "chalk@example.com",
		Username: stubSMTPUser, Password: stubSMTPPass, AuthMethod: "auto",
	})
	if err != nil {
		t.Fatalf("auto 认证应改用 LOGIN 并成功: %v", err)
	}
	if got := authLog.String(); got != "LOGIN\n" {
		t.Fatalf("应使用 LOGIN 认证，实际 %q", got)
	}
	if !strings.Contains(mail.String(), "From: chalk@example.com") {
		t.Fatalf("邮件应完整落盘: %q", mail.String())
	}
}

// TestSMTPAuthExplicitLogin 显式指定 login。
func TestSMTPAuthExplicitLogin(t *testing.T) {
	port, _, authLog := startAuthStub(t, nil, []string{"LOGIN"}, false)
	err := sendViaAuthStub(t, SMTPRuntime{
		Enabled: true, Host: "127.0.0.1", Port: port, From: "chalk@example.com",
		Username: stubSMTPUser, Password: stubSMTPPass, AuthMethod: "login",
	})
	if err != nil {
		t.Fatalf("显式 LOGIN 应成功: %v", err)
	}
	if got := authLog.String(); got != "LOGIN\n" {
		t.Fatalf("应使用 LOGIN 认证，实际 %q", got)
	}
}

// TestSMTPAuthStartTLSLogin 复现用户场景：STARTTLS + 简单密码（服务器仅支持 LOGIN）。
func TestSMTPAuthStartTLSLogin(t *testing.T) {
	cert := selfSignedCert(t)
	port, mail, authLog := startAuthStub(t, &cert, []string{"LOGIN"}, true)
	err := sendViaAuthStub(t, SMTPRuntime{
		Enabled: true, Host: "127.0.0.1", Port: port, From: "chalk@example.com",
		Username: stubSMTPUser, Password: stubSMTPPass,
		TLSMode: "starttls", TLSSkipVerify: true, AuthMethod: "auto",
	})
	if err != nil {
		t.Fatalf("STARTTLS + LOGIN 应成功: %v", err)
	}
	if got := authLog.String(); got != "LOGIN\n" {
		t.Fatalf("STARTTLS 后应使用 LOGIN 认证，实际 %q", got)
	}
	if !strings.Contains(mail.String(), "From: chalk@example.com") {
		t.Fatalf("邮件应完整落盘: %q", mail.String())
	}
}

// TestSMTPAuthAutoPlainPreferred 服务器同时声明 LOGIN PLAIN 时 auto 优先 PLAIN（兼容既有行为）。
func TestSMTPAuthAutoPlainPreferred(t *testing.T) {
	port, _, authLog := startAuthStub(t, nil, []string{"LOGIN", "PLAIN"}, false)
	err := sendViaAuthStub(t, SMTPRuntime{
		Enabled: true, Host: "127.0.0.1", Port: port, From: "chalk@example.com",
		Username: stubSMTPUser, Password: stubSMTPPass, AuthMethod: "auto",
	})
	if err != nil {
		t.Fatalf("auto 应优先 PLAIN 并成功: %v", err)
	}
	if got := authLog.String(); got != "PLAIN\n" {
		t.Fatalf("应使用 PLAIN 认证，实际 %q", got)
	}
}

// TestSMTPAuthAutoCRAMMD5 服务器只声明 CRAM-MD5 时 auto 使用质询响应认证。
func TestSMTPAuthAutoCRAMMD5(t *testing.T) {
	port, _, authLog := startAuthStub(t, nil, []string{"CRAM-MD5"}, false)
	err := sendViaAuthStub(t, SMTPRuntime{
		Enabled: true, Host: "127.0.0.1", Port: port, From: "chalk@example.com",
		Username: stubSMTPUser, Password: stubSMTPPass, AuthMethod: "auto",
	})
	if err != nil {
		t.Fatalf("auto 应使用 CRAM-MD5 并成功: %v", err)
	}
	if got := authLog.String(); got != "CRAM-MD5\n" {
		t.Fatalf("应使用 CRAM-MD5 认证，实际 %q", got)
	}
}

// TestSMTPAuthLegacyEqualsSyntax 旧式 `AUTH=LOGIN` 扩展声明也能被 auto 识别。
func TestSMTPAuthLegacyEqualsSyntax(t *testing.T) {
	port, _, authLog := startAuthStubWithMode(t, nil, []string{"LOGIN"}, false, true)
	err := sendViaAuthStub(t, SMTPRuntime{
		Enabled: true, Host: "127.0.0.1", Port: port, From: "chalk@example.com",
		Username: stubSMTPUser, Password: stubSMTPPass, AuthMethod: "auto",
	})
	if err != nil {
		t.Fatalf("AUTH=LOGIN 声明应触发 LOGIN 认证: %v", err)
	}
	if got := authLog.String(); got != "LOGIN\n" {
		t.Fatalf("应使用 LOGIN 认证，实际 %q", got)
	}
}

// TestSMTPAuthExplicitPlainRejectedByLoginOnly 服务器只支持 LOGIN 时显式 PLAIN 应报错
// 且错误信息带出机制与服务器声明，提示可切换认证方式。
func TestSMTPAuthExplicitPlainRejectedByLoginOnly(t *testing.T) {
	port, _, _ := startAuthStub(t, nil, []string{"LOGIN"}, false)
	err := sendViaAuthStub(t, SMTPRuntime{
		Enabled: true, Host: "127.0.0.1", Port: port, From: "chalk@example.com",
		Username: stubSMTPUser, Password: stubSMTPPass, AuthMethod: "plain",
	})
	if err == nil {
		t.Fatal("仅支持 LOGIN 的服务器上显式 PLAIN 应失败")
	}
	if !strings.Contains(err.Error(), "机制 PLAIN") || !strings.Contains(err.Error(), "LOGIN") {
		t.Fatalf("错误信息应带出机制与服务器声明: %v", err)
	}
}
