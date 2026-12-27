// 迭代任务列表视图：按阶段（工作流当前节点）纵向分组，与卡片看板共用
// 归组规则（taskLanes.ts）。只展示有任务的阶段，避免空泳道占满整页。
import { Empty, List, Skeleton, Space, Tag, Typography } from 'antd'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useIsMobile } from '../../shared/responsive'
import { memberNameOf, metaLabel, priorityMeta, taskKindMeta } from '../../shared/status'
import type { InstanceView, TaskView } from '../../shared/types'
import { ModuleTags } from '../../shared/ui'
import { groupTasksByLane, laneLabel, orderedLanes } from './taskLanes'

interface TaskListProps {
  tasks: TaskView[]
  /** taskId → 该任务的实例视图（可能未加载完成）。 */
  workflows: Map<string, InstanceView | undefined>
  memberNames: Record<string, string>
  loading: boolean
}

export default function TaskList({ tasks, workflows, memberNames, loading }: TaskListProps) {
  const navigate = useNavigate()
  const { t } = useTranslation('iterations')
  // 窄屏不展示负责人（固定 132px 会把标题挤成省略号），标题优先可读。
  const isMobile = useIsMobile()

  if (loading) return <Skeleton active paragraph={{ rows: 6 }} />
  if (tasks.length === 0) {
    return <Empty description={t('tasks.empty')} />
  }

  // 泳道顺序：首个可用模板的节点序优先，其余模板追加未见过的节点名。
  const groups = groupTasksByLane(tasks, workflows)
  const lanes = orderedLanes(workflows).filter((title) => (groups.get(title)?.length ?? 0) > 0)
  if (lanes.length === 0) {
    return <Empty description={t('tasks.unsynced')} />
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
      {lanes.map((title) => {
        const items = groups.get(title) ?? []
        return (
          <div key={title}>
            <Space size={6} style={{ marginBottom: 8 }}>
              <Typography.Text strong>{laneLabel(t, title)}</Typography.Text>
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
                          {task.assigneeId ? memberNameOf(memberNames, task.assigneeId) : t('tasks.unassigned')}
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
  )
}
