// 任务详情：基本信息、流程节点（卡片 / 列表）、当前节点操作（材料提交与补挂
// 走弹窗）、成果物列表（各阶段内附本阶段评审记录）、子任务（树形列表 / 卡片）、
// 历史轮次（页面最底部，归档材料回看）。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  App,
  Button,
  Card,
  DatePicker,
  Descriptions,
  Empty,
  Form,
  Input,
  List,
  Modal,
  Popconfirm,
  Segmented,
  Select,
  Skeleton,
  Space,
  Tag,
  TreeSelect,
  Typography,
} from 'antd'
import dayjs from 'dayjs'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'
import { apiDelete, apiGet, apiPatch, apiPost } from '../../shared/api'
import { DocumentPreview, LocalDocumentField } from '../../shared/DocumentField'
import { artifactEditorPath, openEditorWindow, taskDescriptionEditorPath } from '../../shared/documents'
import { Markdown } from '../../shared/markdown'
import { displayModeOptions, useUserPreferences } from '../../shared/preferences'
import {
  ACTIONABLE_STATUSES,
  fmtDate,
  fmtTime,
  memberNameMap,
  memberNameOf,
  metaLabel,
  nextActionStatusMeta,
  nodeStatusMeta,
  priorityMeta,
  taskKindMeta,
  taskStatusMeta,
  TASK_KINDS,
  PRIORITIES,
  userLabel,
} from '../../shared/status'
import { BlockerList, DetailError, PageLoading, moduleTreeData } from '../../shared/ui'
import { TASK_MEMBER_ROLE_OPTIONS, MembersCard } from '../../shared/members'
import type {
  ArtifactRef,
  Blocker,
  CancelRequestView,
  CreateTaskInput,
  DisplayMode,
  InstanceView,
  ListEnvelope,
  IterationMemberView,
  MemberView,
  ModuleView,
  NextActionReport,
  NodeOpResult,
  TaskDetail,
  TaskView,
  WhoamiView,
} from '../../shared/types'
import {
  ArtifactBrowser,
  ArtifactSubmitForm,
  canEditArtifactAs,
  canEditNodeArtifacts,
  useArtifactKindOptions,
} from '../gates/Artifacts'
import {
  ArtifactDocumentModal,
  ArtifactHistoryRounds,
  LedgerArtifactsList,
} from '../gates/CurrentNodePanel'
import { TaskNodeFilesCard } from '../gates/NodeFiles'
import { ReviewActions } from '../gates/ReviewAction'
import TaskTree from './components/TaskTree'

