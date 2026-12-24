package mcp

// detail_test.go：issue #28 返回体分级契约——默认 summary 保持小响应，
// detail=full 与历史全量结构逐字段等价，非法 detail 在校验层被拒。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/auth"
	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/platform"
	"github.com/yuylong/Chalkline/internal/workflow"
)

const bigArtifactContent = "材料正文"

// bigInstanceView 构造 10 节点 + 20 份长正文材料（issue #28 实测的 36 KB 级响应）。
func bigInstanceView(scope string) app.InstanceView {
	nodes := make([]app.NodeStateView, 0, 10)
	for i := 0; i < 10; i++ {
		status := "passed"
		if i == 0 {
			status = "in_progress"
		}
		nodes = append(nodes, app.NodeStateView{
			ID: fmt.Sprintf("n%d", i), Name: fmt.Sprintf("节点 %d", i),
			Status: status, Version: int64(i + 1),
		})
	}
	arts := make([]app.ArtifactView, 0, 20)
	for i := 0; i < 20; i++ {
		arts = append(arts, app.ArtifactView{
			ID: fmt.Sprintf("art_%d", i), Kind: "spec", Provider: "inline",
			Content: strings.Repeat(bigArtifactContent, 200),
			NodeID:  "n0", SubmittedBy: "usr_1",
		})
	}
	return app.InstanceView{
		WorkflowID: "wf_1", Scope: scope, ProgressPct: 20,
		Nodes: nodes, Artifacts: arts,
		Approvals: []app.ApprovalView{{NodeID: "n0", Reviewer: "usr_2", Decision: "approve", Comment: "ok"}},
	}
}

func bigNodeOpResult() app.NodeOpResult {
	return app.NodeOpResult{
		Node:     app.NodeStateView{ID: "n0", Name: "规格", Status: "in_progress", Version: 3},
		Gate:     &app.GateResultView{Passed: false, Approvals: 1, ApprovalsNeeded: 2, MissingArtifacts: []string{"design"}},
		Instance: bigInstanceView("task"),
	}
}

func awaitingReport() workflow.NextActionReport {
	return workflow.NextActionReport{
		Status:       "awaiting_review",
		CurrentNodes: []workflow.CurrentNodeView{{ID: "n0", Name: "规格", Status: workitem.StatusAwaitingReview}},
		NextActions: []workflow.ActionView{
			{NodeID: "n0", Tool: "chalkline_attach_artifact", Blockers: []workflow.Blocker{}},
		},
		AllowedActions: []string{"chalkline_attach_artifact"},
	}
}

func newDetailHandler(svc fakeSvc) http.Handler {
	d := Deps{Logger: platform.NewLogger("error"), Svc: func() app.API { return svc }}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithActor(r.Context(),
				app.Actor{UserID: "usr_1", Username: "agent", Roles: identity.Roles{identity.RoleDev}, ViaPAT: true})))
		})
	}(NewHandler(d))
}

// structuredContent 取工具结果的 structuredContent（SDK 把 Out 序列化到这里）。
func structuredContent(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	result := unwrapResult(t, out)
	if result["isError"] == true {
		t.Fatalf("工具调用不应报错: %v", rawJSON(result))
	}
	sc, ok := result["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("响应缺 structuredContent: %v", rawJSON(result))
	}
	return sc
}

