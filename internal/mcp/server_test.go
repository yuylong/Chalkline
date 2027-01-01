package mcp

// server_test.go：MCP 协议层测试——stateless streamable HTTP、工具清单、
// PAT 身份注入与 mcp.md 错误包络。

import (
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
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/platform"
	"github.com/yuylong/Chalkline/internal/workflow"
)

type fakeSvc struct {
	app.API
	whoamiFn          func(ctx context.Context, actor app.Actor) (app.WhoamiView, error)
	updateProductFn   func(ctx context.Context, actor app.Actor, id string, in app.ProductUpdateInput) (app.ProductView, error)
	updateModuleFn    func(ctx context.Context, actor app.Actor, productID, moduleID string, in app.UpdateModuleInput) (app.ModuleView, error)
	createModuleFn    func(ctx context.Context, actor app.Actor, productID, parentID, name string, sortOrder int, info app.ModuleInfoInput) (app.ModuleView, error)
	reviewStepFn      func(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID string, decision workitem.Decision, comment string, expectedVersion int64) (app.NodeOpResult, error)
	listMyWorkItemsFn func(ctx context.Context, actor app.Actor, in app.MyWorkItemsQuery) ([]app.MyWorkItemView, error)
	submitStepFn      func(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID string, expectedVersion int64, artifacts []app.ArtifactInput, note string, generateSummary bool) (app.NodeOpResult, error)
	getTaskFn         func(ctx context.Context, actor app.Actor, id string) (app.TaskDetail, error)
	getIterationFn    func(ctx context.Context, actor app.Actor, id string) (app.IterationDetail, error)
	getArtifactFn     func(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID, kind string) (app.ArtifactView, error)
	getNextActionFn   func(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID string) (workflow.NextActionReport, error)
	createTaskFn      func(ctx context.Context, actor app.Actor, in app.CreateTaskInput) (app.TaskView, error)
	updateTaskFn      func(ctx context.Context, actor app.Actor, id string, in app.TaskUpdateInput) (app.TaskView, error)
}

func (f fakeSvc) CreateTask(ctx context.Context, actor app.Actor, in app.CreateTaskInput) (app.TaskView, error) {
	if f.createTaskFn == nil {
		return app.TaskView{}, nil
	}
	return f.createTaskFn(ctx, actor, in)
}

func (f fakeSvc) UpdateTask(ctx context.Context, actor app.Actor, id string, in app.TaskUpdateInput) (app.TaskView, error) {
	if f.updateTaskFn == nil {
		return app.TaskView{}, nil
	}
	return f.updateTaskFn(ctx, actor, id, in)
}

func (f fakeSvc) SubmitStep(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID string, expectedVersion int64, artifacts []app.ArtifactInput, note string, generateSummary bool) (app.NodeOpResult, error) {
	if f.submitStepFn == nil {
		return app.NodeOpResult{}, nil
	}
	return f.submitStepFn(ctx, actor, wtype, workItemID, nodeID, expectedVersion, artifacts, note, generateSummary)
}

func (f fakeSvc) GetTask(ctx context.Context, actor app.Actor, id string) (app.TaskDetail, error) {
	if f.getTaskFn == nil {
		return app.TaskDetail{}, nil
	}
	return f.getTaskFn(ctx, actor, id)
}

func (f fakeSvc) GetIteration(ctx context.Context, actor app.Actor, id string) (app.IterationDetail, error) {
	if f.getIterationFn == nil {
		return app.IterationDetail{}, nil
	}
	return f.getIterationFn(ctx, actor, id)
}

func (f fakeSvc) GetArtifact(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID, kind string) (app.ArtifactView, error) {
	if f.getArtifactFn == nil {
		return app.ArtifactView{}, nil
	}
	return f.getArtifactFn(ctx, actor, wtype, workItemID, nodeID, kind)
}

