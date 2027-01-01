package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/identity"
	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/workflow"
)

// TestStageNotAllowedTaskHint 覆盖 issue #32 第 1 类：STAGE_NOT_ALLOW_TASK 的 hint / details / docs。
func TestStageNotAllowedTaskHint(t *testing.T) {
	e := StageNotAllowedTask("research_market", "竞品调研", planning.KindDev, []string{}, "breakdown")
	if e.Code != "STAGE_NOT_ALLOW_TASK" || e.Hint == "" || e.Docs == "" {
		t.Fatalf("应带 hint / docs: %+v", e)
	}
	if !strings.Contains(e.Hint, "breakdown") {
		t.Errorf("hint 应说明解锁节点: %q", e.Hint)
	}
	if got := e.Details["unlocksAt"]; got != "breakdown" {
		t.Errorf("details.unlocksAt 应为 breakdown，实际 %v", got)
	}
	if got, ok := e.Details["allowedKinds"].([]string); !ok || len(got) != 0 {
		t.Errorf("details.allowedKinds 应为空数组，实际 %#v", e.Details["allowedKinds"])
	}

	// 有允许类型与无后续解锁节点时也要给出可转述的 hint。
	withKinds := StageNotAllowedTask("build", "研发", planning.KindTest, []string{"dev", "bug"}, "")
	if withKinds.Hint == "" || !strings.Contains(withKinds.Hint, "dev") {
		t.Errorf("hint 应说明当前阶段允许的类型: %q", withKinds.Hint)
	}
	if _, has := withKinds.Details["unlocksAt"]; has {
		t.Error("无解锁节点时不应输出 unlocksAt")
	}
}

// TestInvalidArtifactRefHint 覆盖第 2 类：INVALID_ARTIFACT_REF 的 allowedProviders + bindingMode。
func TestInvalidArtifactRefHint(t *testing.T) {
	cat := workitem.BuiltinKindCatalog()
	bindings := []workitem.ProviderBinding{
		{Category: workitem.CategoryArtifact, Provider: workitem.ProviderOutline,
			BaseURL: "https://outline.example.com", Target: "col"},
	}
	e := invalidArtifactRefError(cat, bindings, workitem.BindingModeBound,
		"spec", "git", "材料来源 \"git\" 与迭代绑定的成果物 provider \"outline\" 不一致")
	if e.Code != "INVALID_ARTIFACT_REF" || e.Hint == "" || e.Docs == "" {
		t.Fatalf("应带 hint / docs: %+v", e)
	}
	allowed, ok := e.Details["allowedProviders"].([]string)
	if !ok || !containsStr(allowed, "outline") || !containsStr(allowed, "inline") {
		t.Fatalf("allowedProviders 应含 outline / inline，实际 %#v", e.Details["allowedProviders"])
	}
	if e.Details["bindingMode"] != workitem.BindingModeBound {
		t.Errorf("bindingMode 应为 bound，实际 %v", e.Details["bindingMode"])
	}
	if !strings.Contains(e.Hint, "outline") {
		t.Errorf("hint 应告诉允许的来源: %q", e.Hint)
	}
	if _, err := json.Marshal(e.Details); err != nil {
		t.Errorf("details 应可序列化: %v", err)
	}

	// 无绑定的冻结历史迭代 → unbound_frozen；pre_review 只允许 inline。
	unbound := invalidArtifactRefError(cat, nil, workitem.BindingModeUnboundFrozen,
		"pre_review", "outline", "pre_review 必须是 inline 材料")
	if unbound.Details["bindingMode"] != workitem.BindingModeUnboundFrozen {
		t.Errorf("bindingMode 应为 unbound_frozen，实际 %v", unbound.Details["bindingMode"])
	}
	if got, ok := unbound.Details["allowedProviders"].([]string); !ok || len(got) != 1 || got[0] != "inline" {
		t.Errorf("pre_review 允许来源应只有 inline，实际 %#v", unbound.Details["allowedProviders"])
	}
}