// toAny 把结构体按 JSON 语义转成 map（与 structuredContent 同形可比）。
func toAny(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func submitStepArgs(extra map[string]any) map[string]any {
	args := map[string]any{
		"workItemType": "task", "workItemId": "tsk_1", "nodeId": "n0",
		"artifacts": []map[string]any{{"kind": "spec", "provider": "inline", "content": "材料正文"}},
	}
	for k, v := range extra {
		args[k] = v
	}
	return args
}

func TestSubmitStepDetailDefaultsToSummary(t *testing.T) {
	h := newDetailHandler(fakeSvc{
		submitStepFn: func(context.Context, app.Actor, workitem.Scope, string, string, int64, []app.ArtifactInput, string, bool) (app.NodeOpResult, error) {
			return bigNodeOpResult(), nil
		},
		getNextActionFn: func(context.Context, app.Actor, workitem.Scope, string) (workflow.NextActionReport, error) {
			return awaitingReport(), nil
		},
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_submit_step", "arguments": submitStepArgs(nil),
	})
	sc := structuredContent(t, out)
	body, _ := json.Marshal(sc)
	if len(body) >= 4096 {
		t.Fatalf("默认 summary 应 < 4 KB，实际 %d 字节: %s", len(body), body)
	}
	if strings.Contains(string(body), `"instance"`) || strings.Contains(string(body), bigArtifactContent) {
		t.Fatalf("summary 不应含完整实例或材料正文: %s", body)
	}
	if sc["node"].(map[string]any)["id"] != "n0" {
		t.Fatalf("summary 应含 node: %s", body)
	}
	gate, _ := sc["gate"].(map[string]any)
	if gate == nil || gate["approvalsNeeded"].(float64) != 2 {
		t.Fatalf("summary 应含 gate: %s", body)
	}
	actions, _ := sc["nextActions"].([]any)
	if len(actions) != 1 {
		t.Fatalf("summary 应含 nextActions: %s", body)
	}
}

func TestSubmitStepSummaryKeepsApprovalReset(t *testing.T) {
	out := bigNodeOpResult()
	out.ApprovalsReset = true
	out.ResetScope = "node"
	h := newDetailHandler(fakeSvc{
		submitStepFn: func(context.Context, app.Actor, workitem.Scope, string, string, int64, []app.ArtifactInput, string, bool) (app.NodeOpResult, error) {
			return out, nil
		},
		getNextActionFn: func(context.Context, app.Actor, workitem.Scope, string) (workflow.NextActionReport, error) {
			return awaitingReport(), nil
		},
	})
	_, resp := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_submit_step", "arguments": submitStepArgs(nil),
	})
	sc := structuredContent(t, resp)
	if sc["approvalsReset"] != true || sc["resetScope"] != "node" {
		t.Fatalf("summary 应透出 approvalsReset/resetScope: %v", rawJSON(sc))
	}
}

func TestSubmitStepDetailFullMatchesCurrent(t *testing.T) {
	out := bigNodeOpResult()
	h := newDetailHandler(fakeSvc{
		submitStepFn: func(context.Context, app.Actor, workitem.Scope, string, string, int64, []app.ArtifactInput, string, bool) (app.NodeOpResult, error) {
			return out, nil
		},
	})
	_, resp := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_submit_step", "arguments": submitStepArgs(map[string]any{"detail": "full"}),
	})
	sc := structuredContent(t, resp)
	if !reflect.DeepEqual(sc, toAny(t, out)) {
		t.Fatalf("detail=full 应与现有 NodeOpResult 序列化完全一致")
	}
}

func TestDetailInvalidValueRejected(t *testing.T) {
	called := false
	h := newDetailHandler(fakeSvc{
		submitStepFn: func(context.Context, app.Actor, workitem.Scope, string, string, int64, []app.ArtifactInput, string, bool) (app.NodeOpResult, error) {
			called = true
			return bigNodeOpResult(), nil
		},
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_submit_step", "arguments": submitStepArgs(map[string]any{"detail": "brief"}),
	})
	result := unwrapResult(t, out)
	body := rawJSON(result)
	if result["isError"] != true || !strings.Contains(body, "detail") {
		t.Fatalf("非法 detail 应返回错误包络: %s", body)
	}
	if called {
		t.Fatal("非法 detail 不应触达服务层")
	}
}

