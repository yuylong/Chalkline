package api

// router_test.go：路由与协议层测试——统一包络、鉴权链、登录端点。
// fakeAPI 嵌入 app.API 接口：未覆盖的方法调用会 panic，测试因此只走覆盖过的路径。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/auth"
	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/platform"
)

type fakeAPI struct {
	app.API
	loginFn      func(ctx context.Context, username, password string) (app.LoginResult, error)
	refreshFn    func(ctx context.Context, actor app.Actor) (app.SessionRefresh, error)
	currentFn    func(ctx context.Context, actor app.Actor) (app.CurrentIterationView, error)
	setCurFn     func(ctx context.Context, actor app.Actor, iterationID string) (app.IterationDetail, error)
	updateIterFn func(ctx context.Context, actor app.Actor, id string, in app.IterationUpdateInput) (app.IterationView, error)
	clearFn      func(ctx context.Context, actor app.Actor) error
	delTaskFn    func(ctx context.Context, actor app.Actor, id string) error
	createUserFn func(ctx context.Context, actor app.Actor, in app.CreateUserInput) (app.UserView, error)
	updateUserFn func(ctx context.Context, actor app.Actor, id string, in app.UpdateUserInput) (app.UserView, error)
	updateProfFn func(ctx context.Context, actor app.Actor, in app.UpdateProfileInput) (app.UserView, error)
	changePwdFn  func(ctx context.Context, actor app.Actor, current, next string) error
	prefsFn      func(ctx context.Context, actor app.Actor) (app.UserPreferencesView, error)
	setPrefsFn   func(ctx context.Context, actor app.Actor, in app.UserPreferencesInput) (app.UserPreferencesView, error)
	attachFn     func(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID string, in app.ArtifactInput) (app.NodeOpResult, error)
	updateArtFn  func(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, artifactID string, in app.ArtifactInput) (app.NodeOpResult, error)
	copyArtFn    func(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, artifactID string) (app.NodeOpResult, error)
	createKindFn func(ctx context.Context, actor app.Actor, in app.ArtifactKindInput) (app.ArtifactKindView, error)
}

func (f fakeAPI) Login(ctx context.Context, username, password string) (app.LoginResult, error) {
	return f.loginFn(ctx, username, password)
}

func (f fakeAPI) RefreshSession(ctx context.Context, actor app.Actor) (app.SessionRefresh, error) {
	return f.refreshFn(ctx, actor)
}

func (f fakeAPI) GetCurrentIteration(ctx context.Context, actor app.Actor) (app.CurrentIterationView, error) {
	return f.currentFn(ctx, actor)
}

func (f fakeAPI) SetCurrentIteration(ctx context.Context, actor app.Actor, iterationID string) (app.IterationDetail, error) {
	return f.setCurFn(ctx, actor, iterationID)
}

func (f fakeAPI) UpdateIteration(ctx context.Context, actor app.Actor, id string, in app.IterationUpdateInput) (app.IterationView, error) {
	return f.updateIterFn(ctx, actor, id, in)
}

func (f fakeAPI) ClearCurrentIteration(ctx context.Context, actor app.Actor) error {
	return f.clearFn(ctx, actor)
}

func (f fakeAPI) DeleteTask(ctx context.Context, actor app.Actor, id string) error {
	return f.delTaskFn(ctx, actor, id)
}

func (f fakeAPI) CreateUser(ctx context.Context, actor app.Actor, in app.CreateUserInput) (app.UserView, error) {
	return f.createUserFn(ctx, actor, in)
}

func (f fakeAPI) UpdateUser(ctx context.Context, actor app.Actor, id string, in app.UpdateUserInput) (app.UserView, error) {
	return f.updateUserFn(ctx, actor, id, in)
}

func (f fakeAPI) UpdateProfile(ctx context.Context, actor app.Actor, in app.UpdateProfileInput) (app.UserView, error) {
	return f.updateProfFn(ctx, actor, in)
}

func (f fakeAPI) ChangeOwnPassword(ctx context.Context, actor app.Actor, current, next string) error {
	return f.changePwdFn(ctx, actor, current, next)
}

func (f fakeAPI) GetUserPreferences(ctx context.Context, actor app.Actor) (app.UserPreferencesView, error) {
	return f.prefsFn(ctx, actor)
}

func (f fakeAPI) UpdateUserPreferences(ctx context.Context, actor app.Actor, in app.UserPreferencesInput) (app.UserPreferencesView, error) {
	return f.setPrefsFn(ctx, actor, in)
}

func (f fakeAPI) AttachArtifact(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID string, in app.ArtifactInput) (app.NodeOpResult, error) {
	return f.attachFn(ctx, actor, wtype, workItemID, nodeID, in)
}