// TestGateErrorsHaveHintAndDetails 覆盖第 3 类：GATE_BLOCKED / ARTIFACT_MISSING 的 hint / details。
func TestGateErrorsHaveHintAndDetails(t *testing.T) {
	missing := MapError(&workflow.ArtifactMissingError{
		NodeID: "spec", Missing: []workitem.ArtifactKind{workitem.KindSpec},
	})
	if missing.Code != "ARTIFACT_MISSING" || missing.Hint == "" || missing.Docs == "" {
		t.Fatalf("ARTIFACT_MISSING 应带 hint / docs: %+v", missing)
	}
	if missing.Details["node"] != "spec" {
		t.Errorf("details.node 应为 spec，实际 %v", missing.Details["node"])
	}
	if got, ok := missing.Details["missingArtifacts"].([]string); !ok || len(got) != 1 || got[0] != "spec" {
		t.Errorf("missingArtifacts 应为 [spec]，实际 %#v", missing.Details["missingArtifacts"])
	}

	gate := MapError(&workflow.GateBlockedError{
		NodeID: "done", Reason: workflow.GateBlockedChildrenIncomplete,
	})
	if gate.Code != "GATE_BLOCKED" || gate.Hint == "" || gate.Docs == "" {
		t.Fatalf("GATE_BLOCKED 应带 hint / docs: %+v", gate)
	}
	if gate.Details["childrenBlocked"] != true {
		t.Errorf("childrenBlocked 应为 true: %#v", gate.Details)
	}

	// 归属任务未终结（不变量 26）：details 带数量，hint 可直接转述。
	assigned := MapError(&workflow.GateBlockedError{
		NodeID: "build", Reason: workflow.GateBlockedAssignedTasksIncomplete, OpenTasks: 2,
	})
	if assigned.Code != "GATE_BLOCKED" || assigned.Details["assignedTasksBlocked"] != true ||
		assigned.Details["openTasks"] != 2 {
		t.Fatalf("assignedTasksBlocked / openTasks 缺失: %#v", assigned.Details)
	}
	if !strings.Contains(assigned.Hint, "2") {
		t.Errorf("hint 应包含未终结数量: %q", assigned.Hint)
	}

	// 结构化错误仍满足既有哨兵匹配契约（errors.Is）。
	if !errors.Is(&workflow.ArtifactMissingError{NodeID: "x"}, workflow.ErrArtifactMissing) {
		t.Error("ArtifactMissingError 应 Unwrap 到 ErrArtifactMissing")
	}
	if !errors.Is(&workflow.GateBlockedError{NodeID: "x"}, workflow.ErrGateBlocked) {
		t.Error("GateBlockedError 应 Unwrap 到 ErrGateBlocked")
	}
}

// TestRoleRequiredHintAndDetails 覆盖第 4 类：403 ROLE_REQUIRED 的 missingRole + currentRoles。
func TestRoleRequiredHintAndDetails(t *testing.T) {
	actor := Actor{UserID: "usr_dev", Roles: identity.Roles{identity.RoleDev}}
	e := RoleRequiredFor(actor, "pm 或 admin", "需要 pm 或 admin 角色")
	if e.Status != 403 || e.Code != "ROLE_REQUIRED" || e.Hint == "" || e.Docs == "" {
		t.Fatalf("ROLE_REQUIRED 应带 hint / docs: %+v", e)
	}
	if e.Details["missingRole"] != "pm 或 admin" {
		t.Errorf("missingRole 不对: %v", e.Details["missingRole"])
	}
	roles, ok := e.Details["currentRoles"].([]string)
	if !ok || len(roles) != 1 || roles[0] != "dev" {
		t.Errorf("currentRoles 应为 [dev]，实际 %#v", e.Details["currentRoles"])
	}
	if !strings.Contains(e.Hint, "pm") {
		t.Errorf("hint 应说明缺失角色: %q", e.Hint)
	}
	// 无角色时 currentRoles 仍应输出空数组（可编程消费）。
	empty := RoleRequiredFor(Actor{}, "admin", "需要 admin 角色")
	if roles, ok := empty.Details["currentRoles"].([]string); !ok || len(roles) != 0 {
		t.Errorf("无角色时 currentRoles 应为空数组，实际 %#v", empty.Details["currentRoles"])
	}
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