func (f fakeSvc) GetNextAction(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID string) (workflow.NextActionReport, error) {
	if f.getNextActionFn == nil {
		return workflow.NextActionReport{NextActions: []workflow.ActionView{}}, nil
	}
	return f.getNextActionFn(ctx, actor, wtype, workItemID)
}

func (f fakeSvc) ListMyWorkItems(ctx context.Context, actor app.Actor, in app.MyWorkItemsQuery) ([]app.MyWorkItemView, error) {
	if f.listMyWorkItemsFn == nil {
		return nil, nil
	}
	return f.listMyWorkItemsFn(ctx, actor, in)
}

func (f fakeSvc) Whoami(ctx context.Context, actor app.Actor) (app.WhoamiView, error) {
	return f.whoamiFn(ctx, actor)
}

func (f fakeSvc) UpdateProduct(ctx context.Context, actor app.Actor, id string, in app.ProductUpdateInput) (app.ProductView, error) {
	return f.updateProductFn(ctx, actor, id, in)
}

func (f fakeSvc) UpdateModule(ctx context.Context, actor app.Actor, productID, moduleID string, in app.UpdateModuleInput) (app.ModuleView, error) {
	return f.updateModuleFn(ctx, actor, productID, moduleID, in)
}

func (f fakeSvc) CreateModule(ctx context.Context, actor app.Actor, productID, parentID, name string, sortOrder int, info app.ModuleInfoInput) (app.ModuleView, error) {
	return f.createModuleFn(ctx, actor, productID, parentID, name, sortOrder, info)
}

func (f fakeSvc) ReviewStep(ctx context.Context, actor app.Actor, wtype workitem.Scope, workItemID, nodeID string, decision workitem.Decision, comment string, expectedVersion int64) (app.NodeOpResult, error) {
	if f.reviewStepFn == nil {
		return app.NodeOpResult{}, nil
	}
	return f.reviewStepFn(ctx, actor, wtype, workItemID, nodeID, decision, comment, expectedVersion)
}

func newTestHandler(whoamiFn func(context.Context, app.Actor) (app.WhoamiView, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{whoamiFn: whoamiFn} },
	}
	// 测试注入固定 PAT 身份（真实 PAT 校验链由 internal/auth 覆盖）。
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RoleDev}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// newProductUpdateTestHandler 注入可观测的 UpdateProduct 实现。
func newProductUpdateTestHandler(fn func(context.Context, app.Actor, string, app.ProductUpdateInput) (app.ProductView, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{updateProductFn: fn} },
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RolePM}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// newModuleTestHandler 注入可观测的 UpdateModule / CreateModule 实现。
func newModuleTestHandler(fn func(context.Context, app.Actor, string, string, app.UpdateModuleInput) (app.ModuleView, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{updateModuleFn: fn} },
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RolePM}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// newCreateModuleTestHandler 注入可观测的 CreateModule 实现。
func newCreateModuleTestHandler(fn func(context.Context, app.Actor, string, string, string, int, app.ModuleInfoInput) (app.ModuleView, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{createModuleFn: fn} },
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RolePM}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// newListMyWorkItemsTestHandler 注入可观测的 ListMyWorkItems 实现。
func newListMyWorkItemsTestHandler(fn func(context.Context, app.Actor, app.MyWorkItemsQuery) ([]app.MyWorkItemView, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{listMyWorkItemsFn: fn} },
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RoleDev}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// newCreateTaskTestHandler 注入可观测的 CreateTask 实现。
func newCreateTaskTestHandler(fn func(context.Context, app.Actor, app.CreateTaskInput) (app.TaskView, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{createTaskFn: fn} },
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RoleDev}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// newUpdateTaskTestHandler 注入可观测的 UpdateTask 实现。
func newUpdateTaskTestHandler(fn func(context.Context, app.Actor, string, app.TaskUpdateInput) (app.TaskView, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{updateTaskFn: fn} },
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RoleDev}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// callMCP 发一次 JSON-RPC POST 并解析响应（JSON 或 SSE 均可）。
func callMCP(t *testing.T, h http.Handler, method string, params map[string]any) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	contentType := rec.Header().Get("Content-Type")
	payload := rec.Body.String()
	if strings.Contains(contentType, "text/event-stream") {
		// 取首个 data: 行。
		for _, line := range strings.Split(payload, "\n") {
			if strings.HasPrefix(line, "data:") {
				payload = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				break
			}
		}
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(payload), &out)
	return rec.Code, out
}