func (f fakeAPI) UpdateArtifact(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, artifactID string, in app.ArtifactInput) (app.NodeOpResult, error) {
	return f.updateArtFn(ctx, actor, wtype, workItemID, artifactID, in)
}

func (f fakeAPI) CopyArtifact(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, artifactID string) (app.NodeOpResult, error) {
	return f.copyArtFn(ctx, actor, wtype, workItemID, artifactID)
}

func (f fakeAPI) CreateArtifactKind(ctx context.Context, actor app.Actor, in app.ArtifactKindInput) (app.ArtifactKindView, error) {
	return f.createKindFn(ctx, actor, in)
}

func testDeps(loginFn func(context.Context, string, string) (app.LoginResult, error)) Deps {
	logger := platform.NewLogger("error")
	return Deps{
		Logger:  logger,
		Version: "test",
		Svc:     func() app.API { return fakeAPI{loginFn: loginFn} },
		AuthREST: func(next http.Handler) http.Handler {
			// 直通注入固定身份：鉴权链本身由 internal/auth 测试覆盖。
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
					app.Actor{UserID: "usr_1", Username: "t", Roles: identity.Roles{identity.RoleAdmin}, IsAdmin: true})))
			})
		},
		AuthMCP: func(next http.Handler) http.Handler { return next },
		Ready:   func() bool { return true },
		Ping:    func(*http.Request) error { return nil },
	}
}

func TestHealthzAlwaysOK(t *testing.T) {
	d := testDeps(nil)
	d.Ready = func() bool { return false } // healthz 不依赖数据库
	rec := httptest.NewRecorder()
	NewRouter(d).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz 应恒 200，实际 %d", rec.Code)
	}
}

func TestReadyzThreeStates(t *testing.T) {
	ready := true
	pingOK := true
	d := testDeps(nil)
	d.Ready = func() bool { return ready }
	d.Ping = func(*http.Request) error {
		if !pingOK {
			return context.Canceled
		}
		return nil
	}
	r := NewRouter(d)

	get := func() int {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return rec.Code
	}
	if get() != http.StatusOK {
		t.Fatalf("就绪应 200")
	}
	ready = false
	if get() != http.StatusServiceUnavailable {
		t.Fatalf("未就绪应 503")
	}
	ready, pingOK = true, false
	if get() != http.StatusServiceUnavailable {
		t.Fatalf("数据库失联应 503")
	}
}

func TestInfo(t *testing.T) {
	rec := httptest.NewRecorder()
	NewRouter(testDeps(nil)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/info", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("info 应 200，实际 %d", rec.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["milestone"] != "M3" {
		t.Fatalf("milestone 应为 M3，实际 %v", body["milestone"])
	}
}

func TestNotFoundAndMethodNotAllowed(t *testing.T) {
	r := NewRouter(testDeps(nil))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/nope", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"NOT_FOUND"`) {
		t.Fatalf("404 应统一包络，实际 %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/info", nil))
	if rec.Code != http.StatusMethodNotAllowed || !strings.Contains(rec.Body.String(), `"INVALID_METHOD"`) {
		t.Fatalf("405 应统一包络，实际 %d %s", rec.Code, rec.Body.String())
	}
}

