// 迭代任务看板：按各任务工作流的「当前节点」分列泳道；不同模板的节点名
// 依首次出现顺序并列追加；done 任务归入其模板终态节点列（终态约定在模板
// 节点序最后），cancelled 单独成列，草稿（未转正、无工作流实例）单独成列。
// 并行分支节点天然并列展示。归组规则与纵向列表视图共用（taskLanes.ts）。
import { Card, Empty, Skeleton, Space, Tag, Typography } from 'antd'
import { useNavigate } from 'react-router'
import { memberNameOf, priorityMeta, taskKindMeta } from '../../shared/status'
import type { InstanceView, TaskView } from '../../shared/types'
import { groupTasksByLane, orderedLanes } from './taskLanes'

interface BoardProps {
  tasks: TaskView[]
  /** taskId → 该任务的实例视图（可能未加载完成）。 */
  workflows: Map<string, InstanceView | undefined>
  memberNames: Record<string, string>
  loading: boolean
}

export default function TaskBoard({ tasks, workflows, memberNames, loading }: BoardProps) {
  const navigate = useNavigate()

  if (loading) return <Skeleton active paragraph={{ rows: 6 }} />
  if (tasks.length === 0) {
    return <Empty description="迭代下暂无任务（正式任务须在允许阶段创建；任意阶段可先建草稿）" />
  }

  const laneTitles = orderedLanes(workflows)
  const groups = groupTasksByLane(tasks, workflows)

  return (
    <div style={{ display: 'flex', gap: 8, overflowX: 'auto', alignItems: 'flex-start' }}>
      {laneTitles.map((title) => {
        const items = groups.get(title) ?? []
        return (
          <Card
            key={title}
            size="small"
            title={
              <span style={{ fontSize: 13 }}>
                {title} <Typography.Text type="secondary">· {items.length}</Typography.Text>
              </span>
            }
            style={{ minWidth: 230, flex: '1 1 230px', background: '#fafafa' }}
          >
            {items.length === 0 ? (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                暂无任务
              </Typography.Text>
            ) : (
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                {items.map((t) => (
                  <Card
                    key={t.id}
                    size="small"
                    hoverable
                    onClick={() => navigate(`/tasks/${t.id}`)}
                    styles={{ body: { padding: '8px 12px' } }}
                  >
                    <Space size={6} wrap style={{ marginBottom: 2 }}>
                      <Typography.Text strong style={{ fontSize: 12 }}>
                        {t.draft ? '草稿' : t.number}
                      </Typography.Text>
                      <Tag
                        color={taskKindMeta[t.kind]?.color ?? 'default'}
                        style={{ marginInlineEnd: 0 }}
                      >
                        {taskKindMeta[t.kind]?.label ?? t.kind}
                      </Tag>
                      <Tag
                        color={priorityMeta[t.priority]?.color ?? 'default'}
                        style={{ marginInlineEnd: 0 }}
                      >
                        {priorityMeta[t.priority]?.label ?? t.priority}
                      </Tag>
                    </Space>
                    <div style={{ fontSize: 13 }}>{t.title}</div>
                    {(t.modules ?? []).length > 0 && (
                      <div style={{ marginTop: 4, minWidth: 0 }}>
                        <Tag
                          title={(t.modules ?? []).map((m) => m.path || m.name).join(' / ')}
                          style={{
                            display: 'inline-block',
                            margin: 0,
                            maxWidth: '100%',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            whiteSpace: 'nowrap',
                            verticalAlign: 'bottom',
                            fontSize: 11,
                          }}
                        >
                          {(t.modules ?? []).map((m) => m.name).join('、')}
                        </Tag>
                      </div>
                    )}
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {t.assigneeId ? memberNameOf(memberNames, t.assigneeId) : '未指派'}
                    </Typography.Text>
                  </Card>
                ))}
              </Space>
            )}
          </Card>
        )
      })}
    </div>
  )
}
