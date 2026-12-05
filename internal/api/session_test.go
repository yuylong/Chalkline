package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// 会话 Cookie 的 Secure 策略：auto 依据直连 TLS / 反代 X-Forwarded-Proto，
// always / never 可强制覆盖。
func TestSessionCookieSecurePolicy(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if sessionCookieSecure(r, "auto") {
		t.Error("直连 http 不应加 Secure")
	}
	r.Header.Set("X-Forwarded-Proto", "HTTPS")
	if !sessionCookieSecure(r, "auto") {
		t.Error("反代 https 应加 Secure")
	}
	if sessionCookieSecure(r, "never") {
		t.Error("never 应关闭 Secure")
	}
	if !sessionCookieSecure(r, "always") {
		t.Error("always 应开启 Secure")
	}
}