func TestLoginSuccessAndFailure(t *testing.T) {
	d := testDeps(func(_ context.Context, username, password string) (app.LoginResult, error) {
		if username == "alice" && password == "pw" {
			return app.LoginResult{Token: "jwt-xxx", User: app.UserView{ID: "usr_1", Username: "alice"}}, nil
		}
		return app.LoginResult{}, app.Unauthorized("用户名或密码错误")
	})
	r := NewRouter(d)

	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := post(`{"username":"alice","password":"pw"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "jwt-xxx") {
		t.Fatalf("登录成功应返回 token，实际 %d %s", rec.Code, rec.Body.String())
	}
	// 控制台会话走 HttpOnly Cookie（与响应体 token 并存，供脚本客户端使用）
	if cookie := rec.Header().Get("Set-Cookie"); !strings.Contains(cookie, auth.SessionCookieName+"=jwt-xxx") ||
		!strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "SameSite=Lax") {
		t.Fatalf("登录应写入 HttpOnly 会话 Cookie，实际 %q", cookie)
	}

	rec = post(`{"username":"alice","password":"bad"}`)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"UNAUTHORIZED"`) {
		t.Fatalf("登录失败应 401 包络，实际 %d %s", rec.Code, rec.Body.String())
	}

	rec = post(`{bad-json`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"INVALID_PARAMETER"`) {
		t.Fatalf("非法请求体应 422，实际 %d %s", rec.Code, rec.Body.String())
	}
}

// TestSessionCookieLifecycleEndpoints 验证续期只写 Cookie（令牌不回显）、登出清除 Cookie。
func TestSessionCookieLifecycleEndpoints(t *testing.T) {
	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{refreshFn: func(context.Context, app.Actor) (app.SessionRefresh, error) {
			return app.SessionRefresh{Token: "jwt-renewed", ExpiresAt: time.Now().Add(time.Hour)}, nil
		}}
	}
	r := NewRouter(d)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("续期应 200，实际 %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "jwt-renewed") {
		t.Fatalf("续期令牌不应出现在响应体，实际 %s", rec.Body.String())
	}
	if cookie := rec.Header().Get("Set-Cookie"); !strings.Contains(cookie, auth.SessionCookieName+"=jwt-renewed") {
		t.Fatalf("续期应写入会话 Cookie，实际 %q", cookie)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "jwt-renewed"})
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("登出应 200，实际 %d %s", rec.Code, rec.Body.String())
	}
	if cookie := rec.Header().Get("Set-Cookie"); !strings.Contains(cookie, "Max-Age=0") {
		t.Fatalf("登出应清除会话 Cookie，实际 %q", cookie)
	}
}

// TestUpdateUserProfile 验证 PATCH /users/{id} 透传显示名与邮箱，非法状态在协议层拦截。
func TestUpdateUserProfile(t *testing.T) {
	var got app.UpdateUserInput
	var gotID string
	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{updateUserFn: func(_ context.Context, _ app.Actor, id string, in app.UpdateUserInput) (app.UserView, error) {
			gotID, got = id, in
			return app.UserView{ID: id, Username: "alice", DisplayName: in.DisplayName, Email: in.Email}, nil
		}}
	}
	r := NewRouter(d)

	patch := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/usr_1", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := patch(`{"displayName":"张三","email":"zhang@example.com","roles":["dev"],"status":"active","locale":"en-US","timezone":"Asia/Tokyo"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("更新成员应 200，实际 %d %s", rec.Code, rec.Body.String())
	}
	if gotID != "usr_1" || got.DisplayName != "张三" || got.Email != "zhang@example.com" ||
		len(got.Roles) != 1 || got.Roles[0] != identity.RoleDev || got.Status != identity.UserActive {
		t.Fatalf("显示名/邮箱未正确透传，实际 id=%s in=%+v", gotID, got)
	}
	if got.Locale == nil || *got.Locale != app.LocaleEnUS {
		t.Fatalf("locale 应透传 en-US，实际 %+v", got.Locale)
	}
	if got.Timezone == nil || *got.Timezone != "Asia/Tokyo" {
		t.Fatalf("timezone 应透传 Asia/Tokyo，实际 %+v", got.Timezone)
	}
	if !strings.Contains(rec.Body.String(), `"displayName":"张三"`) {
		t.Fatalf("响应应含更新后的显示名，实际 %s", rec.Body.String())
	}

	// 未传 locale / timezone 时不修改（指针保持 nil，服务端保留现值）。
	rec = patch(`{"displayName":"张三","email":"zhang@example.com","roles":["dev"],"status":"active"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("更新成员应 200，实际 %d %s", rec.Code, rec.Body.String())
	}
	if got.Locale != nil || got.Timezone != nil {
		t.Fatalf("未传入 locale/timezone 应保持 nil，实际 locale=%v timezone=%v", got.Locale, got.Timezone)
	}

	rec = patch(`{"displayName":"张三","email":"zhang@example.com","roles":["dev"],"status":"bogus"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"INVALID_PARAMETER"`) {
		t.Fatalf("非法状态应 422，实际 %d %s", rec.Code, rec.Body.String())
	}
}

// TestCreateUserEndpoint 验证 POST /users 透传语言与时区偏好（新建成员表单可设两项）。
func TestCreateUserEndpoint(t *testing.T) {
	var got app.CreateUserInput
	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{createUserFn: func(_ context.Context, _ app.Actor, in app.CreateUserInput) (app.UserView, error) {
			got = in
			return app.UserView{ID: "usr_2", Username: in.Username, Locale: in.Locale, Timezone: in.Timezone}, nil
		}}
	}
	r := NewRouter(d)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(
		`{"username":"bob","displayName":"Bob","email":"bob@example.com","password":"secret123","roles":["dev"],"locale":"en-US","timezone":"Asia/Tokyo"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("新建成员应 201，实际 %d %s", rec.Code, rec.Body.String())
	}
	if got.Locale != app.LocaleEnUS || got.Timezone != "Asia/Tokyo" {
		t.Fatalf("locale/timezone 应透传，实际 %+v", got)
	}
	if !strings.Contains(rec.Body.String(), `"timezone":"Asia/Tokyo"`) {
		t.Fatalf("响应应含成员时区，实际 %s", rec.Body.String())
	}
}

// TestSelfServiceIdentityEndpoints 验证本人维护属性与改密端点：actor 由鉴权链注入，
// 属性透传显示名/邮箱，改密透传当前/新密码。
func TestSelfServiceIdentityEndpoints(t *testing.T) {
	var gotActor app.Actor
	var profile app.UpdateProfileInput
	var current, next string
	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{
			updateProfFn: func(_ context.Context, actor app.Actor, in app.UpdateProfileInput) (app.UserView, error) {
				gotActor, profile = actor, in
				return app.UserView{ID: actor.UserID, Username: "t", DisplayName: in.DisplayName, Email: in.Email}, nil
			},
			changePwdFn: func(_ context.Context, actor app.Actor, cur, nw string) error {
				gotActor, current, next = actor, cur, nw
				return nil
			},
		}
	}
	r := NewRouter(d)

	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := call(http.MethodPatch, "/api/v1/auth/me", `{"displayName":"张三","email":"zhang@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("更新个人属性应 200，实际 %d %s", rec.Code, rec.Body.String())
	}
	if gotActor.UserID != "usr_1" || profile.DisplayName != "张三" || profile.Email != "zhang@example.com" {
		t.Fatalf("个人属性未正确透传，实际 actor=%+v in=%+v", gotActor, profile)
	}

	rec = call(http.MethodPost, "/api/v1/auth/me/password", `{"currentPassword":"old-pw","newPassword":"new-pw-123"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("修改密码应 200，实际 %d %s", rec.Code, rec.Body.String())
	}
	if current != "old-pw" || next != "new-pw-123" {
		t.Fatalf("改密参数未正确透传，实际 current=%q next=%q", current, next)
	}

	rec = call(http.MethodPost, "/api/v1/auth/me/password", `{bad-json`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"INVALID_PARAMETER"`) {
		t.Fatalf("非法请求体应 422，实际 %d %s", rec.Code, rec.Body.String())
	}
}

func TestRequestIDPassthrough(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-ID", "rid-42")
	NewRouter(testDeps(nil)).ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-ID") != "rid-42" {
		t.Fatalf("X-Request-ID 应透传")
	}
}

// TestRealAuthChain 用真实 auth 中间件验证 REST 入口的鉴权拒绝。
func TestRealAuthChain(t *testing.T) {
	jwt := auth.NewJWTManager("test-secret")
	mw := &auth.Middleware{JWT: jwt, Users: fakeIdentityProvider{}}
	d := testDeps(nil)
	d.AuthREST = mw.AuthenticateREST
	r := NewRouter(d)

	// 无凭证 → 401
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("无凭证应 401，实际 %d", rec.Code)
	}

	// 带合法 JWT（fake 用户 active）→ 到达 handler（fake admin 亦无妨）
	token, err := jwt.Issue("usr_1", "t", []string{"admin"}, time.Hour)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("合法 JWT 不应 401")
	}
}

// TestUpdateIterationEndpoint 验证 PATCH /iterations/{id}：字段与日期透传、日期格式非法 422 且不调用用例。
func TestUpdateIterationEndpoint(t *testing.T) {
	var gotID string
	var got app.IterationUpdateInput
	calls := 0
	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{
			updateIterFn: func(_ context.Context, _ app.Actor, id string, in app.IterationUpdateInput) (app.IterationView, error) {
				calls++
				gotID, got = id, in
				return app.IterationView{ID: id, Number: "CHK-IT1", Name: *in.Name}, nil
			},
		}
	}
	r := NewRouter(d)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/iterations/itr_1", bytes.NewBufferString(
		`{"name":"新名称","goal":"新目标","startsOn":"2026-10-01","endsOn":"2026-11-01"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "新名称") {
		t.Fatalf("改迭代基本信息应返回 200 与新名称，实际 %d %s", rec.Code, rec.Body.String())
	}
	if gotID != "itr_1" || got.Name == nil || *got.Name != "新名称" || got.Goal == nil || *got.Goal != "新目标" {
		t.Fatalf("名称/目标未正确透传: id=%s in=%+v", gotID, got)
	}
	if got.StartsOn == nil || got.StartsOn.Format("2006-01-02") != "2026-10-01" ||
		got.EndsOn == nil || got.EndsOn.Format("2006-01-02") != "2026-11-01" {
		t.Fatalf("日期未正确解析透传: %+v", got)
	}

	// 日期格式非法：422，且不进入用例。
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/iterations/itr_1",
		bytes.NewBufferString(`{"startsOn":"2026/10/01"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "INVALID_PARAMETER") {
		t.Fatalf("非法日期应 422 INVALID_PARAMETER，实际 %d %s", rec.Code, rec.Body.String())
	}
	if calls != 1 {
		t.Fatalf("非法日期不应调用用例，实际调用 %d 次", calls)
	}
}

// TestCurrentIterationEndpoints 验证首页「当前迭代」端点：未设置为 null、设置后返回详情、DELETE 幂等。
func TestCurrentIterationEndpoints(t *testing.T) {
	current := app.CurrentIterationView{}
	detail := app.IterationDetail{IterationView: app.IterationView{ID: "itr_1", Number: "CHK-IT1", Name: "迭代一"}}
	cleared := 0

	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{
			currentFn: func(context.Context, app.Actor) (app.CurrentIterationView, error) { return current, nil },
			setCurFn: func(_ context.Context, _ app.Actor, id string) (app.IterationDetail, error) {
				if id != "itr_1" {
					return app.IterationDetail{}, app.Invalid("iterationId 非法")
				}
				current = app.CurrentIterationView{Iteration: &detail}
				return detail, nil
			},
			clearFn: func(context.Context, app.Actor) error {
				current = app.CurrentIterationView{}
				cleared++
				return nil
			},
		}
	}
	r := NewRouter(d)

	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, path, nil)
		} else {
			req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")
		}
		r.ServeHTTP(rec, req)
		return rec
	}

	// 未设置：iteration 为 null
	rec := call(http.MethodGet, "/api/v1/current-iteration", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"iteration":null`) {
		t.Fatalf("未设置应返回 null，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 设置：PUT 返回迭代详情
	rec = call(http.MethodPut, "/api/v1/current-iteration", `{"iterationId":"itr_1"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "CHK-IT1") {
		t.Fatalf("设置当前迭代应返回详情，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 已设置：GET 返回该迭代
	rec = call(http.MethodGet, "/api/v1/current-iteration", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "itr_1") {
		t.Fatalf("已设置应返回迭代，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 取消：DELETE 幂等成功
	rec = call(http.MethodDelete, "/api/v1/current-iteration", "")
	if rec.Code != http.StatusOK || cleared != 1 {
		t.Fatalf("取消当前迭代应成功，实际 %d", rec.Code)
	}
}

// TestPreferencesEndpoints 验证个人界面偏好端点：未保存读默认值（阶段/节点卡片、任务/子任务列表）、PATCH 只改传入字段。
func TestPreferencesEndpoints(t *testing.T) {
	prefs := app.UserPreferencesView{
		Locale:             app.LocaleZhCN,
		Timezone:           "",
		IterationNodeView:  app.DisplayCard,
		IterationTaskView:  app.DisplayList,
		TaskNodeView:       app.DisplayCard,
		TaskSubtaskView:    app.DisplayList,
		RecentProductIDs:   []string{},
		RecentIterationIDs: []string{},
	}
	var lastInput app.UserPreferencesInput

	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{
			prefsFn: func(context.Context, app.Actor) (app.UserPreferencesView, error) { return prefs, nil },
			setPrefsFn: func(_ context.Context, _ app.Actor, in app.UserPreferencesInput) (app.UserPreferencesView, error) {
				lastInput = in
				if in.Locale != nil {
					prefs.Locale = *in.Locale
				}
				if in.Timezone != nil {
					prefs.Timezone = *in.Timezone
				}
				if in.IterationNodeView != nil {
					prefs.IterationNodeView = *in.IterationNodeView
				}
				if in.IterationTaskView != nil {
					prefs.IterationTaskView = *in.IterationTaskView
				}
				if in.TaskNodeView != nil {
					prefs.TaskNodeView = *in.TaskNodeView
				}
				if in.TaskSubtaskView != nil {
					prefs.TaskSubtaskView = *in.TaskSubtaskView
				}
				if in.RecentProductIDs != nil {
					prefs.RecentProductIDs = *in.RecentProductIDs
				}
				if in.RecentIterationIDs != nil {
					prefs.RecentIterationIDs = *in.RecentIterationIDs
				}
				if in.EmailEventTypes != nil {
					prefs.EmailEventTypes = *in.EmailEventTypes
				}
				return prefs, nil
			},
		}
	}
	r := NewRouter(d)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := call(http.MethodGet, "/api/v1/preferences", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"locale":"zh-CN"`) ||
		!strings.Contains(rec.Body.String(), `"timezone":""`) ||
		!strings.Contains(rec.Body.String(), `"iterationNodeView":"card"`) ||
		!strings.Contains(rec.Body.String(), `"taskSubtaskView":"list"`) {
		t.Fatalf("默认偏好应为中文 + 未设置时区 + 卡片节点 + 列表任务/子任务，实际 %d %s", rec.Code, rec.Body.String())
	}

	rec = call(http.MethodPatch, "/api/v1/preferences", `{"locale":"en-US","timezone":"Asia/Tokyo","iterationNodeView":"list","taskNodeView":"list"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"locale":"en-US"`) ||
		!strings.Contains(rec.Body.String(), `"timezone":"Asia/Tokyo"`) ||
		!strings.Contains(rec.Body.String(), `"iterationNodeView":"list"`) ||
		!strings.Contains(rec.Body.String(), `"taskNodeView":"list"`) {
		t.Fatalf("PATCH 应返回更新后的偏好，实际 %d %s", rec.Code, rec.Body.String())
	}
	if lastInput.Locale == nil || *lastInput.Locale != app.LocaleEnUS {
		t.Fatalf("locale 应透传 en-US")
	}
	if lastInput.Timezone == nil || *lastInput.Timezone != "Asia/Tokyo" {
		t.Fatalf("timezone 应透传 Asia/Tokyo")
	}
	if lastInput.IterationTaskView != nil {
		t.Fatalf("未传入的字段应保持 nil，实际 %v", *lastInput.IterationTaskView)
	}
	if lastInput.TaskSubtaskView != nil {
		t.Fatalf("未传入的字段应保持 nil，实际 %v", *lastInput.TaskSubtaskView)
	}
	if lastInput.IterationNodeView == nil || *lastInput.IterationNodeView != app.DisplayList {
		t.Fatalf("iterationNodeView 应透传 list")
	}
	if lastInput.TaskNodeView == nil || *lastInput.TaskNodeView != app.DisplayList {
		t.Fatalf("taskNodeView 应透传 list")
	}

	rec = call(http.MethodPatch, "/api/v1/preferences", `{"timezone":""}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"timezone":""`) {
		t.Fatalf("PATCH 空串应恢复跟随系统默认时区，实际 %d %s", rec.Code, rec.Body.String())
	}
	if lastInput.Timezone == nil || *lastInput.Timezone != "" {
		t.Fatalf("timezone:'' 应透传为空串")
	}

	rec = call(http.MethodPatch, "/api/v1/preferences", `{"recentProductIds":["prd_1","prd_2"],"recentIterationIds":["itr_1"]}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"recentProductIds":["prd_1","prd_2"]`) ||
		!strings.Contains(rec.Body.String(), `"recentIterationIds":["itr_1"]`) {
		t.Fatalf("PATCH 应返回最近查看列表，实际 %d %s", rec.Code, rec.Body.String())
	}
	if lastInput.RecentProductIDs == nil || len(*lastInput.RecentProductIDs) != 2 {
		t.Fatalf("recentProductIds 应透传")
	}
	if lastInput.RecentIterationIDs == nil || (*lastInput.RecentIterationIDs)[0] != "itr_1" {
		t.Fatalf("recentIterationIds 应透传")
	}

	// 邮件通知类型：数组 = 显式白名单；null = 恢复默认（接收全部）；未传字段保持 nil。
	rec = call(http.MethodPatch, "/api/v1/preferences", `{"emailEventTypes":["node.started","artifact.added"]}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"emailEventTypes":["node.started","artifact.added"]`) {
		t.Fatalf("PATCH 应返回邮件通知白名单，实际 %d %s", rec.Code, rec.Body.String())
	}
	if lastInput.EmailEventTypes == nil || len(*lastInput.EmailEventTypes) != 2 {
		t.Fatalf("emailEventTypes 应透传")
	}

	rec = call(http.MethodPatch, "/api/v1/preferences", `{"emailEventTypes":null}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"emailEventTypes":null`) {
		t.Fatalf("PATCH null 应恢复默认（接收全部），实际 %d %s", rec.Code, rec.Body.String())
	}
	if lastInput.EmailEventTypes == nil || *lastInput.EmailEventTypes != nil {
		t.Fatalf("emailEventTypes:null 应透传为指向 nil 切片的指针")
	}

	rec = call(http.MethodPatch, "/api/v1/preferences", `{"emailEventTypes":[]}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"emailEventTypes":[]`) {
		t.Fatalf("PATCH 空数组应表示不接收任何事件邮件，实际 %d %s", rec.Code, rec.Body.String())
	}
	if lastInput.EmailEventTypes == nil || *lastInput.EmailEventTypes == nil || len(*lastInput.EmailEventTypes) != 0 {
		t.Fatalf("emailEventTypes:[] 应透传为非 nil 空切片")
	}

	rec = call(http.MethodPatch, "/api/v1/preferences", `{"emailEventTypes":"node.started"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"INVALID_PARAMETER"`) {
		t.Fatalf("非数组 emailEventTypes 应 422，实际 %d %s", rec.Code, rec.Body.String())
	}
}

// TestDeleteTaskEndpoint 验证删任务端点：成功 200；不可删（已终结/有子任务）
// 透传 app 层 409 TASK_NOT_DELETABLE 包络。
func TestDeleteTaskEndpoint(t *testing.T) {
	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{delTaskFn: func(_ context.Context, _ app.Actor, id string) error {
			switch id {
			case "tsk_ok":
				return nil
			case "tsk_done":
				return app.TaskNotDeletable("任务 CHK-1 已终结（done），历史保留不可删除")
			default:
				return app.NotFound("任务不存在或不可见")
			}
		}}
	}
	r := NewRouter(d)

	del := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, path, nil))
		return rec
	}

	rec := del("/api/v1/tasks/tsk_ok")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"deleted"`) {
		t.Fatalf("删任务应 200，实际 %d %s", rec.Code, rec.Body.String())
	}

	rec = del("/api/v1/tasks/tsk_done")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"TASK_NOT_DELETABLE"`) {
		t.Fatalf("已终结任务应 409 TASK_NOT_DELETABLE，实际 %d %s", rec.Code, rec.Body.String())
	}

	rec = del("/api/v1/tasks/tsk_missing")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"NOT_FOUND"`) {
		t.Fatalf("不存在应 404，实际 %d %s", rec.Code, rec.Body.String())
	}
}

// TestAttachArtifactEndpoint 验证补挂材料端点：任务与迭代同构，scope 透传给 app 层，
// app 错误按统一包络映射（404 不可见 / 409 状态不允许）。
func TestAttachArtifactEndpoint(t *testing.T) {
	type call struct {
		scope      workitem.Scope
		workItemID string
		nodeID     string
		kind       string
		content    string
	}
	var calls []call

	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{attachFn: func(_ context.Context, _ app.Actor, wtype workitem.Scope, workItemID, nodeID string, in app.ArtifactInput) (app.NodeOpResult, error) {
			switch workItemID {
			case "gone":
				return app.NodeOpResult{}, app.NotFound("迭代不存在或不可见")
			case "passed":
				return app.NodeOpResult{}, &app.Error{Status: http.StatusConflict, Code: "INVALID_TRANSITION", Message: "节点已通过，不可再补挂材料"}
			}
			calls = append(calls, call{scope: wtype, workItemID: workItemID, nodeID: nodeID, kind: in.Kind, content: in.Content})
			return app.NodeOpResult{Node: app.NodeStateView{ID: nodeID, Status: string(workitem.StatusAwaitingReview)}}, nil
		}}
	}
	r := NewRouter(d)

	post := func(path string) *httptest.ResponseRecorder {
		body := `{"nodeId":"planning","artifact":{"kind":"spec","provider":"inline","content":"v2"}}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}

	for _, path := range []string{"/api/v1/tasks/tsk_1/artifacts", "/api/v1/iterations/itr_1/artifacts"} {
		if rec := post(path); rec.Code != http.StatusOK {
			t.Fatalf("%s 应 200，实际 %d %s", path, rec.Code, rec.Body.String())
		}
	}
	if len(calls) != 2 {
		t.Fatalf("应调用两次 AttachArtifact，实际 %d", len(calls))
	}
	if calls[0].scope != workitem.ScopeTask || calls[1].scope != workitem.ScopeIteration {
		t.Fatalf("scope 应分别为 task / iteration，实际 %v / %v", calls[0].scope, calls[1].scope)
	}
	if calls[1].workItemID != "itr_1" || calls[1].nodeID != "planning" ||
		calls[1].kind != "spec" || calls[1].content != "v2" {
		t.Fatalf("迭代补挂入参未透传：%+v", calls[1])
	}

	if rec := post("/api/v1/iterations/gone/artifacts"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"NOT_FOUND"`) {
		t.Fatalf("不可见迭代应 404，实际 %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("/api/v1/iterations/passed/artifacts"); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"INVALID_TRANSITION"`) {
		t.Fatalf("不可补挂状态应 409 INVALID_TRANSITION，实际 %d %s", rec.Code, rec.Body.String())
	}
}

