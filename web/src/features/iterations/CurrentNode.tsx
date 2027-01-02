// 节点详情页（从迭代页「阶段泳道」或「当前节点摘要」点入，路由
// /iterations/:id/node/:nodeId）：顶部保留节点概要（返回迭代页、节点名、状态、
// 所属迭代、进入/完成时间）与节点操作（开始 / 录入提交 / 评审），全局可见；
// 主体按题签拆分——当前文档（阻塞项、评审意见、成果物列表、台账、节点文件）、
// 任务（归属到本节点的任务）、历史轮次（成果物历史与评审历史）。
// 题签走下级路径（/iterations/:id/node/:nodeId/doc|tasks|history），不带子路径 = 当前文档。
// 「返回迭代页」回到来源页（首页或迭代详情页，跳转时带上 from；直接打开
// URL 时回退到迭代详情页）。
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Card, Result, Segmented, Space, Tag, Typography } from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useLocation, useNavigate, useParams } from 'react-router'
import { apiGet, apiPost } from '../../shared/api'
import { displayModeOptions, useUserPreferences } from '../../shared/preferences'
import { fmtTime, memberNameMap, metaLabel, nodeStatusMeta, userLabel } from '../../shared/status'
import { DetailError, PageLoading } from '../../shared/ui'
import type {
  ArtifactRef,
  DisplayMode,
  InstanceView,
  IterationDetail,
  ListEnvelope,
  MemberView,
  NextActionReport,
  NodeOpResult,
  TaskView,
  WhoamiView,
} from '../../shared/types'
import { CurrentNodeDetail, type NodeDetailTab } from '../gates/CurrentNodePanel'
import CreateTaskModal from './CreateTaskModal'
import NodeTasks from './NodeTasks'

/** 节点详情题签：下级路径即题签 key（/doc、/tasks、/history），不带子路径 = 当前文档。 */
const NODE_DETAIL_TABS: readonly NodeDetailTab[] = ['doc', 'tasks', 'history']
const isNodeDetailTab = (value: string): value is NodeDetailTab =>
  (NODE_DETAIL_TABS as readonly string[]).includes(value)

export default function IterationCurrentNodeRoute() {
  const { id = '', nodeId = '', tab = '' } = useParams()
  // 非法题签路径回到默认入口。
  if (tab !== '' && !isNodeDetailTab(tab)) {
    return <Navigate to={`/iterations/${id}/node/${nodeId}`} replace />
  }
  return <IterationCurrentNodePage tab={tab === '' ? 'doc' : tab} />
}