func TestGetTaskDetailSummaryAndFull(t *testing.T) {
	detail := app.TaskDetail{
		TaskView:    app.TaskView{ID: "tsk_1", Number: "CHK-1", Title: "实现能力", Status: "open"},
		Children:    []app.TaskView{{ID: "tsk_2", Title: "子任务"}},
		Workflow:    ptrInstance(bigInstanceView("task")),
		Permissions: app.WorkItemPermissions{CanEditWorkItem: true},
	}
	h := newDetailHandler(fakeSvc{
		getTaskFn: func(context.Context, app.Actor, string) (app.TaskDetail, error) { return detail, nil },
		getNextActionFn: func(context.Context, app.Actor, workitem.Scope, string) (workflow.NextActionReport, error) {
			return awaitingReport(), nil
		},
	})

	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_get_task", "arguments": map[string]any{"taskId": "tsk_1"},
	})
	sc := structuredContent(t, out)
	body, _ := json.Marshal(sc)
	for _, banned := range []string{`"artifacts"`, `"approvalHistory"`, `"artifactHistory"`, `"children"`, bigArtifactContent} {
		if strings.Contains(string(body), banned) {
			t.Fatalf("get_task summary 不应含 %s: %s", banned, body)
		}
	}
	if sc["number"] != "CHK-1" || sc["workflow"] == nil || sc["nextActions"] == nil {
		t.Fatalf("get_task summary 应含基础字段/工作流摘要/nextActions: %s", body)
	}
	wf := sc["workflow"].(map[string]any)
	if wf["status"] != "awaiting_review" {
		t.Fatalf("工作流摘要应带 next_action 状态: %s", body)
	}

	_, out = callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_get_task", "arguments": map[string]any{"taskId": "tsk_1", "detail": "full"},
	})
	if sc := structuredContent(t, out); !reflect.DeepEqual(sc, toAny(t, detail)) {
		t.Fatalf("get_task detail=full 应与现有 TaskDetail 序列化完全一致")
	}
}

func TestGetIterationDetailSummary(t *testing.T) {
	detail := app.IterationDetail{
		IterationView: app.IterationView{ID: "it_1", Number: "CHK-IT1", Name: "首版"},
		CurrentNodes:  []app.NodeStateView{{ID: "n0", Name: "规格", Status: "in_progress"}},
		ProgressPct:   20, OpenTasks: 3, WorkflowName: "任务流",
		Workflow:    ptrInstance(bigInstanceView("iteration")),
		Permissions: app.WorkItemPermissions{CanEditWorkItem: true},
	}
	h := newDetailHandler(fakeSvc{
		getIterationFn: func(context.Context, app.Actor, string) (app.IterationDetail, error) { return detail, nil },
		getNextActionFn: func(context.Context, app.Actor, workitem.Scope, string) (workflow.NextActionReport, error) {
			return awaitingReport(), nil
		},
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_get_iteration", "arguments": map[string]any{"iterationId": "it_1"},
	})
	sc := structuredContent(t, out)
	body, _ := json.Marshal(sc)
	for _, banned := range []string{`"artifacts"`, `"members"`, `"providers"`, bigArtifactContent} {
		if strings.Contains(string(body), banned) {
			t.Fatalf("get_iteration summary 不应含 %s: %s", banned, body)
		}
	}
	if sc["workflowName"] != "任务流" || sc["workflow"] == nil || sc["nextActions"] == nil {
		t.Fatalf("get_iteration summary 应含工作流摘要/nextActions: %s", body)
	}
}

func TestGetArtifactDetailDefaultsToFull(t *testing.T) {
	art := app.ArtifactView{ID: "art_1", Kind: "spec", Provider: "inline", Content: bigArtifactContent, NodeID: "n0"}
	h := newDetailHandler(fakeSvc{
		getArtifactFn: func(context.Context, app.Actor, workitem.Scope, string, string, string) (app.ArtifactView, error) {
			return art, nil
		},
	})
	_, out := callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_get_artifact", "arguments": map[string]any{
			"workItemType": "task", "workItemId": "tsk_1", "nodeId": "n0",
		},
	})
	if sc := structuredContent(t, out); !reflect.DeepEqual(sc, toAny(t, art)) {
		t.Fatalf("get_artifact 默认应保持 full 并含正文")
	}
	_, out = callMCP(t, h, "tools/call", map[string]any{
		"name": "chalkline_get_artifact", "arguments": map[string]any{
			"workItemType": "task", "workItemId": "tsk_1", "nodeId": "n0", "detail": "summary",
		},
	})
	sc := structuredContent(t, out)
	body, _ := json.Marshal(sc)
	if strings.Contains(string(body), bigArtifactContent) || sc["kind"] != "spec" {
		t.Fatalf("get_artifact detail=summary 应省略正文但保留元数据: %s", body)
	}
}

func ptrInstance(iv app.InstanceView) *app.InstanceView { return &iv }