// TestUpdateAndCopyArtifactEndpoints 验证修改与拷贝材料端点：任务/迭代同构，
// 路径参数 artifactId 与请求体透传到 app 层，业务错误按统一包络返回。
func TestUpdateAndCopyArtifactEndpoints(t *testing.T) {
	type updateCall struct {
		scope      workitem.Scope
		workItemID string
		artifactID string
		content    string
	}
	var updates []updateCall
	var copies []string

	d := testDeps(nil)
	d.Svc = func() app.API {
		return fakeAPI{
			updateArtFn: func(_ context.Context, _ app.Actor, wtype workitem.Scope, workItemID, artifactID string, in app.ArtifactInput) (app.NodeOpResult, error) {
				if workItemID == "passed" {
					return app.NodeOpResult{}, &app.Error{Status: http.StatusConflict, Code: "INVALID_TRANSITION", Message: "节点已通过审批，材料不可修改"}
				}
				updates = append(updates, updateCall{scope: wtype, workItemID: workItemID, artifactID: artifactID, content: in.Content})
				return app.NodeOpResult{}, nil
			},
			copyArtFn: func(_ context.Context, _ app.Actor, wtype workitem.Scope, workItemID, artifactID string) (app.NodeOpResult, error) {
				copies = append(copies, string(wtype)+":"+workItemID+":"+artifactID)
				return app.NodeOpResult{}, nil
			},
		}
	}
	r := NewRouter(d)

	put := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		return rec
	}
	post := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, nil)
		r.ServeHTTP(rec, req)
		return rec
	}

	body := `{"kind":"spec","provider":"inline","content":"v2"}`
	for _, path := range []string{"/api/v1/tasks/tsk_1/artifacts/art_1", "/api/v1/iterations/itr_1/artifacts/art_2"} {
		if rec := put(path, body); rec.Code != http.StatusOK {
			t.Fatalf("%s 应 200，实际 %d %s", path, rec.Code, rec.Body.String())
		}
	}
	if len(updates) != 2 || updates[0].scope != workitem.ScopeTask || updates[0].artifactID != "art_1" ||
		updates[1].scope != workitem.ScopeIteration || updates[1].artifactID != "art_2" || updates[1].content != "v2" {
		t.Fatalf("修改入参未透传：%+v", updates)
	}
	if rec := put("/api/v1/iterations/passed/artifacts/art_1", body); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), `"INVALID_TRANSITION"`) {
		t.Fatalf("不可修改状态应 409 INVALID_TRANSITION，实际 %d %s", rec.Code, rec.Body.String())
	}

	for _, path := range []string{"/api/v1/tasks/tsk_1/artifacts/artv_1/copy", "/api/v1/iterations/itr_1/artifacts/artv_2/copy"} {
		if rec := post(path); rec.Code != http.StatusOK {
			t.Fatalf("%s 应 200，实际 %d %s", path, rec.Code, rec.Body.String())
		}
	}
	if len(copies) != 2 || copies[0] != "task:tsk_1:artv_1" || copies[1] != "iteration:itr_1:artv_2" {
		t.Fatalf("拷贝入参未透传：%+v", copies)
	}
}