function IterationCurrentNodePage({ tab }: { tab: NodeDetailTab }) {
  const { id = '', nodeId = '' } = useParams()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('iterations')
  const { prefs, loading: prefsLoading, update } = useUserPreferences()
  // 节点详情页新建任务：所属节点默认预选当前节点。
  const [taskOpen, setTaskOpen] = useState(false)

  const from = (location.state as { from?: string } | null)?.from
  const goBack = () => navigate(from ?? `/iterations/${id}`)
  // 题签走下级路径（与迭代详情页一致），切换时保留来源页状态供「返回迭代页」使用。
  const changeTab = (key: NodeDetailTab) =>
    navigate(`/iterations/${id}/node/${nodeId}/${key}`, { state: location.state })

  // 查询键与迭代页一致，共享缓存与失效。
  const itQuery = useQuery({
    queryKey: ['iteration', id],
    queryFn: () => apiGet<IterationDetail>(`/iterations/${id}`),
  })
  const wfQuery = useQuery({
    queryKey: ['iteration-workflow', id],
    queryFn: () => apiGet<InstanceView>(`/iterations/${id}/workflow`),
  })
  const nextQuery = useQuery({
    queryKey: ['next-action', 'iteration', id],
    queryFn: () => apiGet<NextActionReport>(`/iterations/${id}/next-action`),
  })
  // 归属任务区块：任务列表与任务工作流实例（查询键与迭代页 / 任务详情页一致，共享缓存）。
  const tasksQuery = useQuery({
    queryKey: ['tasks', id],
    queryFn: () => apiGet<ListEnvelope<TaskView>>(`/tasks?iterationId=${encodeURIComponent(id)}`),
  })
  const assignedTasks = (tasksQuery.data?.items ?? []).filter((task) => task.iterationNodeId === nodeId)
  const taskWfQueries = useQueries({
    queries: assignedTasks.map((task) => ({
      queryKey: ['task-workflow', task.id],
      queryFn: () => apiGet<InstanceView>(`/tasks/${task.id}/workflow`),
      enabled: !task.draft,
    })),
  })
  const taskWfLoading = taskWfQueries.some((q) => q.isLoading)
  const taskWfMap = new Map<string, InstanceView | undefined>()
  assignedTasks.forEach((task, i) => taskWfMap.set(task.id, taskWfQueries[i].data))
  // 评审人 / 提交人展示用：产品成员名映射（查询键与迭代页一致，共享缓存）。
  const productId = itQuery.data?.productId ?? ''
  const membersQuery = useQuery({
    queryKey: ['members', productId],
    queryFn: () => apiGet<ListEnvelope<MemberView>>(`/products/${productId}/members`),
    enabled: productId !== '',
  })
  const memberNames = memberNameMap(membersQuery.data?.items ?? [])
  const taskMemberOptions = (membersQuery.data?.items ?? []).map((m) => ({
    value: m.userId,
    label: userLabel(m),
  }))
  // 材料修改入口：当前用户是材料作者 / 产品 owner / admin（后端仍会强制校验）。
  const whoamiQuery = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  const myId = whoamiQuery.data?.user.id ?? ''
  const isAdmin = whoamiQuery.data?.user.roles.includes('admin') ?? false
  const myProductRole =
    (membersQuery.data?.items ?? []).find((m) => m.userId === myId)?.role ?? ''
  // 服务端算好的查看人操作权限：只读时隐藏开始 / 提交 / 审批按钮（后端仍强制校验）。
  const perms = myId
    ? itQuery.data?.permissions ?? {
        canEditWorkItem: false,
        canApprove: false,
        canManageMembers: false,
        readOnly: true,
      }
    : { canEditWorkItem: false, canApprove: false, canManageMembers: false, readOnly: true }
  const canEditArtifact = (a: ArtifactRef) =>
    (!!myId && a.submittedBy === myId) || isAdmin || myProductRole === 'owner'

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['iteration', id] })
    queryClient.invalidateQueries({ queryKey: ['iteration-workflow', id] })
    queryClient.invalidateQueries({ queryKey: ['next-action', 'iteration', id] })
    queryClient.invalidateQueries({ queryKey: ['tasks', id] })
    queryClient.invalidateQueries({ queryKey: ['reviews'] })
  }

  const startMut = useMutation({
    mutationFn: () =>
      apiPost<NodeOpResult>(`/iterations/${id}/steps/start`, { nodeId, expectedVersion: 0 }),
    onSuccess: (res) => {
      message.success(t('currentNode.started', { name: res.node.name }))
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  if (itQuery.isError) return <DetailError error={itQuery.error} />
  if (wfQuery.isError) return <DetailError error={wfQuery.error} />
  if (itQuery.isPending || wfQuery.isPending) return <PageLoading />

  const node = wfQuery.data.nodes.find((n) => n.id === nodeId)
  if (!node) {
    return (
      <Result
        status="404"
        title={t('currentNode.notFoundTitle')}
        subTitle={t('currentNode.notFoundSubTitle')}
        extra={
          <Button type="primary" onClick={goBack}>
            {t('currentNode.backToIteration')}
          </Button>
        }
      />
    )
  }

  const it = itQuery.data
  const meta = nodeStatusMeta[node.status]
  const blockers = (nextQuery.data?.nextActions ?? []).find((a) => a.nodeId === nodeId)?.blockers
  const assignedBlocker = blockers?.find((b) => b.type === 'assigned_tasks_not_done')
  // 「任务」题签：归属到本节点的任务（按阶段分组、列表/卡片切换、新建任务）。
  const assignedTasksSection = (
    <Card
      title={t('currentNode.assignedTitle', { count: assignedTasks.length })}
      extra={
        <Space>
          <Segmented
            size="small"
            disabled={prefsLoading}
            value={prefs.iterationNodeTaskView}
            onChange={(v) => update({ iterationNodeTaskView: v as DisplayMode })}
            options={displayModeOptions(t)}
          />
          {perms.canEditWorkItem && (
            <Button
              size="small"
              type="primary"
              onClick={() => setTaskOpen(true)}
              disabled={wfQuery.data?.terminal != null}
              title={wfQuery.data?.terminal ? t('detail.tasks.terminalHint') : undefined}
            >
              {t('detail.tasks.createTask')}
            </Button>
          )}
        </Space>
      }
    >
      <NodeTasks
        tasks={assignedTasks}
        workflows={taskWfMap}
        memberNames={memberNames}
        loading={tasksQuery.isLoading || taskWfLoading}
        view={prefs.iterationNodeTaskView}
      />
    </Card>
  )

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <CurrentNodeDetail
        scope="iteration"
        workItemId={id}
        node={node}
        artifacts={wfQuery.data.artifacts}
        approvals={wfQuery.data.approvals}
        artifactHistory={wfQuery.data.artifactHistory}
        approvalHistory={wfQuery.data.approvalHistory}
        files={wfQuery.data.files}
        blockers={blockers}
        memberNames={memberNames}
        canEditArtifact={canEditArtifact}
        canEditWorkItem={perms.canEditWorkItem}
        canApprove={perms.canApprove}
        onStart={node.status === 'ready' && perms.canEditWorkItem ? () => startMut.mutate() : undefined}
        starting={startMut.isPending}
        onDone={invalidate}
        tabs={{
          active: tab,
          onChange: changeTab,
          header: (
            <>
              <Space wrap>
                <Button onClick={goBack}>← {t('currentNode.backToIteration')}</Button>
                <Typography.Title level={4} style={{ margin: 0 }}>
                  {node.name}
                </Typography.Title>
                <Tag color={meta?.color ?? 'default'}>{metaLabel(t, nodeStatusMeta, node.status)}</Tag>
              </Space>
              <Typography.Text type="secondary">
                {t('currentNode.iterationInfo', { number: it.number, name: it.name })}
                {node.enteredAt ? ` · ${t('currentNode.enteredAt', { time: fmtTime(node.enteredAt) })}` : ''}
                {node.completedAt ? ` · ${t('currentNode.completedAt', { time: fmtTime(node.completedAt) })}` : ''}
              </Typography.Text>
            </>
          ),
          docNotice: assignedBlocker && (
            <Alert
              type="warning"
              showIcon
              message={
                <Space size={4} wrap>
                  <span>{t('currentNode.assignedBlockedAlert', { count: assignedBlocker.count ?? 0 })}</span>
                  <Typography.Link onClick={() => changeTab('tasks')}>
                    {t('currentNode.viewAssignedTasks')}
                  </Typography.Link>
                </Space>
              }
            />
          ),
          tasks: assignedTasksSection,
        }}
      />

      <CreateTaskModal
        open={taskOpen}
        iterationId={id}
        iterationName={it.name}
        productId={it.productId}
        memberOptions={taskMemberOptions}
        iterationNodes={wfQuery.data.nodes}
        defaultIterationNodeId={nodeId}
        onClose={() => setTaskOpen(false)}
      />
    </div>
  )
}
