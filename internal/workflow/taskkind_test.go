package workflow

import (
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

func TestInstanceTaskKindHelpers(t *testing.T) {
	def := Definition{
		ID: "wf", Name: "迭代生命周期", Scope: workitem.ScopeIteration, Version: 1,
		Nodes: []Node{
			{ID: "research_market", Name: "竞品调研", Type: NodeNormal},
			{ID: "breakdown", Name: "任务拆解", Type: NodeNormal, AllowsTaskCreation: true},
			{ID: "build", Name: "研发", Type: NodeNormal, AllowsTaskKinds: []string{"dev", "bug"}},
			{ID: "done", Name: "完成", Type: NodeTerminal, Outcome: workitem.OutcomeDone},
		},
		Edges: []Edge{
			{From: "research_market", To: "breakdown"},
			{From: "breakdown", To: "build"},
			{From: "build", To: "done"},
		},
	}
	inst, err := NewInstance(def, time.Now())
	if err != nil {
		t.Fatalf("实例化失败: %v", err)
	}
	if got := inst.AllowedTaskKinds(); len(got) != 0 {
		t.Errorf("未声明 allows_task_kinds 的节点不应允许任何类型，实际 %v", got)
	}
	if got := inst.TaskKindUnlocksAt("dev"); got != "breakdown" {
		t.Errorf("dev 应在 breakdown 解锁，实际 %q", got)
	}

	if err := inst.Start("research_market", 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := inst.Submit("research_market", 2, NodeInput{}, time.Now()); err != nil {
		t.Fatal(err)
	}
	all := inst.AllowedTaskKinds()
	if len(all) != 7 {
		t.Errorf("allows_task_creation 应允许全部 7 种任务类型，实际 %v", all)
	}
	// 当前阶段已允许该类型时不再有「解锁节点」。
	if got := inst.TaskKindUnlocksAt("dev"); got != "" {
		t.Errorf("当前阶段已允许时 unlocksAt 应为空，实际 %q", got)
	}
}
