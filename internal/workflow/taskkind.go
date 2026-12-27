package workflow

import (
	"sort"

	"github.com/yuylong/Chalkline/internal/domain/planning"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

// taskKindOrder 是任务类型的稳定展示顺序（与 planning.TaskKind 枚举一致）。
var taskKindOrder = []planning.TaskKind{
	planning.KindResearch, planning.KindDesign, planning.KindDev, planning.KindTest,
	planning.KindOps, planning.KindSummary, planning.KindBug,
}

// AllowedTaskKinds 返回当前阶段（CurrentNodes）允许创建的任务类型并集，按固定顺序去重。
// 节点声明 allows_task_creation（语法糖）时视为全部类型；无当前节点或当前节点未声明时返回空切片。
func (i *Instance) AllowedTaskKinds() []string {
	allowed := map[string]bool{}
	for _, id := range i.CurrentNodes() {
		node, ok := i.Definition.Node(id)
		if !ok {
			continue
		}
		if node.AllowsTaskCreation {
			for _, k := range taskKindOrder {
				allowed[string(k)] = true
			}
			continue
		}
		for _, k := range node.AllowsTaskKinds {
			allowed[k] = true
		}
	}
	out := make([]string, 0, len(allowed))
	for _, k := range taskKindOrder {
		if allowed[string(k)] {
			out = append(out, string(k))
		}
	}
	// 模板校验只允许已知枚举；此处仍兜底保留目录外的声明，避免静默丢失。
	for k := range allowed {
		if !planning.TaskKind(k).Valid() {
			out = append(out, k)
		}
	}
	return out
}

// TaskKindUnlocksAt 返回从当前节点向后可达、最近一个允许创建该类型任务的节点 id；
// 当前阶段已允许或后续再没有节点允许时返回空串。已通过的节点不算「何时开放」，但其下游仍可到达。
func (i *Instance) TaskKindUnlocksAt(kind string) string {
	current := i.CurrentNodes()
	if len(current) == 0 {
		return ""
	}
	for _, id := range current {
		if node, ok := i.Definition.Node(id); ok && node.AllowsTaskKind(kind) {
			return ""
		}
	}
	visited := make(map[string]bool, len(current))
	queue := make([]string, 0, len(current))
	for _, id := range current {
		visited[id] = true
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		level := len(queue)
		var hits []string
		for n := 0; n < level; n++ {
			cur := queue[0]
			queue = queue[1:]
			for _, next := range i.Definition.Successors(cur) {
				if visited[next] {
					continue
				}
				visited[next] = true
				queue = append(queue, next)
				if st, ok := i.Nodes[next]; ok && st.Status == workitem.StatusPassed {
					continue
				}
				if node, ok := i.Definition.Node(next); ok && node.AllowsTaskKind(kind) {
					hits = append(hits, next)
				}
			}
		}
		if len(hits) > 0 {
			sort.Strings(hits)
			return hits[0]
		}
	}
	return ""
}