export default function TaskDetailPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('tasks')
  const { prefs, loading: prefsLoading, update } = useUserPreferences()
  // 材料弹窗：同一时刻只开一个（submit：录入并提交；attach：补挂 / 追加）。
  const [material, setMaterial] = useState<{ nodeId: string; mode: 'submit' | 'attach' } | null>(null)
  // 历史轮次回看：归档材料的正文在弹窗里看（与节点详情页同一套组件）。
  const [viewing, setViewing] = useState<ArtifactRef | null>(null)
  // 修改已有材料（仅未审批且无审批记录时）与拷贝驳回轮次的归档文档。
  const [editingArtifact, setEditingArtifact] = useState<ArtifactRef | null>(null)
  const [copyingId, setCopyingId] = useState<string | null>(null)
  // AI 预评审：生成 pre_review 材料后弹窗回看报告正文（与节点详情页同一行为）。
  const [aiPreview, setAiPreview] = useState<{ nodeName: string; content: string } | null>(null)
  const [aiBusyNode, setAiBusyNode] = useState<string | null>(null)

  const taskQuery = useQuery({
    queryKey: ['task', id],
    queryFn: () => apiGet<TaskDetail>(`/tasks/${id}`),
  })
  // 草稿无工作流实例，没有「下一步」。
  const nextQuery = useQuery({
    queryKey: ['next-action', 'task', id],
    queryFn: () => apiGet<NextActionReport>(`/tasks/${id}/next-action`),
    enabled: taskQuery.data != null && !taskQuery.data.draft,
  })

  const productId = taskQuery.data?.productId ?? ''
  const membersQuery = useQuery({
    queryKey: ['members', productId],
    queryFn: () => apiGet<ListEnvelope<MemberView>>(`/products/${productId}/members`),
    enabled: productId !== '',
  })
  // 任务成员只能从所属迭代成员中选择。
  const iterationId = taskQuery.data?.iterationId ?? ''
  const iterationMembersQuery = useQuery({
    queryKey: ['iteration-members', iterationId],
    queryFn: () => apiGet<ListEnvelope<IterationMemberView>>(`/iterations/${iterationId}/members`),
    enabled: iterationId !== '',
  })
  // 所属节点的候选范围：本迭代生命周期流程节点（按模板顺序）。
  const iterationWorkflowQuery = useQuery({
    queryKey: ['iteration-workflow', iterationId],
    queryFn: () => apiGet<InstanceView>(`/iterations/${iterationId}/workflow`),
    enabled: iterationId !== '',
  })
  const memberNames = memberNameMap(membersQuery.data?.items ?? [])
  const { multi: multiKinds } = useArtifactKindOptions()

  // 材料修改入口：当前用户是材料作者 / 产品 owner / admin（后端仍会强制校验）。
  const whoamiQuery = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  const myId = whoamiQuery.data?.user.id ?? ''
  const isAdmin = whoamiQuery.data?.user.roles.includes('admin') ?? false
  const myProductRole =
    (membersQuery.data?.items ?? []).find((m) => m.userId === myId)?.role ?? ''
  // 服务端算好的查看人操作权限（permissions 随任务详情下发）：
  // 只读时隐藏编辑 / 中止 / 拆解 / 成员管理；whoami 拉取期间按只读处理。
  const perms = myId
    ? taskQuery.data?.permissions ?? {
        canEditWorkItem: false,
        canApprove: false,
        canManageMembers: false,
        readOnly: true,
      }
    : { canEditWorkItem: false, canApprove: false, canManageMembers: false, readOnly: true }
  const canManageTaskMembers = perms.canManageMembers
  const memberOptions = (membersQuery.data?.items ?? []).map((m) => ({
    value: m.userId,
    label: userLabel(m),
  }))
  const modulesQuery = useQuery({
    queryKey: ['modules', productId],
    queryFn: () => apiGet<ListEnvelope<ModuleView>>(`/products/${productId}/modules`),
    enabled: productId !== '',
  })

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['task', id] })
    queryClient.invalidateQueries({ queryKey: ['task-workflow', id] })
    queryClient.invalidateQueries({ queryKey: ['next-action', 'task', id] })
    queryClient.invalidateQueries({ queryKey: ['reviews'] })
    queryClient.invalidateQueries({ queryKey: ['tasks'] })
    const itId = taskQuery.data?.iterationId
    if (itId) queryClient.invalidateQueries({ queryKey: ['iteration', itId] })
  }

  const startMut = useMutation({
    mutationFn: (nodeId: string) =>
      apiPost<NodeOpResult>(`/tasks/${id}/steps/start`, { nodeId, expectedVersion: 0 }),
    onSuccess: (res) => {
      message.success(t('detail.nodeStarted', { name: res.node.name }))
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  /** AI 预评审：调平台 BYOK 模型生成 pre_review 材料挂到节点，并弹窗回看报告。 */
  const runPreReview = async (nodeId: string, nodeName: string) => {
    setAiBusyNode(nodeId)
    try {
      const res = await apiPost<{ content: string }>(`/tasks/${id}/ai/pre-review`, { nodeId })
      setAiPreview({ nodeName, content: res.content || t('detail.aiEmptyReport') })
      invalidate()
    } catch (err) {
      if (err instanceof Error) {
        // 未配置大模型时后端返回 503 LLM_NOT_CONFIGURED，消息已含管理员配置引导。
        Modal.error({ title: t('detail.aiUnavailable'), content: err.message })
      }
    } finally {
      setAiBusyNode(null)
    }
  }

  // ---- 拆解 ----
  const [decomposeOpen, setDecomposeOpen] = useState(false)
  const [decomposeForm] = Form.useForm<{ children: CreateTaskInput[] }>()
  const decomposeMut = useMutation({
    mutationFn: (v: { children: CreateTaskInput[] }) =>
      apiPost<ListEnvelope<TaskView>>(`/tasks/${id}/children`, {
        children: v.children.map((c) => ({
          title: c.title,
          description: c.description ?? '',
          kind: c.kind ?? 'dev',
          priority: c.priority ?? 'normal',
          assigneeId: c.assigneeId ?? '',
        })),
      }),
    onSuccess: (res) => {
      message.success(t('detail.decomposed', { count: res.items.length }))
      setDecomposeOpen(false)
      decomposeForm.resetFields()
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  // ---- 转正（草稿） ----
  const promoteMut = useMutation({
    mutationFn: () => apiPost<{ items: TaskView[] }>(`/tasks/${id}/promote`, {}),
    onSuccess: (res) => {
      message.success(t('detail.promoted', { count: res.items.length }))
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  // ---- 中止（正式任务的唯一终止出口） ----
  const [cancelOpen, setCancelOpen] = useState(false)
  const [cancelForm] = Form.useForm<{ reason: string }>()
  const requestCancelMut = useMutation({
    mutationFn: (v: { reason: string }) =>
      apiPost<CancelRequestView>(`/tasks/${id}/cancel-request`, { reason: v.reason }),
    onSuccess: () => {
      message.success(t('detail.cancelRequested'))
      setCancelOpen(false)
      cancelForm.resetFields()
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })
  const [rejectOpen, setRejectOpen] = useState(false)
  const [rejectForm] = Form.useForm<{ comment: string }>()
  const reviewCancelMut = useMutation({
    mutationFn: (v: { decision: string; comment?: string }) =>
      apiPost<CancelRequestView>(`/tasks/${id}/cancel-review`, v),
    onSuccess: (res) => {
      message.success(
        res.status === 'approved' ? t('detail.cancelApproved') : t('detail.cancelRejected'),
      )
      setRejectOpen(false)
      rejectForm.resetFields()
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  // ---- 编辑 / 删除 ----
  const [editOpen, setEditOpen] = useState(false)
  const [editForm] = Form.useForm<{
    title: string
    priority: string
    assigneeId?: string
    moduleIds?: string[]
    iterationNodeId?: string
    range?: [dayjs.Dayjs, dayjs.Dayjs]
  }>()
  const updateMut = useMutation({
    mutationFn: (v: {
      title: string
      priority: string
      assigneeId?: string
      moduleIds?: string[]
      iterationNodeId?: string
      range?: [dayjs.Dayjs, dayjs.Dayjs]
    }) =>
      apiPatch<TaskView>(`/tasks/${id}`, {
        title: v.title,
        priority: v.priority,
        assigneeId: v.assigneeId ?? '',
        moduleIds: v.moduleIds ?? [],
        iterationNodeId: v.iterationNodeId ?? '',
        startsOn: v.range?.[0] ? v.range[0].format('YYYY-MM-DD') : '',
        endsOn: v.range?.[1] ? v.range[1].format('YYYY-MM-DD') : '',
      }),
    onSuccess: () => {
      message.success(t('detail.updated'))
      setEditOpen(false)
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })
  const deleteMut = useMutation({
    mutationFn: () => apiDelete(`/tasks/${id}`),
    onSuccess: () => {
      message.success(t('detail.deleted'))
      const itId = taskQuery.data?.iterationId
      queryClient.invalidateQueries({ queryKey: ['tasks'] })
      if (itId) queryClient.invalidateQueries({ queryKey: ['iteration', itId] })
      navigate(itId ? `/iterations/${itId}` : '/')
    },
    onError: (err: Error) => message.error(err.message),
  })

  if (taskQuery.isError) return <DetailError error={taskQuery.error} />
  if (taskQuery.isPending) return <PageLoading />
  const task = taskQuery.data

  const nodes = task.workflow?.nodes ?? []
  const iterationNodeId = task.iterationNodeId ?? ''
  const iterationNodeName =
    iterationWorkflowQuery.data?.nodes.find((n) => n.id === iterationNodeId)?.name ??
    iterationNodeId
  const actionable = nodes.filter((n) => ACTIONABLE_STATUSES.has(n.status))
  const blockersOf = (nodeId: string): Blocker[] | undefined =>
    (nextQuery.data?.nextActions ?? []).find((a) => a.nodeId === nodeId)?.blockers
  const approvals = task.workflow?.approvals
  const nodeName = (nodeId: string) => nodes.find((n) => n.id === nodeId)?.name ?? nodeId
  const nodeStatusOf = (nodeId: string) => nodes.find((n) => n.id === nodeId)?.status ?? ''
  const me = { userId: myId, isAdmin, productRole: myProductRole }
  const canEditCurrentArtifact = (a: ArtifactRef) =>
    canEditNodeArtifacts(nodeStatusOf(a.nodeId), approvals, a.nodeId) &&
    canEditArtifactAs(a, me)
  // 台账型文档不参与评审轮次：作者 / 产品 owner / admin 可随时修改。
  const canEditLedgerArtifact = (a: ArtifactRef) => canEditArtifactAs(a, me)
  /** 修改材料：inline 正文打开独立编辑窗口（保存即生效）；外部引用仍走弹窗改标题/摘要/外链。 */
  const editArtifact = (a: ArtifactRef) => {
    if (a.provider === 'inline' && a.id) {
      openEditorWindow(artifactEditorPath('task', id, a.id))
      return
    }
    setEditingArtifact(a)
  }
  const roundArtifacts = (task.workflow?.artifacts ?? []).filter((a) => !multiKinds.has(a.kind))

  /** 拷贝驳回轮次的归档文档为当前轮次的新材料（拷贝后可继续编辑）。 */
  const copyArtifact = async (a: ArtifactRef) => {
    if (!a.id) return
    setCopyingId(a.id)
    try {
      await apiPost<NodeOpResult>(`/tasks/${id}/artifacts/${a.id}/copy`, {})
      message.success(t('detail.copied'))
      invalidate()
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setCopyingId(null)
    }
  }

  // 历史轮次：按流程节点分组（阶段顺序同任务流），组内按提交轮次容器展示材料与评审意见。
  const historyNodeIds = (() => {
    const withHistory = new Set<string>()
    for (const h of task.workflow?.artifactHistory ?? []) withHistory.add(h.nodeId)
    for (const a of task.workflow?.approvalHistory ?? []) withHistory.add(a.nodeId)
    const order = [
      ...nodes.map((n) => n.id),
      ...[...withHistory].filter((id) => !nodes.some((n) => n.id === id)),
    ]
    return order.filter((id) => withHistory.has(id))
  })()
  const materialNode = material ? nodes.find((n) => n.id === material.nodeId) : undefined
  const closeMaterial = () => {
    setMaterial(null)
    invalidate()
  }
  const assignee = task.assigneeId ? memberNameOf(memberNames, task.assigneeId) : t('detail.unassigned')
  const cancelReq = task.cancelRequest
  const terminal = task.status === 'done' || task.status === 'cancelled'
  // 返回上一级：有父任务回父任务详情，否则回所属迭代看板。
  const backTarget = task.parentId ? `/tasks/${task.parentId}` : `/iterations/${task.iterationId}`
  const backLabel = task.parentId ? t('detail.backToParent') : t('detail.backToIteration')

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <Card
        title={
          <Button size="small" onClick={() => navigate(backTarget)}>
            {backLabel}
          </Button>
        }
        extra={
          <Space>
            {task.draft && perms.canEditWorkItem && (
              <Popconfirm
                title={t('detail.promoteTitle')}
                description={t('detail.promoteDescription')}
                onConfirm={() => promoteMut.mutate()}
              >
                <Button size="small" type="primary" loading={promoteMut.isPending}>
                  {t('detail.promote')}
                </Button>
              </Popconfirm>
            )}
            {perms.canEditWorkItem && (
              <Button
                size="small"
                onClick={() => {
                  editForm.setFieldsValue({
                    title: task.title,
                    priority: task.priority,
                    assigneeId: task.assigneeId || undefined,
                    moduleIds: (task.modules ?? []).map((m) => m.id),
                    iterationNodeId: task.iterationNodeId || undefined,
                    range:
                      task.startsOn || task.endsOn
                        ? [
                            dayjs(task.startsOn || task.endsOn),
                            dayjs(task.endsOn || task.startsOn),
                          ]
                        : undefined,
                  })
                  setEditOpen(true)
                }}
              >
                {t('common:action.edit')}
              </Button>
            )}
            {perms.canEditWorkItem && (task.draft ? (
              <Popconfirm
                title={t('detail.deleteDraftTitle')}
                description={t('detail.deleteDraftDescription')}
                onConfirm={() => deleteMut.mutate()}
              >
                <Button size="small" danger loading={deleteMut.isPending}>
                  {t('common:action.delete')}
                </Button>
              </Popconfirm>
            ) : !terminal ? (
              <Button size="small" danger onClick={() => setCancelOpen(true)}>
                {t('detail.abort')}
              </Button>
            ) : undefined)}
          </Space>
        }
      >
        <Space direction="vertical" size={6} style={{ width: '100%' }}>
          <Space wrap>
            <Typography.Title level={4} style={{ margin: 0 }}>
              <Tag>{task.draft ? t('common:status.task.draft') : task.number}</Tag>
              {task.title}
            </Typography.Title>
            <Tag color={taskStatusMeta[task.status]?.color}>
              {metaLabel(t, taskStatusMeta, task.status)}
            </Tag>
            {nextQuery.data && (
              <Tag color={nextActionStatusMeta[nextQuery.data.status]?.color}>
                {t('detail.nextAction', {
                  status: metaLabel(t, nextActionStatusMeta, nextQuery.data.status),
                })}
              </Tag>
            )}
          </Space>
          <Descriptions
            size="small"
            column={{ xs: 1, sm: 1, md: 2, lg: 3 }}
            items={[
              {
                key: 'kind',
                label: t('detail.fieldKind'),
                children: metaLabel(t, taskKindMeta, task.kind),
              },
              {
                key: 'priority',
                label: t('detail.fieldPriority'),
                children: metaLabel(t, priorityMeta, task.priority),
              },
              { key: 'assignee', label: t('detail.fieldAssignee'), children: assignee },
              {
                key: 'iteration',
                label: t('detail.fieldIteration'),
                children: (
                  <Typography.Link onClick={() => navigate(`/iterations/${task.iterationId}`)}>
                    {t('detail.openBoard')}
                  </Typography.Link>
                ),
              },
              {
                key: 'iterationNode',
                label: t('detail.fieldIterationNode'),
                children: iterationNodeId ? (
                  <Typography.Link
                    onClick={() =>
                      navigate(`/iterations/${task.iterationId}/node/${iterationNodeId}`)
                    }
                  >
                    {iterationNodeName}
                  </Typography.Link>
                ) : (
                  '—'
                ),
              },
              {
                key: 'workflow',
                label: t('detail.fieldWorkflow'),
                children:
                  task.workflowVersion > 0
                    ? t('workflowOption', {
                        name: task.workflowName,
                        version: task.workflowVersion,
                      })
                    : task.workflowName || task.workflowId,
              },
              {
                key: 'period',
                label: t('detail.fieldPeriod'),
                children:
                  task.startsOn || task.endsOn
                    ? t('detail.periodRange', {
                        start: task.startsOn ? fmtDate(task.startsOn) : t('detail.undetermined'),
                        end: task.endsOn ? fmtDate(task.endsOn) : t('detail.undetermined'),
                      })
                    : '—',
              },
              // 流程记录票：任务在 Redmine 等流程记录系统上的票号与直达链接。
              ...(task.ticket
                ? [
                    {
                      key: 'ticket',
                      label: t('detail.fieldTicket', { provider: task.ticket.provider }),
                      children: task.ticket.url ? (
                        <a href={task.ticket.url} target="_blank" rel="noreferrer">
                          #{task.ticket.externalId}
                        </a>
                      ) : (
                        `#${task.ticket.externalId}`
                      ),
                    },
                  ]
                : []),
              {
                key: 'modules',
                label: t('detail.fieldModules'),
                children: (task.modules ?? []).length
                  ? (task.modules ?? []).map((m) => (
                      <Tag key={m.id} style={{ marginInlineEnd: 4 }}>
                        {m.name}
                      </Tag>
                    ))
                  : '—',
              },
            ]}
          />
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'flex-start',
              gap: 8,
            }}
          >
            <div style={{ flex: 1, minWidth: 0 }}>
              {task.description ? (
                <Markdown text={task.description} />
              ) : (
                <Typography.Text type="secondary">{t('detail.noDescription')}</Typography.Text>
              )}
            </div>
            {perms.canEditWorkItem && (
              <Button
                size="small"
                onClick={() => openEditorWindow(taskDescriptionEditorPath(task.id))}
              >
                {t('detail.editDescription')}
              </Button>
            )}
          </div>
          {task.draft && (
            <Alert
              type="warning"
              showIcon
              message={t('detail.draftTitle')}
              description={t('detail.draftDescription')}
            />
          )}
          {!task.draft && cancelReq && (
            <Alert
              type={cancelReq.status === 'pending' ? 'warning' : cancelReq.status === 'approved' ? 'error' : 'info'}
              showIcon
              message={
                cancelReq.status === 'pending'
                  ? t('detail.cancelPending')
                  : cancelReq.status === 'approved'
                    ? t('detail.cancelApprovedTitle')
                    : t('detail.cancelRejectedTitle')
              }
              description={
                <div>
                  <div>{t('detail.cancelReason', { reason: cancelReq.reason })}</div>
                  {cancelReq.status === 'rejected' && cancelReq.comment && (
                    <div>{t('detail.cancelRejectComment', { comment: cancelReq.comment })}</div>
                  )}
                  {cancelReq.status === 'pending' && (
                    <Space style={{ marginTop: 8 }}>
                      <Button
                        size="small"
                        type="primary"
                        loading={reviewCancelMut.isPending}
                        onClick={() => reviewCancelMut.mutate({ decision: 'approve' })}
                      >
                        {t('detail.approveCancel')}
                      </Button>
                      <Button size="small" danger onClick={() => setRejectOpen(true)}>
                        {t('detail.reject')}
                      </Button>
                    </Space>
                  )}
                </div>
              }
            />
          )}
        </Space>
      </Card>

      <Card
        title={t('detail.nodesTitle')}
        extra={
          <Segmented
            size="small"
            disabled={prefsLoading}
            value={prefs.taskNodeView}
            onChange={(v) => update({ taskNodeView: v as DisplayMode })}
            options={displayModeOptions(t)}
          />
        }
      >
        {task.draft ? (
          <Typography.Text type="secondary">
            {t('detail.nodesDraftHint')}
          </Typography.Text>
        ) : prefsLoading ? (
          <Skeleton active paragraph={{ rows: 2 }} />
        ) : nodes.length === 0 ? (
          <Typography.Text type="secondary">{t('detail.nodesEmpty')}</Typography.Text>
        ) : prefs.taskNodeView === 'list' ? (
          <List
            size="small"
            bordered
            dataSource={nodes}
            renderItem={(n) => {
              const meta = nodeStatusMeta[n.status]
              const active = ACTIONABLE_STATUSES.has(n.status)
              return (
                <List.Item>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 12, width: '100%' }}>
                    <span style={{ flex: '1 1 auto', minWidth: 0, fontSize: 13, fontWeight: active ? 600 : 400 }}>
                      {n.name}
                    </span>
                    <Tag color={meta?.color ?? 'default'} style={{ marginInlineEnd: 0 }}>
                      {metaLabel(t, nodeStatusMeta, n.status)}
                    </Tag>
                    <Space size={16} style={{ flex: '0 0 auto', fontSize: 12, color: '#999' }}>
                      {n.enteredAt && <span>{t('detail.enteredAt', { time: fmtTime(n.enteredAt) })}</span>}
                      {n.completedAt && <span>{t('detail.completedAt', { time: fmtTime(n.completedAt) })}</span>}
                    </Space>
                  </div>
                </List.Item>
              )
            }}
          />
        ) : (
          <div style={{ display: 'flex', gap: 8, overflowX: 'auto' }}>
            {nodes.map((n) => {
              const meta = nodeStatusMeta[n.status]
              const active = ACTIONABLE_STATUSES.has(n.status)
              return (
                <Card
                  key={n.id}
                  size="small"
                  style={{
                    minWidth: 140,
                    flex: '1 1 140px',
                    borderColor: active ? '#1677ff' : undefined,
                  }}
                >
                  <div style={{ fontWeight: active ? 600 : 400, fontSize: 13 }}>{n.name}</div>
                  <Tag color={meta?.color ?? 'default'} style={{ marginTop: 6 }}>
                    {metaLabel(t, nodeStatusMeta, n.status)}
                  </Tag>
                  <div style={{ fontSize: 11, color: '#999', marginTop: 4 }}>
                    {n.enteredAt && <div>{t('detail.enteredAt', { time: fmtTime(n.enteredAt) })}</div>}
                    {n.completedAt && <div>{t('detail.completedAt', { time: fmtTime(n.completedAt) })}</div>}
                  </div>
                </Card>
              )
            })}
          </div>
        )}
      </Card>

      <Card title={t('detail.actionsTitle')}>
        {task.draft ? (
          <Typography.Text type="secondary">
            {t('detail.actionsDraftHint')}
          </Typography.Text>
        ) : actionable.length === 0 ? (
          <Typography.Text type="secondary">
            {terminal ? t('detail.noActionsTerminal') : t('detail.noActionsAvailable')}
          </Typography.Text>
        ) : (
          <Space direction="vertical" size={14} style={{ width: '100%' }}>
            {!perms.canEditWorkItem && !perms.canApprove && (
              <Typography.Text type="secondary">
                {t('detail.readOnlyHint')}
              </Typography.Text>
            )}
            {actionable.map((n) => {
              const meta = nodeStatusMeta[n.status]
              return (
                <div
                  key={n.id}
                  style={{ border: '1px solid #f0f0f0', borderRadius: 6, padding: '10px 12px' }}
                >
                  <Space wrap>
                    <Typography.Text strong>{n.name}</Typography.Text>
                    <Tag color={meta?.color ?? 'default'}>{metaLabel(t, nodeStatusMeta, n.status)}</Tag>
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {n.enteredAt ? t('detail.enteredAt', { time: fmtTime(n.enteredAt) }) : ''}
                      {n.completedAt ? t('detail.completedAtInline', { time: fmtTime(n.completedAt) }) : ''}
                    </Typography.Text>
                  </Space>
                  <BlockerList blockers={blockersOf(n.id)} />
                  <div style={{ marginTop: 8 }}>
                    {n.status === 'ready' && perms.canEditWorkItem && (
                      <Button
                        type="primary"
                        size="small"
                        loading={startMut.isPending}
                        onClick={() => startMut.mutate(n.id)}
                      >
                        {t('detail.startNode')}
                      </Button>
                    )}
                    {(n.status === 'in_progress' || n.status === 'rejected') && perms.canEditWorkItem && (
                      <Space size={8} wrap>
                        <Button
                          type="primary"
                          size="small"
                          onClick={() => setMaterial({ nodeId: n.id, mode: 'submit' })}
                        >
                          {t('detail.submitArtifacts')}
                        </Button>
                        <Button
                          size="small"
                          onClick={() => setMaterial({ nodeId: n.id, mode: 'attach' })}
                        >
                          {t('detail.attachArtifacts')}
                        </Button>
                      </Space>
                    )}
                    {n.status === 'awaiting_review' && (
                      <Space direction="vertical" size={10} style={{ width: '100%' }}>
                        {perms.canApprove && (
                          <ReviewActions scope="task" workItemId={id} nodeId={n.id} onDone={invalidate} />
                        )}
                        {perms.canEditWorkItem && (
                          <Space size={8} wrap>
                            <Button
                              size="small"
                              onClick={() => setMaterial({ nodeId: n.id, mode: 'attach' })}
                            >
                              {t('detail.attachArtifacts')}
                            </Button>
                            <Popconfirm
                              title={t('detail.aiPreReviewConfirmTitle')}
                              description={t('detail.aiPreReviewConfirmDescription')}
                              onConfirm={() => runPreReview(n.id, n.name)}
                            >
                              <Button size="small" loading={aiBusyNode === n.id}>
                                {t('detail.aiPreReview')}
                              </Button>
                            </Popconfirm>
                          </Space>
                        )}
                      </Space>
                    )}
                  </div>
                </div>
              )
            })}
          </Space>
        )}
      </Card>

      {!task.draft && (
        <Card title={t('detail.artifactsTitle')}>
          <ArtifactBrowser
            artifacts={roundArtifacts}
            nodes={task.workflow?.nodes}
            memberNames={memberNames}
            approvals={approvals}
            documentContext={{ scope: 'task', workItemId: id }}
            canEdit={canEditCurrentArtifact}
            onEdit={editArtifact}
          />
        </Card>
      )}

      {!task.draft && (
        <Card title={t('detail.ledgerTitle')}>
          <LedgerArtifactsList
            artifacts={task.workflow?.artifacts}
            nodes={nodes}
            memberNames={memberNames}
            canEdit={canEditLedgerArtifact}
            onEdit={editArtifact}
            onView={setViewing}
          />
        </Card>
      )}

      {!task.draft && (
        <TaskNodeFilesCard
          workItemId={id}
          files={task.workflow?.files}
          nodes={nodes}
          uploadNodeId={actionable[0]?.id}
          canUpload={perms.canEditWorkItem}
          memberNames={memberNames}
          onChanged={invalidate}
        />
      )}

      <MembersCard
        title={t('detail.membersTitle', {
          count: (task.members ?? []).length + (task.assigneeId ? 1 : 0),
        })}
        endpoint={`/tasks/${id}/members`}
        members={task.members ?? []}
        candidateMembers={iterationMembersQuery.data?.items ?? []}
        roleOptions={TASK_MEMBER_ROLE_OPTIONS}
        canManage={canManageTaskMembers}
        onChanged={invalidate}
        assignee={
          task.assigneeId
            ? { userId: task.assigneeId, label: memberNameOf(memberNames, task.assigneeId) }
            : undefined
        }
      />

      <Card
        title={
          prefs.taskSubtaskView === 'list'
            ? t('detail.subtasksListTitle')
            : t('detail.subtasksCardTitle')
        }
        extra={
          <Space>
            <Segmented
              size="small"
              disabled={prefsLoading}
              value={prefs.taskSubtaskView}
              onChange={(v) => update({ taskSubtaskView: v as DisplayMode })}
              options={displayModeOptions(t)}
            />
            {task.kind !== 'bug' && perms.canEditWorkItem && (
              <Button size="small" type="primary" onClick={() => setDecomposeOpen(true)}>
                {t('detail.decompose')}
              </Button>
            )}
          </Space>
        }
      >
        {prefsLoading ? (
          <Skeleton active paragraph={{ rows: 3 }} />
        ) : prefs.taskSubtaskView === 'list' ? (
          <TaskTree
            key={taskQuery.dataUpdatedAt}
            roots={task.children ?? []}
            memberNames={memberNames}
          />
        ) : (task.children ?? []).length === 0 ? (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('detail.noSubtasks')} />
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div
              style={{
                display: 'grid',
                gridTemplateColumns: 'repeat(auto-fill, minmax(240px, 1fr))',
                gap: 12,
              }}
            >
              {(task.children ?? []).map((c) => (
                <Card
                  key={c.id}
                  size="small"
                  hoverable
                  onClick={() => navigate(`/tasks/${c.id}`)}
                  style={{ cursor: 'pointer' }}
                >
                  <Space size={6} wrap style={{ marginBottom: 4 }}>
                    <Typography.Text strong style={{ fontSize: 12 }}>
                      {c.draft ? t('common:status.task.draft') : c.number}
                    </Typography.Text>
                    <Tag color={taskStatusMeta[c.status]?.color} style={{ marginInlineEnd: 0 }}>
                      {metaLabel(t, taskStatusMeta, c.status)}
                    </Tag>
                    <Tag color={taskKindMeta[c.kind]?.color} style={{ marginInlineEnd: 0 }}>
                      {metaLabel(t, taskKindMeta, c.kind)}
                    </Tag>
                    <Tag color={priorityMeta[c.priority]?.color} style={{ marginInlineEnd: 0 }}>
                      {metaLabel(t, priorityMeta, c.priority)}
                    </Tag>
                  </Space>
                  <div style={{ fontSize: 13 }}>{c.title}</div>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {c.assigneeId ? memberNameOf(memberNames, c.assigneeId) : t('detail.unassigned')}
                  </Typography.Text>
                </Card>
              ))}
            </div>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {t('detail.subtasksCardHint')}
            </Typography.Text>
          </div>
        )}
      </Card>

      {historyNodeIds.length > 0 && (
        <Card title={t('detail.historyTitle')}>
          <Space direction="vertical" size={16} style={{ width: '100%' }}>
            {historyNodeIds.map((nodeId) => (
              <div key={nodeId}>
                <Typography.Text strong style={{ fontSize: 13 }}>
                  {nodeName(nodeId)}
                </Typography.Text>
                <div style={{ marginTop: 8 }}>
                  <ArtifactHistoryRounds
                    nodeId={nodeId}
                    artifactHistory={task.workflow?.artifactHistory}
                    approvalHistory={task.workflow?.approvalHistory}
                    memberNames={memberNames}
                    onView={setViewing}
                    onCopy={nodeStatusOf(nodeId) === 'rejected' ? copyArtifact : undefined}
                    copyingId={copyingId}
                  />
                </div>
              </div>
            ))}
          </Space>
        </Card>
      )}

      {/* AI 预评审报告预览：已同时作为 pre_review 材料挂到节点，这里只做事后回看 */}
      <Modal
        open={aiPreview !== null}
        title={t('detail.aiReportTitle', { node: aiPreview?.nodeName ?? '' })}
        onCancel={() => setAiPreview(null)}
        footer={<Button onClick={() => setAiPreview(null)}>{t('common:action.close')}</Button>}
        width={760}
      >
        <div style={{ border: '1px solid #f0f0f0', borderRadius: 6, padding: '10px 14px' }}>
          <Markdown text={aiPreview?.content ?? ''} />
        </div>
      </Modal>

      <Modal
        title={
          material?.mode === 'attach'
            ? t('detail.attachModalTitle', { node: materialNode?.name ?? '' })
            : t('detail.submitModalTitle', { node: materialNode?.name ?? '' })
        }
        open={materialNode !== undefined}
        onCancel={() => setMaterial(null)}
        footer={null}
        width={760}
        destroyOnHidden
      >
        {material && materialNode && (
          <ArtifactSubmitForm
            scope="task"
            workItemId={id}
            nodeId={material.nodeId}
            nodeTitle={materialNode.name}
            mode={material.mode}
            artifacts={task.workflow?.artifacts}
            memberNames={memberNames}
            onDone={closeMaterial}
          />
        )}
      </Modal>

      <Modal
        title={t('detail.editModalTitle', { node: materialNode?.name ?? '' })}
        open={editingArtifact !== null}
        onCancel={() => setEditingArtifact(null)}
        footer={null}
        width={760}
        destroyOnHidden
      >
        {editingArtifact && (
          <ArtifactSubmitForm
            scope="task"
            workItemId={id}
            nodeId={editingArtifact.nodeId}
            nodeTitle={nodeName(editingArtifact.nodeId)}
            mode="edit"
            editing={editingArtifact}
            artifacts={task.workflow?.artifacts}
            memberNames={memberNames}
            onDone={() => {
              setEditingArtifact(null)
              invalidate()
            }}
          />
        )}
      </Modal>

      <Modal
        title={t('detail.decompose')}
        open={decomposeOpen}
        width={640}
        onCancel={() => setDecomposeOpen(false)}
        confirmLoading={decomposeMut.isPending}
        onOk={() => decomposeForm.submit()}
        destroyOnHidden
      >
        <Form
          form={decomposeForm}
          layout="vertical"
          onFinish={(v: { children: CreateTaskInput[] }) => decomposeMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.List name="children" initialValue={[{}]}>
            {(fields, { add, remove }) => (
              <>
                {fields.map((field) => (
                  <Card
                    key={field.key}
                    size="small"
                    title={t('detail.subtaskTitle', { index: field.name + 1 })}
                    extra={
                      fields.length > 1 ? (
                        <Button size="small" type="text" danger onClick={() => remove(field.name)}>
                          {t('common:action.remove')}
                        </Button>
                      ) : undefined
                    }
                    style={{ marginBottom: 8 }}
                  >
                    <Form.Item
                      name={[field.name, 'title']}
                      label={t('detail.fieldTitle')}
                      rules={[{ required: true, message: t('detail.titleRequired') }]}
                    >
                      <Input />
                    </Form.Item>
                    <Form.Item name={[field.name, 'description']} label={t('detail.descriptionOptional')}>
                      <LocalDocumentField
                        title={t('detail.subtaskDescriptionTitle')}
                        context={t('detail.subtaskDescriptionContext', { index: field.name + 1 })}
                        placeholder={t('detail.noDescription')}
                      />
                    </Form.Item>
                    <Space size={12}>
                      <Form.Item name={[field.name, 'kind']} label={t('detail.fieldKind')} initialValue="dev">
                        <Select
                          style={{ width: 120 }}
                          options={TASK_KINDS.filter((k) => k !== 'bug').map((k) => ({
                            value: k,
                            label: metaLabel(t, taskKindMeta, k),
                          }))}
                        />
                      </Form.Item>
                      <Form.Item name={[field.name, 'priority']} label={t('detail.fieldPriority')} initialValue="normal">
                        <Select
                          style={{ width: 120 }}
                          options={PRIORITIES.map((p) => ({
                            value: p,
                            label: metaLabel(t, priorityMeta, p),
                          }))}
                        />
                      </Form.Item>
                      <Form.Item name={[field.name, 'assigneeId']} label={t('detail.assigneeOptional')}>
                        <Select
                          style={{ width: 160 }}
                          allowClear
                          showSearch
                          optionFilterProp="label"
                          placeholder={t('detail.unclaimed')}
                          options={memberOptions}
                        />
                      </Form.Item>
                    </Space>
                  </Card>
                ))}
                <Button type="dashed" onClick={() => add({})} block>
                  {t('detail.addSubtask')}
                </Button>
              </>
            )}
          </Form.List>
        </Form>
      </Modal>

      <Modal
        title={t('detail.cancelRequestTitle')}
        open={cancelOpen}
        onCancel={() => setCancelOpen(false)}
        confirmLoading={requestCancelMut.isPending}
        onOk={() => cancelForm.submit()}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
          {t('detail.cancelRequestHint')}
        </Typography.Paragraph>
        <Form
          form={cancelForm}
          layout="vertical"
          onFinish={(v: { reason: string }) => requestCancelMut.mutate(v)}
        >
          <Form.Item
            name="reason"
            label={t('detail.cancelReasonLabel')}
            rules={[{ required: true, message: t('detail.cancelReasonRequired') }]}
          >
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('detail.rejectCancelTitle')}
        open={rejectOpen}
        onCancel={() => setRejectOpen(false)}
        confirmLoading={reviewCancelMut.isPending}
        onOk={() => rejectForm.submit()}
        destroyOnHidden
      >
        <Form
          form={rejectForm}
          layout="vertical"
          onFinish={(v: { comment: string }) => reviewCancelMut.mutate({ decision: 'reject', comment: v.comment })}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="comment"
            label={t('detail.rejectReasonLabel')}
            rules={[{ required: true, message: t('detail.rejectReasonRequired') }]}
          >
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('detail.editTitle')}
        open={editOpen}
        onCancel={() => setEditOpen(false)}
        confirmLoading={updateMut.isPending}
        onOk={() => editForm.submit()}
        destroyOnHidden
      >
        <Form
          form={editForm}
          layout="vertical"
          onFinish={(v: {
            title: string
            priority: string
            assigneeId?: string
            moduleIds?: string[]
            iterationNodeId?: string
            range?: [dayjs.Dayjs, dayjs.Dayjs]
          }) => updateMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="title"
            label={t('detail.fieldTitle')}
            rules={[{ required: true, message: t('detail.titleRequired') }]}
          >
            <Input />
          </Form.Item>
          <Form.Item label={t('detail.fieldDescription')}>
            <Space direction="vertical" size={8} style={{ width: '100%' }}>
              <DocumentPreview value={task.description} placeholder={t('detail.noDescription')} />
              <Button
                size="small"
                onClick={() => openEditorWindow(taskDescriptionEditorPath(task.id))}
              >
                {t('detail.editInWindow')}
              </Button>
            </Space>
          </Form.Item>
          <Form.Item name="priority" label={t('detail.fieldPriority')}>
            <Select
              style={{ width: 160 }}
              options={PRIORITIES.map((p) => ({ value: p, label: metaLabel(t, priorityMeta, p) }))}
            />
          </Form.Item>
          <Form.Item name="assigneeId" label={t('detail.fieldAssignee')}>
            <Select
              style={{ width: 220 }}
              allowClear
              showSearch
              optionFilterProp="label"
              placeholder={t('detail.unclaimed')}
              options={memberOptions}
            />
          </Form.Item>
          <Form.Item name="moduleIds" label={t('detail.fieldModules')}>
            <TreeSelect
              multiple
              allowClear
              treeDefaultExpandAll
              placeholder={t('detail.noModules')}
              style={{ width: '100%' }}
              treeData={moduleTreeData(modulesQuery.data?.items ?? [])}
            />
          </Form.Item>
          <Form.Item
            name="iterationNodeId"
            label={t('detail.fieldIterationNode')}
            extra={t('detail.iterationNodeExtra')}
          >
            <Select
              style={{ width: 220 }}
              allowClear
              placeholder={t('detail.iterationNodePlaceholder')}
              options={(iterationWorkflowQuery.data?.nodes ?? []).map((n) => ({
                value: n.id,
                label: n.name,
              }))}
            />
          </Form.Item>
          <Form.Item name="range" label={t('detail.rangeLabel')}>
            <DatePicker.RangePicker style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      <ArtifactDocumentModal
        artifact={viewing}
        memberNames={memberNames}
        documentContext={{ scope: 'task', workItemId: id }}
        onClose={() => setViewing(null)}
      />
    </div>
  )
}
