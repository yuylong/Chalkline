package app

// planning_test.go：任务状态投影的纯函数测试（草稿 / 实例级中止 / 节点终态）。
// 事务与权限路径由集成测试覆盖。

import (
	"testing"

	"github.com/yuylong/Chalkline/internal/domain/planning"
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
