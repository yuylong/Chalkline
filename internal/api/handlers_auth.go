package api

// handlers_auth.go：登录、PAT、用户管理端点（docs/modules/identity.md REST 表）。

import (
	"net/http"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/domain/identity"
)

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	result, err := h.svc().Login(r.Context(), req.Username, req.Password)
	if err != nil {
		writeAppError(w, err)
		return
	}
	setSessionCookie(w, r, h.deps.SessionCookieSecure, result.Token, result.ExpiresAt)
	writeJSON(w, http.StatusOK, result)
}

func (h *handlers) refreshSession(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	result, err := h.svc().RefreshSession(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	setSessionCookie(w, r, h.deps.SessionCookieSecure, result.Token, result.ExpiresAt)
	writeJSON(w, http.StatusOK, result)
}

// logout 清除会话 Cookie（身份已由鉴权中间件校验，避免跨站登出）。
func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	clearSessionCookie(w, r, h.deps.SessionCookieSecure)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (h *handlers) me(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().Whoami(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type updateProfileReq struct {
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
}

func (h *handlers) updateProfile(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updateProfileReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().UpdateProfile(r.Context(), actor, app.UpdateProfileInput{
		DisplayName: req.DisplayName, Email: req.Email,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type changePasswordReq struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

func (h *handlers) changeOwnPassword(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req changePasswordReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().ChangeOwnPassword(r.Context(), actor, req.CurrentPassword, req.NewPassword); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type createPATReq struct {
	Name    string `json:"name"`
	TTLDays int    `json:"ttlDays"`
}

func (h *handlers) createPAT(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req createPATReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	created, err := h.svc().CreatePAT(r.Context(), actor, req.Name, req.TTLDays)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *handlers) listPATs(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	pats, err := h.svc().ListPATs(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": pats})
}

func (h *handlers) revokePAT(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().RevokePAT(r.Context(), actor, pathParam(r, "id")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

type createUserReq struct {
	Username    string   `json:"username"`
	DisplayName string   `json:"displayName"`
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	Roles       []string `json:"roles"`
	// AuthSource：local（默认）/ ldap / both；ldap 可不设初始密码。
	AuthSource string `json:"authSource"`
	// Locale / Timezone：个人界面语言与 IANA 时区（空 = 默认中文 / 跟随系统默认时区）。
	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
}

func (h *handlers) createUser(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req createUserReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	roles, err := parseRoles(req.Roles)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().CreateUser(r.Context(), actor, app.CreateUserInput{
		Username: req.Username, DisplayName: req.DisplayName, Email: req.Email,
		Password: req.Password, Roles: roles, AuthSource: identity.AuthSource(req.AuthSource),
		Locale: req.Locale, Timezone: req.Timezone,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (h *handlers) listUsers(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	users, err := h.svc().ListUsers(r.Context(), actor)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": users})
}

func (h *handlers) getUser(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view, err := h.svc().GetUser(r.Context(), actor, pathParam(r, "id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type updateUserReq struct {
	DisplayName string   `json:"displayName"`
	Email       string   `json:"email"`
	Roles       []string `json:"roles"`
	Status      string   `json:"status"`
	// AuthSource：local / ldap / both；空串按 local 处理。
	AuthSource string `json:"authSource"`
	// Locale / Timezone：nil 表示不修改；Timezone 空串 = 恢复跟随系统默认时区。
	Locale   *string `json:"locale"`
	Timezone *string `json:"timezone"`
}

func (h *handlers) updateUser(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req updateUserReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	roles, err := parseRoles(req.Roles)
	if err != nil {
		writeAppError(w, err)
		return
	}
	status := identity.UserStatus(req.Status)
	if !status.Valid() {
		writeAppError(w, app.Invalid("状态 %q 非法", req.Status))
		return
	}
	view, err := h.svc().UpdateUser(r.Context(), actor, pathParam(r, "id"), app.UpdateUserInput{
		DisplayName: req.DisplayName, Email: req.Email, Roles: roles, Status: status,
		AuthSource: identity.AuthSource(req.AuthSource), Locale: req.Locale, Timezone: req.Timezone,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type setPasswordReq struct {
	Password string `json:"password"`
}

func (h *handlers) setUserPassword(w http.ResponseWriter, r *http.Request) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var req setPasswordReq
	if err := decode(r, &req); err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().SetPassword(r.Context(), actor, pathParam(r, "id"), req.Password); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