// unwrapResult 解开 JSON-RPC result 层。
func unwrapResult(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	res, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("响应缺 result: %v", out)
	}
	return res
}

func TestToolsListContract(t *testing.T) {
	h := newTestHandler(func(context.Context, app.Actor) (app.WhoamiView, error) {
		return app.WhoamiView{}, nil
	})
	code, out := callMCP(t, h, "tools/list", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("tools/list 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	tools, ok := result["tools"].([]any)
	if !ok {
		t.Fatalf("响应缺 tools: %v", out)
	}
	want := map[string]bool{
		// 读（17）
		"chalkline_whoami": false, "chalkline_list_products": false,
		"chalkline_get_product": false, "chalkline_list_iterations": false,
		"chalkline_get_iteration": false,
		"chalkline_list_tasks":    false, "chalkline_get_task": false,
		"chalkline_get_artifact":    false,
		"chalkline_get_next_action": false, "chalkline_get_workflow": false,
		"chalkline_list_workflows": false, "chalkline_get_pending_reviews": false,
		"chalkline_list_my_work_items":   false,
		"chalkline_list_product_members": false, "chalkline_list_iteration_members": false,
		"chalkline_list_task_members": false, "chalkline_get_iteration_providers": false,
		// 写（26）
		"chalkline_create_iteration": false, "chalkline_update_iteration": false,
		"chalkline_set_iteration_members": false, "chalkline_set_task_members": false,
		"chalkline_create_task":    false,
		"chalkline_decompose_task": false, "chalkline_assign_task": false,
		"chalkline_update_task":  false,
		"chalkline_promote_task": false, "chalkline_request_task_cancel": false,
		"chalkline_review_task_cancel": false,
		"chalkline_create_module":      false,
		"chalkline_link_module":        false, "chalkline_update_module": false,
		"chalkline_start_step":  false,
		"chalkline_submit_step": false, "chalkline_attach_artifact": false,
		"chalkline_update_artifact": false, "chalkline_copy_artifact": false,
		"chalkline_review_step": false, "chalkline_set_iteration_providers": false,
		"chalkline_set_iteration_provider_credential": false,
		"chalkline_generate_pre_review":               false,
		"chalkline_update_product":                    false,
		"chalkline_upsert_product_member":             false,
		"chalkline_remove_product_member":             false,
	}
	for _, tv := range tools {
		m, _ := tv.(map[string]any)
		name, _ := m["name"].(string)
		if seen, ok := want[name]; !ok {
			t.Fatalf("未预期的工具 %q", name)
		} else if seen {
			t.Fatalf("工具 %q 重复注册", name)
		}
		want[name] = true
		if desc, _ := m["description"].(string); desc == "" {
			t.Fatalf("工具 %q 缺 description", name)
		}
	}
	for name, seen := range want {
		if !seen {
			t.Fatalf("工具 %q 未注册", name)
		}
	}
	if len(tools) != len(want) {
		t.Fatalf("工具数 %d ≠ 契约 %d", len(tools), len(want))
	}
}

func TestListMyWorkItemsToolCall(t *testing.T) {
	var got app.MyWorkItemsQuery
	h := newListMyWorkItemsTestHandler(func(_ context.Context, _ app.Actor, q app.MyWorkItemsQuery) ([]app.MyWorkItemView, error) {
		got = q
		return []app.MyWorkItemView{{
			Type: "task", ID: "tsk_1", Number: "CHK-1", Title: "实现能力",
			Status: "open", MyRole: app.MyWorkRoleAssignee,
		}}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name":      "chalkline_list_my_work_items",
		"arguments": map[string]any{"productId": "prd_1", "scope": "task", "status": "all"},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("list_my_work_items 不应报错: %v", out)
	}
	if got.ProductID != "prd_1" || got.Scope != "task" || got.Status != "all" {
		t.Fatalf("参数未透传: %+v", got)
	}
	if body := rawJSON(result); !strings.Contains(body, "CHK-1") ||
		!strings.Contains(body, `"myRole":"assignee"`) {
		t.Fatalf("结果应含工作项与角色: %s", body)
	}
}

func TestWhoamiToolCall(t *testing.T) {
	h := newTestHandler(func(_ context.Context, actor app.Actor) (app.WhoamiView, error) {
		return app.WhoamiView{
			User: app.UserView{ID: actor.UserID, Username: actor.Username},
			Via:  "pat",
		}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_whoami", "arguments": map[string]any{},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("whoami 不应报错: %v", out)
	}
	if !strings.Contains(rawJSON(result), "agent") {
		t.Fatalf("结构化结果应含身份: %v", result)
	}
}

func TestErrorEnvelopeFromAppError(t *testing.T) {
	h := newTestHandler(func(context.Context, app.Actor) (app.WhoamiView, error) {
		return app.WhoamiView{}, app.NotFound("成员不存在")
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_whoami", "arguments": map[string]any{},
	})
	if code != http.StatusOK {
		t.Fatalf("工具级错误仍应 HTTP 200（IsError 承载），实际 %d", code)
	}
	result := unwrapResult(t, out)
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("错误结果应含 content: %v", result)
	}
	first, _ := content[0].(map[string]any)
	text, _ := first["text"].(string)
	if result["isError"] != true ||
		!strings.Contains(text, `"code":"NOT_FOUND"`) ||
		!strings.Contains(text, "成员不存在") {
		t.Fatalf("错误应为统一包络文本，实际: %s", text)
	}
}

// TestErrorEnvelopeIncludesHintDetailsDocs 契约：MCP 错误包络同步输出可选 hint / details / docs。
func TestErrorEnvelopeIncludesHintDetailsDocs(t *testing.T) {
	h := newTestHandler(func(context.Context, app.Actor) (app.WhoamiView, error) {
		return app.WhoamiView{}, app.StageNotAllowedTask("research_market", "竞品调研",
			planning.KindDev, []string{}, "breakdown")
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_whoami", "arguments": map[string]any{},
	})
	result := unwrapResult(t, out)
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("错误结果应含 content: %v", result)
	}
	first, _ := content[0].(map[string]any)
	text, _ := first["text"].(string)
	var envelope struct {
		Error struct {
			Code    string         `json:"code"`
			Hint    string         `json:"hint"`
			Docs    string         `json:"docs"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		t.Fatalf("错误文本应为 JSON 包络: %v (%s)", err, text)
	}
	if envelope.Error.Code != "STAGE_NOT_ALLOW_TASK" || envelope.Error.Hint == "" ||
		envelope.Error.Docs == "" || envelope.Error.Details["unlocksAt"] != "breakdown" {
		t.Fatalf("错误包络应含 hint / details / docs: %s", text)
	}
}

// TestUpdateModuleToolCall 覆盖模块基本信息写入：入参透传 + 整组替换语义 + 结果回包。
func TestUpdateModuleToolCall(t *testing.T) {
	var gotProductID, gotModuleID string
	var gotInfo app.ModuleInfoInput
	h := newModuleTestHandler(func(_ context.Context, _ app.Actor, productID, moduleID string, in app.UpdateModuleInput) (app.ModuleView, error) {
		gotProductID, gotModuleID = productID, moduleID
		if in.Info != nil {
			gotInfo = *in.Info
		}
		return app.ModuleView{ID: moduleID, ProductID: productID, Name: "catalog",
			Description: gotInfo.Description, TechStack: gotInfo.TechStack}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_update_module",
		"arguments": map[string]any{
			"productId":   "prd_1",
			"moduleId":    "mod_1",
			"description": "产品与模块树",
			"techStack":   []string{"Go", "PostgreSQL"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("update_module 不应报错: %v", out)
	}
	if gotProductID != "prd_1" || gotModuleID != "mod_1" {
		t.Fatalf("模块定位参数未透传: %s / %s", gotProductID, gotModuleID)
	}
	if gotInfo.Description != "产品与模块树" || len(gotInfo.TechStack) != 2 {
		t.Fatalf("基本信息未透传: %+v", gotInfo)
	}
	if body := rawJSON(result); !strings.Contains(body, "产品与模块树") {
		t.Fatalf("结果应含更新后的模块视图: %s", body)
	}
}

// TestUpdateProductToolCall 覆盖产品更新：仅传描述时其余字段保持 nil（未传不改），并回传产品视图。
func TestUpdateProductToolCall(t *testing.T) {
	var gotProductID string
	var gotInput app.ProductUpdateInput
	h := newProductUpdateTestHandler(func(_ context.Context, _ app.Actor, id string, in app.ProductUpdateInput) (app.ProductView, error) {
		gotProductID, gotInput = id, in
		desc := ""
		if in.Description != nil {
			desc = *in.Description
		}
		return app.ProductView{
			ProductLite: app.ProductLite{ID: id, Key: "CHK", Name: "Chalkline", Status: "active"},
			Description: desc,
		}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name":      "chalkline_update_product",
		"arguments": map[string]any{"productId": "prd_1", "description": "更新后的产品描述"},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("update_product 不应报错: %v", out)
	}
	if gotProductID != "prd_1" {
		t.Fatalf("产品 ID 未透传: %s", gotProductID)
	}
	if gotInput.Description == nil || *gotInput.Description != "更新后的产品描述" {
		t.Fatalf("描述未透传: %+v", gotInput)
	}
	if gotInput.Name != nil || gotInput.DefaultIterationWorkflowID != nil ||
		gotInput.DefaultTaskWorkflowID != nil || gotInput.TaskWorkflowDefaults != nil || gotInput.Archive {
		t.Fatalf("未传字段不应被置值: %+v", gotInput)
	}
	if body := rawJSON(result); !strings.Contains(body, "更新后的产品描述") {
		t.Fatalf("结果应含更新后的产品视图: %s", body)
	}
}

// TestUpdateProductErrorEnvelope 校验权限错误按统一包络返回。
func TestUpdateProductErrorEnvelope(t *testing.T) {
	h := newProductUpdateTestHandler(func(context.Context, app.Actor, string, app.ProductUpdateInput) (app.ProductView, error) {
		return app.ProductView{}, app.RoleRequired("需要产品 owner 或 admin")
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name":      "chalkline_update_product",
		"arguments": map[string]any{"productId": "prd_1", "description": "x"},
	})
	result := unwrapResult(t, out)
	body := rawJSON(result)
	if result["isError"] != true || !strings.Contains(body, "ROLE_REQUIRED") {
		t.Fatalf("越权应为 ROLE_REQUIRED 包络: %s", body)
	}
}

// TestCreateModuleToolCall 覆盖建模块：入参透传（含父模块/排序/基本信息）+ 结果回包。
func TestCreateModuleToolCall(t *testing.T) {
	var gotProductID, gotParentID, gotName string
	var gotSortOrder int
	var gotInfo app.ModuleInfoInput
	h := newCreateModuleTestHandler(func(_ context.Context, _ app.Actor, productID, parentID, name string, sortOrder int, info app.ModuleInfoInput) (app.ModuleView, error) {
		gotProductID, gotParentID, gotName, gotSortOrder, gotInfo = productID, parentID, name, sortOrder, info
		return app.ModuleView{ID: "mod_new", ProductID: productID, ParentID: parentID, Name: name,
			Description: info.Description, TechStack: info.TechStack}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_create_module",
		"arguments": map[string]any{
			"productId":   "prd_1",
			"parentId":    "mod_1",
			"name":        "gateway",
			"sortOrder":   2,
			"description": "MCP 网关",
			"techStack":   []string{"Go"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("create_module 不应报错: %v", out)
	}
	if gotProductID != "prd_1" || gotParentID != "mod_1" || gotName != "gateway" || gotSortOrder != 2 {
		t.Fatalf("建模块参数未透传: %s / %s / %s / %d", gotProductID, gotParentID, gotName, gotSortOrder)
	}
	if gotInfo.Description != "MCP 网关" || len(gotInfo.TechStack) != 1 {
		t.Fatalf("基本信息未透传: %+v", gotInfo)
	}
	if body := rawJSON(result); !strings.Contains(body, "mod_new") {
		t.Fatalf("结果应含新建模块视图: %s", body)
	}
}

// TestCreateModuleOmittedOptionals 契约：MCP 层只做协议转换，省略的可选字段
// 以 Go 零值（nil 切片）原样透传给 svc；nil → 空切片的归一化是 app 层职责
// （pgx 将 nil 编码为 SQL NULL，NOT NULL 列会 23502，见 app.normalizeModuleInfo）。
func TestCreateModuleOmittedOptionals(t *testing.T) {
	var gotInfo app.ModuleInfoInput
	h := newCreateModuleTestHandler(func(_ context.Context, _ app.Actor, _ string, _ string, _ string, _ int, info app.ModuleInfoInput) (app.ModuleView, error) {
		gotInfo = info
		return app.ModuleView{ID: "mod_new", ProductID: "prd_1", Name: "gateway"}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_create_module",
		"arguments": map[string]any{
			"productId":   "prd_1",
			"name":        "gateway",
			"description": "网关模块",
		},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("仅必填字段不应报错: %v", out)
	}
	if gotInfo.Description != "网关模块" || gotInfo.TechStack != nil ||
		gotInfo.OwnerID != "" || gotInfo.Developers != nil || gotInfo.Testers != nil {
		t.Fatalf("省略字段应按零值透传给 svc: %+v", gotInfo)
	}
	if body := rawJSON(result); !strings.Contains(body, "mod_new") {
		t.Fatalf("结果应含新建模块视图: %s", body)
	}
}

// TestCreateModuleErrorEnvelope 校验权限/校验错误按统一包络返回。
func TestCreateModuleErrorEnvelope(t *testing.T) {
	h := newCreateModuleTestHandler(func(context.Context, app.Actor, string, string, string, int, app.ModuleInfoInput) (app.ModuleView, error) {
		return app.ModuleView{}, app.Invalid("同级已存在模块名 %q", "gateway")
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name":      "chalkline_create_module",
		"arguments": map[string]any{"productId": "prd_1", "name": "gateway", "description": "x"},
	})
	result := unwrapResult(t, out)
	body := rawJSON(result)
	if result["isError"] != true || !strings.Contains(body, "INVALID_PARAMETER") {
		t.Fatalf("同级重名应为 INVALID_PARAMETER 包络: %s", body)
	}
}

// TestUpdateModuleErrorEnvelope 校验权限/校验错误按统一包络返回。
func TestUpdateModuleErrorEnvelope(t *testing.T) {
	h := newModuleTestHandler(func(context.Context, app.Actor, string, string, app.UpdateModuleInput) (app.ModuleView, error) {
		return app.ModuleView{}, app.RoleRequired("需要产品 owner 或 admin")
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name":      "chalkline_update_module",
		"arguments": map[string]any{"productId": "prd_1", "moduleId": "mod_1", "description": "x"},
	})
	result := unwrapResult(t, out)
	body := rawJSON(result)
	if result["isError"] != true || !strings.Contains(body, "ROLE_REQUIRED") {
		t.Fatalf("越权应为 ROLE_REQUIRED 包络: %s", body)
	}
}

func TestUnknownWorkItemTypeRejected(t *testing.T) {
	h := newTestHandler(func(context.Context, app.Actor) (app.WhoamiView, error) {
		return app.WhoamiView{}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name":      "chalkline_get_next_action",
		"arguments": map[string]any{"workItemType": "order", "workItemId": "x"},
	})
	if code != http.StatusOK {
		t.Fatalf("实际 %d: %v", code, out)
	}
	if !strings.Contains(rawJSON(unwrapResult(t, out)), "INVALID_PARAMETER") {
		t.Fatalf("非法 workItemType 应 INVALID_PARAMETER: %v", out)
	}
}

// newReviewStepTestHandler 注入可观测的 ReviewStep 实现。
func newReviewStepTestHandler(fn func(context.Context, app.Actor, workitem.Scope, string, string, workitem.Decision, string, int64) (app.NodeOpResult, error)) http.Handler {
	d := Deps{
		Logger: platform.NewLogger("error"),
		Svc:    func() app.API { return fakeSvc{reviewStepFn: fn} },
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RoleReviewer}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// TestReviewStepMCPRejectsApprove 契约：MCP 通道不得直接评审通过——approve 返回 403
// MCP_APPROVE_FORBIDDEN，且不触达服务层（评审通过只能在控制台界面由评审人点击确认）。
func TestReviewStepMCPRejectsApprove(t *testing.T) {
	called := false
	h := newReviewStepTestHandler(func(context.Context, app.Actor, workitem.Scope, string, string, workitem.Decision, string, int64) (app.NodeOpResult, error) {
		called = true
		return app.NodeOpResult{}, nil
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_review_step",
		"arguments": map[string]any{
			"workItemType": "task", "workItemId": "tsk_1", "nodeId": "spec", "decision": "approve",
		},
	})
	result := unwrapResult(t, out)
	body := rawJSON(result)
	if result["isError"] != true || !strings.Contains(body, "MCP_APPROVE_FORBIDDEN") {
		t.Fatalf("MCP approve 应为 403 MCP_APPROVE_FORBIDDEN 包络: %s", body)
	}
	if called {
		t.Fatal("approve 不应触达服务层")
	}
}

// TestReviewStepMCPRejectPassthrough 契约：MCP 仅开放驳回，决策与理由透传至服务层。
func TestReviewStepMCPRejectPassthrough(t *testing.T) {
	var gotDecision workitem.Decision
	var gotComment string
	h := newReviewStepTestHandler(func(_ context.Context, _ app.Actor, _ workitem.Scope, _, _ string, decision workitem.Decision, comment string, _ int64) (app.NodeOpResult, error) {
		gotDecision, gotComment = decision, comment
		return app.NodeOpResult{}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_review_step",
		"arguments": map[string]any{
			"workItemType": "task", "workItemId": "tsk_1", "nodeId": "spec",
			"decision": "reject", "comment": "范围过大",
		},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("reject 不应报错: %v", out)
	}
	if gotDecision != workitem.DecisionReject || gotComment != "范围过大" {
		t.Fatalf("驳回决策/理由未透传: %q / %q", gotDecision, gotComment)
	}
}

// TestToolsCapabilityNoListChanged 契约：工具集编译期静态注册、运行期不变，
// 服务端不得声明 tools.listChanged（否则 2026-07-28 客户端会开启 subscriptions/listen 长连接）。
func TestToolsCapabilityNoListChanged(t *testing.T) {
	h := newTestHandler(func(context.Context, app.Actor) (app.WhoamiView, error) {
		return app.WhoamiView{}, nil
	})
	code, out := callMCP(t, h, "initialize", map[string]any{
		"protocolVersion": "2025-11-25",
		"clientInfo":      map[string]any{"name": "test", "version": "1"},
		"capabilities":    map[string]any{},
	})
	if code != http.StatusOK {
		t.Fatalf("initialize 应 200，实际 %d: %v", code, out)
	}
	result := unwrapResult(t, out)
	caps, _ := result["capabilities"].(map[string]any)
	tools, _ := caps["tools"].(map[string]any)
	if tools == nil {
		t.Fatalf("应声明 tools 能力: %v", result)
	}
	if listChanged, _ := tools["listChanged"].(bool); listChanged {
		t.Fatalf("tools.listChanged 应为 false（工具集静态）: %v", tools)
	}
}

// TestSubscriptionsListenReturnsImmediately 回归：服务器未声明 tools.listChanged 时，
// 即使客户端请求订阅 toolsListChanged，subscriptions/listen 也应回 ack 后立即返回，
// 不得停住 HTTP 长流（nginx 缓冲下会演变为客户端 ack 超时）。
func TestSubscriptionsListenReturnsImmediately(t *testing.T) {
	h := newTestHandler(func(context.Context, app.Actor) (app.WhoamiView, error) {
		return app.WhoamiView{}, nil
	})
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "subscriptions/listen",
		"params": map[string]any{
			"_meta": map[string]any{
				"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
				"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "test", "version": "1"},
				"io.modelcontextprotocol/clientCapabilities": map[string]any{},
			},
			"notifications": map[string]any{"toolsListChanged": true},
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(string(body))).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2026-07-28")
	req.Header.Set("Mcp-Method", "subscriptions/listen")
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(rec, req)
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("subscriptions/listen 应回 ack 后立即返回，实际挂起未结束")
	}
	if !strings.Contains(rec.Body.String(), "notifications/subscriptions/acknowledged") {
		t.Fatalf("应返回 subscriptions ack 通知: %s", rec.Body.String())
	}
}

func rawJSON(v map[string]any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// TestCreateTaskIterationNodePassThrough 校验 create_task 透传可选 iterationNodeId（Issue #51）。
func TestCreateTaskIterationNodePassThrough(t *testing.T) {
	var got app.CreateTaskInput
	h := newCreateTaskTestHandler(func(_ context.Context, _ app.Actor, in app.CreateTaskInput) (app.TaskView, error) {
		got = in
		return app.TaskView{ID: "tsk_1", IterationNodeID: in.IterationNodeID}, nil
	})
	code, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_create_task",
		"arguments": map[string]any{
			"iterationId": "itr_1", "title": "实现能力", "kind": "dev", "iterationNodeId": "build",
		},
	})
	if code != http.StatusOK {
		t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
	}
	if result := unwrapResult(t, out); result["isError"] == true {
		t.Fatalf("create_task 不应报错: %v", out)
	}
	if got.IterationNodeID != "build" {
		t.Fatalf("iterationNodeId 应透传 build，实际 %q", got.IterationNodeID)
	}
}

// TestUpdateTaskIterationNodePassThrough 校验 update_task：传值设置、空串清空、未传不改（nil）。
func TestUpdateTaskIterationNodePassThrough(t *testing.T) {
	var got app.TaskUpdateInput
	h := newUpdateTaskTestHandler(func(_ context.Context, _ app.Actor, id string, in app.TaskUpdateInput) (app.TaskView, error) {
		got = in
		return app.TaskView{ID: id}, nil
	})
	call := func(args map[string]any) {
		t.Helper()
		args["taskId"] = "tsk_1"
		code, out := callMCP(t, h, "tools/call", map[string]any{
			"name": "chalkline_update_task", "arguments": args,
		})
		if code != http.StatusOK {
			t.Fatalf("tools/call 应 200，实际 %d: %v", code, out)
		}
		if result := unwrapResult(t, out); result["isError"] == true {
			t.Fatalf("update_task 不应报错: %v", out)
		}
	}

	call(map[string]any{"iterationNodeId": "build"})
	if got.IterationNodeID == nil || *got.IterationNodeID != "build" {
		t.Fatalf("iterationNodeId 应为 build，实际 %v", got.IterationNodeID)
	}
	call(map[string]any{"iterationNodeId": ""})
	if got.IterationNodeID == nil || *got.IterationNodeID != "" {
		t.Fatalf("空串应清空为未归属，实际 %v", got.IterationNodeID)
	}
	call(map[string]any{"title": "改标题"})
	if got.IterationNodeID != nil {
		t.Fatalf("未传 iterationNodeId 应保持 nil（不改），实际 %q", *got.IterationNodeID)
	}
}
