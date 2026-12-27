// 审批队列：待我确认的门禁，10 秒轮询；每条可「查看成果物」「通过」或
// 「驳回（必填理由）」。操作后由 ReviewActions 统一失效相关缓存。
import { useQuery } from '@tanstack/react-query'
import { Button, Card, Progress, Space, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { apiGet } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { ListEnvelope, PendingReviewView } from '../../shared/types'
import { ReviewActions } from '../gates/ReviewAction'
import { WorkItemArtifactsModal } from '../gates/Artifacts'

const REVIEW_POLL_MS = 10_000

export default function ReviewQueue() {
  const navigate = useNavigate()
  const { t } = useTranslation('gates')
  const [artifactTarget, setArtifactTarget] = useState<PendingReviewView | null>(null)
  const { data, isPending, isError, error } = useQuery({
    queryKey: ['reviews', 'pending'],
    queryFn: () => apiGet<ListEnvelope<PendingReviewView>>('/reviews/pending'),
    refetchInterval: REVIEW_POLL_MS,
  })

  return (
    <Card
      title={t('queue.title')}
      extra={<Typography.Text type="secondary">{t('queue.autoRefresh')}</Typography.Text>}
    >
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Table<PendingReviewView>
          rowKey={(r) => `${r.workItemType}-${r.workItemId}-${r.nodeId}`}
          loading={isPending}
          scroll={{ x: 'max-content' }}
          dataSource={data?.items ?? []}
          pagination={false}
          locale={{ emptyText: t('queue.empty') }}
          columns={[
            {
              title: t('queue.colType'),
              dataIndex: 'workItemType',
              width: 80,
              render: (v: string) => (
                <Tag color={v === 'task' ? 'blue' : 'purple'}>
                  {v === 'task' ? t('scope.task') : t('scope.iteration')}
                </Tag>
              ),
            },
            {
              title: t('queue.colWorkItem'),
              dataIndex: 'title',
              render: (_, r) => (
                <Typography.Link
                  onClick={() =>
                    navigate(r.workItemType === 'task' ? `/tasks/${r.workItemId}` : `/iterations/${r.workItemId}`)
                  }
                >
                  {r.title}
                </Typography.Link>
              ),
            },
            { title: t('queue.colNode'), dataIndex: 'nodeName', width: 150 },
            {
              title: t('queue.colProgress'),
              key: 'progress',
              width: 180,
              render: (_, r) => (
                <Progress
                  percent={r.approvalsNeeded > 0 ? Math.round((100 * r.currentApprovals) / r.approvalsNeeded) : 0}
                  size="small"
                  format={() => `${r.currentApprovals}/${r.approvalsNeeded}`}
                />
              ),
            },
            {
              title: t('queue.colRoles'),
              dataIndex: 'roles',
              width: 150,
              render: (v: string[]) => v.join(' / '),
            },
            {
              title: t('queue.colWaiting'),
              key: 'waiting',
              width: 130,
              render: (_, r) =>
                r.overdue ? (
                  <Tag color="red">{t('queue.overdue')}</Tag>
                ) : r.awaitingSince ? (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {fmtTime(r.awaitingSince)}
                  </Typography.Text>
                ) : (
                  '—'
                ),
            },
            {
              title: t('queue.colActions'),
              key: 'op',
              width: 300,
              render: (_, r) => (
                <Space>
                  <Button size="small" onClick={() => setArtifactTarget(r)}>
                    {t('queue.viewArtifacts')}
                  </Button>
                  <ReviewActions
                    scope={r.workItemType === 'task' ? 'task' : 'iteration'}
                    workItemId={r.workItemId}
                    nodeId={r.nodeId}
                  />
                </Space>
              ),
            },
          ]}
        />
      )}
      <WorkItemArtifactsModal
        workItemType={artifactTarget?.workItemType ?? 'task'}
        workItemId={artifactTarget?.workItemId ?? ''}
        focusNodeId={artifactTarget?.nodeId}
        open={artifactTarget !== null}
        onClose={() => setArtifactTarget(null)}
      />
    </Card>
  )
}
