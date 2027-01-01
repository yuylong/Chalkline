// 迭代任务列表视图：一级按「所属节点」（迭代生命周期节点）纵向分组，组内二级按阶段
// （任务工作流当前节点）分组，与卡片看板共用归组规则（taskLanes.ts）。只展示有任务的
// 分组，避免空组占满整页；未归属任何节点的任务单独成组（殿后）。
import { Card, Empty, List, Skeleton, Space, Tag, Typography } from 'antd'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useIsMobile } from '../../shared/responsive'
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

interface TaskListProps {
  tasks: TaskView[]
  /** taskId → 该任务的实例视图（可能未加载完成）。 */
  workflows: Map<string, InstanceView | undefined>
  /** 迭代生命周期实例视图：一级分组（所属节点）的名称与顺序来源。 */
  iterationWorkflow?: InstanceView
  memberNames: Record<string, string>
  loading: boolean
}

export default function TaskList({ tasks, workflows, iterationWorkflow, memberNames, loading }: TaskListProps) {
  const navigate = useNavigate()
  const { t } = useTranslation('iterations')
  // 窄屏不展示负责人（固定 132px 会把标题挤成省略号），标题优先可读。
  const isMobile = useIsMobile()

  if (loading) return <Skeleton active paragraph={{ rows: 6 }} />
  if (tasks.length === 0) {
    return <Empty description={t('tasks.empty')} />
  }

  const nodeGroups = groupTasksByIterationNode(tasks, iterationWorkflow)
  const nodeOrder = orderedIterationNodeGroups(nodeGroups, iterationWorkflow)
  const allLanes = orderedLanes(workflows)
  if (nodeOrder.length === 0) {
    return <Empty description={t('tasks.unsynced')} />
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
      {nodeOrder.map((nodeKey) => {
        const nodeTasks = nodeGroups.get(nodeKey) ?? []
        const groups = groupTasksByLane(nodeTasks, workflows)
        const lanes = allLanes.filter((title) => (groups.get(title)?.length ?? 0) > 0)
        return (
          <Card
            key={nodeKey}
            size="small"
            styles={{ header: { background: '#f0f5ff' } }}
            title={
              <Space size={6}>
                <Typography.Text strong style={{ fontSize: 14 }}>
                  {iterationNodeGroupLabel(t, nodeKey, iterationWorkflow)}
                </Typography.Text>
                <Typography.Text type="secondary">· {nodeTasks.length}</Typography.Text>
              </Space>
            }
          >
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              {lanes.map((title) => {
                const items = groups.get(title) ?? []
                return (
                  <div key={title}>
                    <Space size={6} style={{ marginBottom: 6 }}>
                      <Typography.Text strong style={{ fontSize: 13 }}>
                        {laneLabel(t, title)}
                      </Typography.Text>
                      <Typography.Text type="secondary">· {items.length}</Typography.Text>
                    </Space>
                    <List
                      size="small"
                      bordered
                      dataSource={items}
                      renderItem={(task) => (
                        <List.Item
                          onClick={() => navigate(`/tasks/${task.id}`)}
                          style={{ cursor: 'pointer' }}
                        >
                          <div style={{ width: '100%', minWidth: 0 }}>
                            <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
                              <Typography.Text strong style={{ fontSize: 12, flex: '0 0 auto' }}>
                                {task.draft ? t('tasks.draft') : task.number}
                              </Typography.Text>
                              <span
                                style={{
                                  flex: '1 1 auto',
                                  minWidth: 0,
                                  overflow: 'hidden',
                                  textOverflow: 'ellipsis',
                                  whiteSpace: 'nowrap',
                                }}
                              >
                                {task.title}
                              </span>
                              <ModuleTags
                                modules={task.modules}
                                maxWidth={isMobile ? 120 : 220}
                                style={{ flex: '0 1 auto', minWidth: 48, maxWidth: isMobile ? 120 : 220 }}
                                tagStyle={{ fontSize: 11 }}
                              />
                              <Tag
                                color={taskKindMeta[task.kind]?.color ?? 'default'}
                                style={{ marginInlineEnd: 0, flex: '0 0 auto' }}
                              >
                                {metaLabel(t, taskKindMeta, task.kind)}
                              </Tag>
                              <Tag
                                color={priorityMeta[task.priority]?.color ?? 'default'}
                                style={{ marginInlineEnd: 0, flex: '0 0 auto' }}
                              >
                                {metaLabel(t, priorityMeta, task.priority)}
                              </Tag>
                              {!isMobile && (
                                <Typography.Text
                                  type="secondary"
                                  style={{ fontSize: 12, flex: '0 0 auto', width: 132, textAlign: 'right' }}
                                >
                                  {task.assigneeId
                                    ? memberNameOf(memberNames, task.assigneeId)
                                    : t('tasks.unassigned')}
                                </Typography.Text>
                              )}
                            </div>
                          </div>
                        </List.Item>
                      )}
                    />
                  </div>
                )
              })}
            </div>
          </Card>
        )
      })}
    </div>
  )
}
