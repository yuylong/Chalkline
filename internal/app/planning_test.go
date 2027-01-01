package app

// planning_test.go：任务状态投影的纯函数测试（草稿 / 实例级中止 / 节点终态）。
// 事务与权限路径由集成测试覆盖。

import (
	"strings"
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/store"
	"github.com/yuylong/Chalkline/internal/workflow"
)

func TestTaskStatusOf(t *testing.T) {
	defJSON := []byte(`{"id":"wf","name":"n","scope":"task","version":1,
		"nodes":[{"id":"done","name":"完成","type":"terminal","outcome":"done"}],
		"edges":[]}`)

	if got := taskStatusOf("", defJSON, false); got != planning.TaskOpen {
		t.Errorf("无终态应为 open, 实际 %s", got)
	}
	if got := taskStatusOf("done", defJSON, false); got != planning.TaskDone {
		t.Errorf("终态节点应为 done, 实际 %s", got)
	}
	// 实例级中止优先：即使未抵达终态节点，cancelled 置位即投影为 cancelled。
	if got := taskStatusOf("", defJSON, true); got != planning.TaskCancelled {
		t.Errorf("实例级中止应投影为 cancelled, 实际 %s", got)
	}
	if got := taskStatusOf("done", defJSON, true); got != planning.TaskCancelled {
		t.Errorf("中止应优先于节点终态, 实际 %s", got)
	}
}

// TestValidateIterationNodeInDefinition 不变量 26：所属节点可空（未归属），
// 非空须是本迭代流程模板内的节点，否则 422 INVALID_PARAMETER。
func TestValidateIterationNodeInDefinition(t *testing.T) {
	def, err := workflow.ParseJSON([]byte(`{"id":"wf","name":"n","scope":"iteration","version":1,
		"nodes":[{"id":"build","name":"研发","type":"normal"},{"id":"done","name":"完成","type":"terminal"}],
		"edges":[{"from":"build","to":"done"}]}`))
	if err != nil {
		t.Fatalf("解析模板: %v", err)
	}
	it := store.IterationRow{Number: "CHK-IT1"}
	if err := validateIterationNodeInDefinition(def, it, ""); err != nil {
		t.Fatalf("未归属（空串）应合法: %v", err)
	}
	if err := validateIterationNodeInDefinition(def, it, "build"); err != nil {
		t.Fatalf("本迭代流程节点应合法: %v", err)
	}
	err = validateIterationNodeInDefinition(def, it, "unknown")
	if err == nil || !strings.Contains(err.Error(), "不属于迭代") {
		t.Fatalf("非本迭代节点应被拒绝: %v", err)
	}
	aerr, ok := err.(*Error)
	if !ok || aerr.Code != "INVALID_PARAMETER" || aerr.Status != 422 {
		t.Fatalf("应为 422 INVALID_PARAMETER: %#v", err)
	}
}