// TestArtifactKindWriteIsPmScope 验证材料类型写入从 admin 组下放到 pm：
// pm 能到达 handler；删除（不可恢复）仍只允许 admin。
func TestArtifactKindWriteIsPmScope(t *testing.T) {
	d := testDeps(nil)
	d.AuthREST = func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_pm", Username: "pm", Roles: identity.Roles{identity.RolePM}})))
		})
	}
	d.Svc = func() app.API {
		return fakeAPI{createKindFn: func(_ context.Context, _ app.Actor, in app.ArtifactKindInput) (app.ArtifactKindView, error) {
			return app.ArtifactKindView{Key: in.Key, Label: in.Label, Providers: in.Providers}, nil
		}}
	}
	r := NewRouter(d)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/artifact-kinds",
		bytes.NewBufferString(`{"key":"meeting_notes","label":"会议纪要","providers":["inline"]}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("pm 建材料类型应 201，实际 %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/artifact-kinds/meeting_notes", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("pm 删除材料类型应 403，实际 %d %s", rec.Code, rec.Body.String())
	}
}

type fakeIdentityProvider struct{}

func (fakeIdentityProvider) UserByID(_ context.Context, id string) (identity.User, error) {
	return identity.User{ID: id, Username: "t", Roles: identity.Roles{identity.RoleAdmin}, Status: identity.UserActive}, nil
}
func (fakeIdentityProvider) ResolvePAT(context.Context, string) (auth.PATInfo, error) {
	return auth.PATInfo{}, auth.ErrUnauthorized
}
func (fakeIdentityProvider) TouchPAT(context.Context, string) error { return nil }
