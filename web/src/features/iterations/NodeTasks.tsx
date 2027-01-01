// 节点详情页「归属任务」区块：按任务当前阶段（任务工作流当前节点）分组，
// 支持列表 / 卡片两种展示方式切换（偏好按用户持久化）。
import { Card, Empty, List, Skeleton, Space, Tag, Typography } from 'antd'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useIsMobile } from '../../shared/responsive'
import { memberNameOf, metaLabel, priorityMeta, taskKindMeta } from '../../shared/status'
import type { InstanceView, TaskView } from '../../shared/types'
import { ModuleTags } from '../../shared/ui'
import { groupTasksByLane, laneLabel, orderedLanes } from './taskLanes'

interface NodeTasksProps {
  tasks: TaskView[]
  /** taskId → 该任务的实例视图（可能未加载完成）。 */
  workflows: Map<string, InstanceView | undefined>
  memberNames: Record<string, string>
  loading: boolean
  view: 'list' | 'card'
}

export default function NodeTasks({ tasks, workflows, memberNames, loading, view }: NodeTasksProps) {
  const navigate = useNavigate()
  const { t } = useTranslation('iterations')
  const isMobile = useIsMobile()

  if (loading) return <Skeleton active paragraph={{ rows: 4 }} />
  if (tasks.length === 0) {
    return <Empty description={t('currentNode.assignedEmpty')} />
  }

  const groups = groupTasksByLane(tasks, workflows)
  const lanes = orderedLanes(workflows).filter((title) => (groups.get(title)?.length ?? 0) > 0)
  if (lanes.length === 0) {
    return <Empty description={t('tasks.unsynced')} />
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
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
            {view === 'list' ? (
              <List
                size="small"
                bordered
                dataSource={items}
                renderItem={(task) => (
                  <List.Item
                    onClick={() => navigate(`/tasks/${task.id}`)}
                    style={{ cursor: 'pointer' }}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8, width: '100%', minWidth: 0 }}>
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
                        maxWidth={isMobile ? 100 : 200}
                        style={{ flex: '0 1 auto', minWidth: 48, maxWidth: isMobile ? 100 : 200 }}
                        tagStyle={{ fontSize: 11 }}
                      />
                      <Tag
                        color={taskKindMeta[task.kind]?.color ?? 'default'}
                        style={{ marginInlineEnd: 0, flex: '0 0 auto' }}
                      >
                        {metaLabel(t, taskKindMeta, task.kind)}
                      </Tag>
                      {!isMobile && (
                        <Typography.Text
                          type="secondary"
                          style={{ fontSize: 12, flex: '0 0 auto', width: 120, textAlign: 'right' }}
                        >
                          {task.assigneeId
                            ? memberNameOf(memberNames, task.assigneeId)
                            : t('tasks.unassigned')}
                        </Typography.Text>
                      )}
                    </div>
                  </List.Item>
                )}
              />
            ) : (
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                {items.map((task) => (
                  <Card
                    key={task.id}
                    size="small"
                    hoverable
                    onClick={() => navigate(`/tasks/${task.id}`)}
                    style={{ minWidth: 220, flex: '1 1 220px' }}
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
                      {task.assigneeId ? memberNameOf(memberNames, task.assigneeId) : t('tasks.unassigned')}
                    </Typography.Text>
                  </Card>
                ))}
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}
