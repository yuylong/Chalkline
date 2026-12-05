package api

// session.go：控制台会话 Cookie 的读写。
// 令牌不交给前端脚本保管：登录/续期经 Set-Cookie 下发 HttpOnly Cookie，
// 浏览器后续请求自动携带；命令行客户端仍可用 Authorization: Bearer。

import (
	"net/http"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/auth"
)

// sessionCookieSecure 决定 Secure 属性：auto（默认）依据直连 TLS 或反向代理的
// X-Forwarded-Proto（deploy/nginx 固定传 https）；always / never 用于特殊部署。
func sessionCookieSecure(r *http.Request, policy string) bool {
	switch policy {
	case "always":
		return true
	case "never":
		return false
	}
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// setSessionCookie 写入 HttpOnly 会话 Cookie；expiry 为零值时写浏览器会话 Cookie。
func setSessionCookie(w http.ResponseWriter, r *http.Request, policy, token string, expiry time.Time) {
	c := &http.Cookie{
		Name: auth.SessionCookieName, Value: token, Path: "/",
		HttpOnly: true, Secure: sessionCookieSecure(r, policy), SameSite: http.SameSiteLaxMode,
	}
	if !expiry.IsZero() {
		c.Expires = expiry
		if maxAge := int(time.Until(expiry).Seconds()); maxAge > 0 {
			c.MaxAge = maxAge
		}
	}
	http.SetCookie(w, c)
}

// clearSessionCookie 让浏览器立即删除会话 Cookie（登出）。
func clearSessionCookie(w http.ResponseWriter, r *http.Request, policy string) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookieName, Value: "", Path: "/",
		HttpOnly: true, Secure: sessionCookieSecure(r, policy), SameSite: http.SameSiteLaxMode,
		MaxAge: -1, Expires: time.Unix(1, 0).UTC(),
	})
}
