// 迭代任务列表视图：按阶段（工作流当前节点）纵向分组，与卡片看板共用
// 归组规则（taskLanes.ts）。只展示有任务的阶段，避免空泳道占满整页。
import { Empty, List, Skeleton, Space, Tag, Typography } from 'antd'
import { useNavigate } from 'react-router'
import { useIsMobile } from '../../shared/responsive'
import { memberNameOf, priorityMeta, taskKindMeta } from '../../shared/status'
import type { InstanceView, TaskView } from '../../shared/types'
import { groupTasksByLane, orderedLanes } from './taskLanes'

interface TaskListProps {
  tasks: TaskView[]
  /** taskId → 该任务的实例视图（可能未加载完成）。 */
  workflows: Map<string, InstanceView | undefined>
  memberNames: Record<string, string>
  loading: boolean
}

export default function TaskList({ tasks, workflows, memberNames, loading }: TaskListProps) {
  const navigate = useNavigate()
  // 窄屏不展示负责人（固定 132px 会把标题挤成省略号），标题优先可读。
  const isMobile = useIsMobile()

  if (loading) return <Skeleton active paragraph={{ rows: 6 }} />
  if (tasks.length === 0) {
    return <Empty description="迭代下暂无任务（正式任务须在允许阶段创建；任意阶段可先建草稿）" />
  }

  // 泳道顺序：首个可用模板的节点序优先，其余模板追加未见过的节点名。
  const groups = groupTasksByLane(tasks, workflows)
  const lanes = orderedLanes(workflows).filter((title) => (groups.get(title)?.length ?? 0) > 0)
  if (lanes.length === 0) {
    return <Empty description="任务实例尚未同步，请稍后刷新" />
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
      {lanes.map((title) => {
        const items = groups.get(title) ?? []
        return (
          <div key={title}>
            <Space size={6} style={{ marginBottom: 8 }}>
              <Typography.Text strong>{title}</Typography.Text>
              <Typography.Text type="secondary">· {items.length}</Typography.Text>
            </Space>
            <List
              size="small"
              bordered
              dataSource={items}
              renderItem={(t) => (
                <List.Item
                  onClick={() => navigate(`/tasks/${t.id}`)}
                  style={{ cursor: 'pointer' }}
                >
                  <div style={{ width: '100%', minWidth: 0 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
                      <Typography.Text strong style={{ fontSize: 12, flex: '0 0 auto' }}>
                        {t.draft ? '草稿' : t.number}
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
                        {t.title}
                      </span>
                      {(t.modules ?? []).length > 0 && (
                        <Tag
                          title={(t.modules ?? []).map((m) => m.path || m.name).join(' / ')}
                          style={{
                            marginInlineEnd: 0,
                            flex: '0 1 auto',
                            minWidth: 48,
                            maxWidth: '35%',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            whiteSpace: 'nowrap',
                            fontSize: 11,
                          }}
                        >
                          {(t.modules ?? []).map((m) => m.name).join('、')}
                        </Tag>
                      )}
                      <Tag
                        color={taskKindMeta[t.kind]?.color ?? 'default'}
                        style={{ marginInlineEnd: 0, flex: '0 0 auto' }}
                      >
                        {taskKindMeta[t.kind]?.label ?? t.kind}
                      </Tag>
                      <Tag
                        color={priorityMeta[t.priority]?.color ?? 'default'}
                        style={{ marginInlineEnd: 0, flex: '0 0 auto' }}
                      >
                        {priorityMeta[t.priority]?.label ?? t.priority}
                      </Tag>
                      {!isMobile && (
                        <Typography.Text
                          type="secondary"
                          style={{ fontSize: 12, flex: '0 0 auto', width: 132, textAlign: 'right' }}
                        >
                          {t.assigneeId ? memberNameOf(memberNames, t.assigneeId) : '未指派'}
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
