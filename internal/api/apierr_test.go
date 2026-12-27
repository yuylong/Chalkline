package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuylong/Chalkline/internal/app"
)

// TestWriteAppErrorIncludesHintDetailsDocs 契约：REST 统一包络同步输出可选 hint / details / docs。
func TestWriteAppErrorIncludesHintDetailsDocs(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteAppError(rec, &app.Error{
		Status: http.StatusConflict, Code: "STAGE_NOT_ALLOW_TASK", Message: "不允许建任务",
		Hint: "先推进当前节点", Details: map[string]any{"unlocksAt": "breakdown"},
		Docs: "docs/domain/workflow.md#allows_task_kinds",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("状态码应为 409，实际 %d", rec.Code)
	}
	var body struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Hint    string         `json:"hint"`
			Docs    string         `json:"docs"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析包络失败: %v", err)
	}
	if body.Error.Code != "STAGE_NOT_ALLOW_TASK" || body.Error.Message != "不允许建任务" ||
		body.Error.Hint == "" || body.Error.Docs == "" ||
		body.Error.Details["unlocksAt"] != "breakdown" {
		t.Fatalf("包络应输出 hint / details / docs: %s", rec.Body.String())
	}
}

// TestWriteErrorOmitsOptionalFields 契约：未提供 hint / docs 时包络不输出空字段（不破坏既有字段）。
func TestWriteErrorOmitsOptionalFields(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusNotFound, "NOT_FOUND", "不存在", nil)
	body := rec.Body.String()
	if strings.Contains(body, `"hint"`) || strings.Contains(body, `"docs"`) {
		t.Fatalf("未提供时不应输出空 hint / docs: %s", body)
	}
	if !strings.Contains(body, `"code":"NOT_FOUND"`) {
		t.Fatalf("既有字段应保持: %s", body)
	}
}
