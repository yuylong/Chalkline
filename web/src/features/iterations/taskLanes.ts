// 任务按工作流当前阶段归组：卡片看板与纵向列表共用同一套泳道定义。
import type { TFunction } from 'i18next'
import { ACTIONABLE_STATUSES } from '../../shared/status'
import type { InstanceView, TaskView } from '../../shared/types'

/** 内置泳道使用内部稳定标识，展示时经 laneLabel 取词条文案。 */
export const DRAFT_LANE = '__draft__'
export const CANCELLED_LANE = '__cancelled__'
export const DONE_LANE = '__done__'

/** 泳道展示名：内置泳道走词条，工作流节点名按服务端返回原样展示。 */
export function laneLabel(t: TFunction, lane: string): string {
  if (lane === DRAFT_LANE) return t('iterations:lanes.draft')
  if (lane === CANCELLED_LANE) return t('iterations:lanes.cancelled')
  if (lane === DONE_LANE) return t('iterations:lanes.done')
  return lane
}

/** 归入的泳道名：草稿 / 已取消 / 已终结节点 / 当前可推进节点；空串表示实例未同步。 */
export function laneOf(task: TaskView, wf?: InstanceView): string {
  if (task.draft) return DRAFT_LANE
  if (task.status === 'cancelled') return CANCELLED_LANE
  if (task.status === 'done') {
    // 终态节点在模板节点序最后（docs/domain/workflow.md 内置模板均如此）。
    return wf?.nodes.length ? wf.nodes[wf.nodes.length - 1].name : DONE_LANE
  }
  if (!wf) return ''
  const cur = wf.nodes.find((n) => ACTIONABLE_STATUSES.has(n.status))
  return cur ? cur.name : ''
}

/** 泳道顺序：首个可用模板的节点序优先，其余模板追加未见过的节点名；草稿与已取消殿后。 */
export function orderedLanes(workflows: Map<string, InstanceView | undefined>): string[] {
  const titles: string[] = []
  for (const wf of workflows.values()) {
    for (const n of wf?.nodes ?? []) {
      if (!titles.includes(n.name)) titles.push(n.name)
    }
  }
  if (!titles.includes(DRAFT_LANE)) titles.push(DRAFT_LANE)
  if (!titles.includes(CANCELLED_LANE)) titles.push(CANCELLED_LANE)
  return titles
}

/** 按泳道分组；实例信息未同步的任务暂不归列。 */
export function groupTasksByLane(
  tasks: TaskView[],
  workflows: Map<string, InstanceView | undefined>,
): Map<string, TaskView[]> {
  const groups = new Map<string, TaskView[]>()
  for (const t of tasks) {
    const key = laneOf(t, workflows.get(t.id))
    if (!key) continue
    const arr = groups.get(key)
    if (arr) arr.push(t)
    else groups.set(key, [t])
  }
  return groups
}
