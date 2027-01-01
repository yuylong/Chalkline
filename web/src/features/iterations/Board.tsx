// 迭代任务看板：一级按「所属节点」（迭代生命周期节点）分组，组内二级按各任务工作流的
// 「当前节点」分列泳道；不同模板的节点名依首次出现顺序并列追加；done 任务归入其模板
// 终态节点列（终态约定在模板节点序最后），cancelled 单独成列，草稿（未转正、无工作流实例）
// 单独成列。未归属任何节点的任务单独成组（殿后）。并行分支节点天然并列展示。
// 归组规则与纵向列表视图共用（taskLanes.ts）。
import { Card, Empty, Skeleton, Space, Tag, Typography } from 'antd'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { memberNameOf, metaLabel, priorityMeta, taskKindMeta } from '../../shared/status'
import type { InstanceView, TaskView } from '../../shared/types'
import { ModuleTags } from '../../shared/ui'
import {
  groupTasksByIterationNode,
  groupTasksByLane,
  iterationNodeGroupLabel,
  laneLabel,
  orderedIterationNodeGroups,
  orderedLanes,
} from './taskLanes'

interface BoardProps {
  tasks: TaskView[]
  /** taskId → 该任务的实例视图（可能未加载完成）。 */
  workflows: Map<string, InstanceView | undefined>
  /** 迭代生命周期实例视图：一级分组（所属节点）的名称与顺序来源。 */
  iterationWorkflow?: InstanceView
  memberNames: Record<string, string>
  loading: boolean
}

export default function TaskBoard({ tasks, workflows, iterationWorkflow, memberNames, loading }: BoardProps) {
  const navigate = useNavigate()
  const { t } = useTranslation('iterations')

  if (loading) return <Skeleton active paragraph={{ rows: 6 }} />
  if (tasks.length === 0) {
    return <Empty description={t('tasks.empty')} />
  }

  const nodeGroups = groupTasksByIterationNode(tasks, iterationWorkflow)
  const nodeOrder = orderedIterationNodeGroups(nodeGroups, iterationWorkflow)
  const allLanes = orderedLanes(workflows)

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      {nodeOrder.map((nodeKey) => {
        const nodeTasks = nodeGroups.get(nodeKey) ?? []
        const groups = groupTasksByLane(nodeTasks, workflows)
        const laneTitles = allLanes.filter((title) => (groups.get(title)?.length ?? 0) > 0)
        return (
          <Card
            key={nodeKey}
            size="small"
            styles={{ header: { background: '#f0f5ff' } }}
            title={
              <Space size={6}>
                <Typography.Text strong>{iterationNodeGroupLabel(t, nodeKey, iterationWorkflow)}</Typography.Text>
                <Typography.Text type="secondary">· {nodeTasks.length}</Typography.Text>
              </Space>
            }
          >
            <div style={{ display: 'flex', gap: 8, overflowX: 'auto', alignItems: 'flex-start' }}>
              {laneTitles.map((title) => {
                const items = groups.get(title) ?? []
                return (
                  <Card
                    key={title}
                    size="small"
                    title={
                      <span style={{ fontSize: 13 }}>
                        {laneLabel(t, title)}{' '}
                        <Typography.Text type="secondary">· {items.length}</Typography.Text>
                      </span>
                    }
                    style={{ minWidth: 230, flex: '1 1 230px', background: '#fafafa' }}
                  >
                    {items.length === 0 ? (
                      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                        {t('tasks.laneEmpty')}
                      </Typography.Text>
                    ) : (
                      <Space direction="vertical" size={8} style={{ width: '100%' }}>
                        {items.map((task) => (
                          <Card
                            key={task.id}
                            size="small"
                            hoverable
                            onClick={() => navigate(`/tasks/${task.id}`)}
                            styles={{ body: { padding: '8px 12px' } }}
                          >
                            <Space size={6} wrap style={{ marginBottom: 2 }}>
                              <Typography.Text strong style={{ fontSize: 12 }}>
                                {task.draft ? t('tasks.draft') : task.number}
                              </Typography.Text>
                              <Tag
                                color={taskKindMeta[task.kind]?.color ?? 'default'}
                                style={{ marginInlineEnd: 0 }}
                              >
                                {metaLabel(t, taskKindMeta, task.kind)}
                              </Tag>
                              <Tag
                                color={priorityMeta[task.priority]?.color ?? 'default'}
                                style={{ marginInlineEnd: 0 }}
                              >
                                {metaLabel(t, priorityMeta, task.priority)}
                              </Tag>
                            </Space>
                            <div style={{ fontSize: 13 }}>{task.title}</div>
                            <ModuleTags
                              modules={task.modules}
                              style={{ marginTop: 4, width: '100%' }}
                              tagStyle={{ fontSize: 11 }}
                            />
                            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                              {task.assigneeId
                                ? memberNameOf(memberNames, task.assigneeId)
                                : t('tasks.unassigned')}
                            </Typography.Text>
                          </Card>
                        ))}
                      </Space>
                    )}
                  </Card>
                )
              })}
            </div>
          </Card>
        )
      })}
    </div>
  )
}
