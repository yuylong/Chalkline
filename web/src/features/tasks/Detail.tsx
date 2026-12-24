// 任务详情：基本信息、流程节点（卡片 / 列表）、当前节点操作（材料提交与补挂
// 走弹窗）、成果物列表、子任务（树形列表 / 卡片）、历史轮次（页面最底部，归档材料回看）。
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
  Timeline,
  TreeSelect,
  Typography,
} from 'antd'
import dayjs from 'dayjs'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { apiDelete, apiGet, apiPatch, apiPost } from '../../shared/api'
import { Markdown } from '../../shared/markdown'
import { DISPLAY_MODE_OPTIONS, useUserPreferences } from '../../shared/preferences'
import {
  ACTIONABLE_STATUSES,
  fmtDate,
  fmtTime,
  memberNameMap,
  memberNameOf,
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
import { NodeFilesPanel } from '../gates/NodeFiles'
import { ReviewActions } from '../gates/ReviewAction'
import TaskTree from './components/TaskTree'

export default function TaskDetailPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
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
      message.success(`节点「${res.node.name}」已开始`)
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  /** AI 预评审：调平台 BYOK 模型生成 pre_review 材料挂到节点，并弹窗回看报告。 */
  const runPreReview = async (nodeId: string, nodeName: string) => {
    setAiBusyNode(nodeId)
    try {
      const res = await apiPost<{ content: string }>(`/tasks/${id}/ai/pre-review`, { nodeId })
      setAiPreview({ nodeName, content: res.content || '（模型返回空报告）' })
      invalidate()
    } catch (err) {
      if (err instanceof Error) {
        // 未配置大模型时后端返回 503 LLM_NOT_CONFIGURED，消息已含管理员配置引导。
        Modal.error({ title: 'AI 预评审不可用', content: err.message })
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
      message.success(`已拆解出 ${res.items.length} 个子任务`)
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
      message.success(`已转正 ${res.items.length} 个任务（编号已分配，进入正式流程）`)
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
      message.success('中止请求已提交，等待产品 owner / pm 审批')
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
      message.success(res.status === 'approved' ? '已批准中止，任务转为已取消' : '已驳回中止请求')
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
    description: string
    priority: string
    assigneeId?: string
    moduleIds?: string[]
    range?: [dayjs.Dayjs, dayjs.Dayjs]
  }>()
  const updateMut = useMutation({
    mutationFn: (v: {
      title: string
      description: string
      priority: string
      assigneeId?: string
      moduleIds?: string[]
      range?: [dayjs.Dayjs, dayjs.Dayjs]
    }) =>
      apiPatch<TaskView>(`/tasks/${id}`, {
        title: v.title,
        description: v.description,
        priority: v.priority,
        assigneeId: v.assigneeId ?? '',
        moduleIds: v.moduleIds ?? [],
        startsOn: v.range?.[0] ? v.range[0].format('YYYY-MM-DD') : '',
        endsOn: v.range?.[1] ? v.range[1].format('YYYY-MM-DD') : '',
      }),
    onSuccess: () => {
      message.success('任务已更新')
      setEditOpen(false)
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })
  const deleteMut = useMutation({
    mutationFn: () => apiDelete(`/tasks/${id}`),
    onSuccess: () => {
      message.success('任务已删除')
      const itId = taskQuery.data?.iterationId
      queryClient.invalidateQueries({ queryKey: ['tasks'] })
      if (itId) queryClient.invalidateQueries({ queryKey: ['iteration', itId] })
      navigate(itId ? `/iterations/${itId}` : '/')
    },
    onError: (err: Error) => message.error(err.message),
  })

  if (taskQuery.isError) return <DetailError error={taskQuery.error} />
  if (taskQuery.isPending) return <PageLoading />
  const t = taskQuery.data

  const nodes = t.workflow?.nodes ?? []
  const actionable = nodes.filter((n) => ACTIONABLE_STATUSES.has(n.status))
  const blockersOf = (nodeId: string): Blocker[] | undefined =>
    nextQuery.data?.nextActions.find((a) => a.nodeId === nodeId)?.blockers
  const approvals = t.workflow?.approvals
  const nodeName = (nodeId: string) => nodes.find((n) => n.id === nodeId)?.name ?? nodeId
  const nodeStatusOf = (nodeId: string) => nodes.find((n) => n.id === nodeId)?.status ?? ''
  const me = { userId: myId, isAdmin, productRole: myProductRole }
  const canEditCurrentArtifact = (a: ArtifactRef) =>
    canEditNodeArtifacts(nodeStatusOf(a.nodeId), approvals, a.nodeId) &&
    canEditArtifactAs(a, me)
  // 台账型文档不参与评审轮次：作者 / 产品 owner / admin 可随时修改。
  const canEditLedgerArtifact = (a: ArtifactRef) => canEditArtifactAs(a, me)
  const roundArtifacts = (t.workflow?.artifacts ?? []).filter((a) => !multiKinds.has(a.kind))

  /** 拷贝驳回轮次的归档文档为当前轮次的新材料（拷贝后可继续编辑）。 */
  const copyArtifact = async (a: ArtifactRef) => {
    if (!a.id) return
    setCopyingId(a.id)
    try {
      await apiPost<NodeOpResult>(`/tasks/${id}/artifacts/${a.id}/copy`, {})
      message.success('已拷贝文档，可在成果物列表中点「编辑」修改')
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
    for (const h of t.workflow?.artifactHistory ?? []) withHistory.add(h.nodeId)
    for (const a of t.workflow?.approvalHistory ?? []) withHistory.add(a.nodeId)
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
  const assignee = t.assigneeId ? memberNameOf(memberNames, t.assigneeId) : '未指派'
  const cancelReq = t.cancelRequest
  const terminal = t.status === 'done' || t.status === 'cancelled'
  // 返回上一级：有父任务回父任务详情，否则回所属迭代看板。
  const backTarget = t.parentId ? `/tasks/${t.parentId}` : `/iterations/${t.iterationId}`
  const backLabel = t.parentId ? '← 返回上一级任务' : '← 返回迭代页'

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <Card
        extra={
          <Space>
            {t.draft && perms.canEditWorkItem && (
              <Popconfirm
                title="转正为正式任务？"
                description="整棵草稿子树一并转正；当前阶段须允许子树内全部任务类型"
                onConfirm={() => promoteMut.mutate()}
              >
                <Button size="small" type="primary" loading={promoteMut.isPending}>
                  转正
                </Button>
              </Popconfirm>
            )}
            {perms.canEditWorkItem && (
              <Button
                size="small"
                onClick={() => {
                  editForm.setFieldsValue({
                    title: t.title,
                    description: t.description,
                    priority: t.priority,
                    assigneeId: t.assigneeId || undefined,
                    moduleIds: (t.modules ?? []).map((m) => m.id),
                    range:
                      t.startsOn || t.endsOn
                        ? [
                            dayjs(t.startsOn || t.endsOn),
                            dayjs(t.endsOn || t.startsOn),
                          ]
                        : undefined,
                  })
                  setEditOpen(true)
                }}
              >
                编辑
              </Button>
            )}
            {perms.canEditWorkItem && (t.draft ? (
              <Popconfirm
                title="确认删除该草稿？"
                description="草稿可随意删除，整棵草稿子树一并删除"
                onConfirm={() => deleteMut.mutate()}
              >
                <Button size="small" danger loading={deleteMut.isPending}>
                  删除
                </Button>
              </Popconfirm>
            ) : !terminal ? (
              <Button size="small" danger onClick={() => setCancelOpen(true)}>
                中止
              </Button>
            ) : undefined)}
          </Space>
        }
      >
        <Space direction="vertical" size={6} style={{ width: '100%' }}>
          <Space wrap>
            <Button onClick={() => navigate(backTarget)}>{backLabel}</Button>
            <Typography.Title level={4} style={{ margin: 0 }}>
              {t.draft ? '草稿任务' : `${t.number}`} {t.title}
            </Typography.Title>
            <Tag color={taskStatusMeta[t.status]?.color}>
              {taskStatusMeta[t.status]?.label ?? t.status}
            </Tag>
            {nextQuery.data && (
              <Tag color={nextActionStatusMeta[nextQuery.data.status]?.color}>
                下一步：{nextActionStatusMeta[nextQuery.data.status]?.label ?? nextQuery.data.status}
              </Tag>
            )}
          </Space>
          <Descriptions
            size="small"
            column={{ xs: 1, sm: 1, md: 2, lg: 3 }}
            items={[
              {
                key: 'kind',
                label: '类型',
                children: taskKindMeta[t.kind]?.label ?? t.kind,
              },
              {
                key: 'priority',
                label: '优先级',
                children: priorityMeta[t.priority]?.label ?? t.priority,
              },
              { key: 'assignee', label: '负责人', children: assignee },
              {
                key: 'iteration',
                label: '所属迭代',
                children: (
                  <Typography.Link onClick={() => navigate(`/iterations/${t.iterationId}`)}>
                    打开看板
                  </Typography.Link>
                ),
              },
              {
                key: 'workflow',
                label: '任务流模板',
                children: t.workflowId,
              },
              {
                key: 'period',
                label: '计划起止',
                children:
                  t.startsOn || t.endsOn
                    ? `${t.startsOn ? fmtDate(t.startsOn) : '未定'} ~ ${t.endsOn ? fmtDate(t.endsOn) : '未定'}`
                    : '—',
              },
              // 流程记录票：任务在 Redmine 等流程记录系统上的票号与直达链接。
              ...(t.ticket
                ? [
                    {
                      key: 'ticket',
                      label: `流程票（${t.ticket.provider}）`,
                      children: t.ticket.url ? (
                        <a href={t.ticket.url} target="_blank" rel="noreferrer">
                          #{t.ticket.externalId}
                        </a>
                      ) : (
                        `#${t.ticket.externalId}`
                      ),
                    },
                  ]
                : []),
              {
                key: 'modules',
                label: '关联模块',
                children: (t.modules ?? []).length
                  ? (t.modules ?? []).map((m) => (
                      <Tag key={m.id} style={{ marginInlineEnd: 4 }}>
                        {m.name}
                      </Tag>
                    ))
                  : '—',
              },
            ]}
          />
          {t.description && (
            <Markdown text={t.description} />
          )}
          {t.draft && (
            <Alert
              type="warning"
              showIcon
              message="草稿任务"
              description="草稿不占任务编号、未进入工作流；在迭代允许该类型的阶段「转正」后才开始执行。草稿可随意删除（整棵草稿子树一并删除）。"
            />
          )}
          {!t.draft && cancelReq && (
            <Alert
              type={cancelReq.status === 'pending' ? 'warning' : cancelReq.status === 'approved' ? 'error' : 'info'}
              showIcon
              message={
                cancelReq.status === 'pending'
                  ? '中止请求待审批'
                  : cancelReq.status === 'approved'
                    ? '任务已经审批中止'
                    : '中止请求已被驳回'
              }
              description={
                <div>
                  <div>理由：{cancelReq.reason}</div>
                  {cancelReq.status === 'rejected' && cancelReq.comment && (
                    <div>驳回意见：{cancelReq.comment}</div>
                  )}
                  {cancelReq.status === 'pending' && (
                    <Space style={{ marginTop: 8 }}>
                      <Button
                        size="small"
                        type="primary"
                        loading={reviewCancelMut.isPending}
                        onClick={() => reviewCancelMut.mutate({ decision: 'approve' })}
                      >
                        批准中止
                      </Button>
                      <Button size="small" danger onClick={() => setRejectOpen(true)}>
                        驳回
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
        title={
          prefs.taskNodeView === 'list'
            ? '流程节点（任务流 · 按模板顺序纵向排列）'
            : '流程节点（任务流 · 并行节点并列展示）'
        }
        extra={
          <Segmented
            size="small"
            disabled={prefsLoading}
            value={prefs.taskNodeView}
            onChange={(v) => update({ taskNodeView: v as DisplayMode })}
            options={DISPLAY_MODE_OPTIONS}
          />
        }
      >
        {t.draft ? (
          <Typography.Text type="secondary">
            草稿未实例化任务流；转正后此处显示流程节点。
          </Typography.Text>
        ) : prefsLoading ? (
          <Skeleton active paragraph={{ rows: 2 }} />
        ) : nodes.length === 0 ? (
          <Typography.Text type="secondary">未加载到任务流实例。</Typography.Text>
        ) : prefs.taskNodeView === 'list' ? (
          <List
            size="small"
            bordered
            dataSource={nodes}
            renderItem={(n) => {
              const meta = nodeStatusMeta[n.status] ?? { label: n.status, color: 'default' }
              const active = ACTIONABLE_STATUSES.has(n.status)
              return (
                <List.Item>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 12, width: '100%' }}>
                    <span style={{ flex: '1 1 auto', minWidth: 0, fontSize: 13, fontWeight: active ? 600 : 400 }}>
                      {n.name}
                    </span>
                    <Tag color={meta.color} style={{ marginInlineEnd: 0 }}>
                      {meta.label}
                    </Tag>
                    <Space size={16} style={{ flex: '0 0 auto', fontSize: 12, color: '#999' }}>
                      {n.enteredAt && <span>进入 {fmtTime(n.enteredAt)}</span>}
                      {n.completedAt && <span>完成 {fmtTime(n.completedAt)}</span>}
                    </Space>
                  </div>
                </List.Item>
              )
            }}
          />
        ) : (
          <div style={{ display: 'flex', gap: 8, overflowX: 'auto' }}>
            {nodes.map((n) => {
              const meta = nodeStatusMeta[n.status] ?? { label: n.status, color: 'default' }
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
                  <Tag color={meta.color} style={{ marginTop: 6 }}>
                    {meta.label}
                  </Tag>
                  <div style={{ fontSize: 11, color: '#999', marginTop: 4 }}>
                    {n.enteredAt && <div>进入 {fmtTime(n.enteredAt)}</div>}
                    {n.completedAt && <div>完成 {fmtTime(n.completedAt)}</div>}
                  </div>
                </Card>
              )
            })}
          </div>
        )}
      </Card>

      <Card title="当前任务的操作">
        {t.draft ? (
          <Typography.Text type="secondary">
            草稿未实例化任务流；转正后此处显示节点推进与门禁操作。
          </Typography.Text>
        ) : actionable.length === 0 ? (
          <Typography.Text type="secondary">
            {terminal ? '任务已终结，无可操作节点。' : '当前无可推进节点。'}
          </Typography.Text>
        ) : !perms.canEditWorkItem && !perms.canApprove ? (
          <Typography.Text type="secondary">
            你对该任务只有查看权限；如需推进或提交材料请联系迭代 PM。
          </Typography.Text>
        ) : (
          <Space direction="vertical" size={14} style={{ width: '100%' }}>
            {actionable.map((n) => {
              const meta = nodeStatusMeta[n.status] ?? { label: n.status, color: 'default' }
              return (
                <div
                  key={n.id}
                  style={{ border: '1px solid #f0f0f0', borderRadius: 6, padding: '10px 12px' }}
                >
                  <Space wrap>
                    <Typography.Text strong>{n.name}</Typography.Text>
                    <Tag color={meta.color}>{meta.label}</Tag>
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {n.enteredAt ? `进入 ${fmtTime(n.enteredAt)}` : ''}
                      {n.completedAt ? ` · 完成 ${fmtTime(n.completedAt)}` : ''}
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
                        开始节点
                      </Button>
                    )}
                    {(n.status === 'in_progress' || n.status === 'rejected') && perms.canEditWorkItem && (
                      <Space size={8} wrap>
                        <Button
                          type="primary"
                          size="small"
                          onClick={() => setMaterial({ nodeId: n.id, mode: 'submit' })}
                        >
                          录入并提交成果物
                        </Button>
                        <Button
                          size="small"
                          onClick={() => setMaterial({ nodeId: n.id, mode: 'attach' })}
                        >
                          补挂材料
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
                              补挂材料
                            </Button>
                            <Popconfirm
                              title="生成 AI 预评审？"
                              description="将用平台配置的大模型对照门禁要求生成预评审报告，并作为 pre_review 材料挂到本节点（材料不是审批，不改变节点状态；替换已有 pre_review 按材料变更处理，已有审批记录后不可替换）"
                              onConfirm={() => runPreReview(n.id, n.name)}
                            >
                              <Button size="small" loading={aiBusyNode === n.id}>
                                AI 预评审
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
        {!t.draft && approvals && approvals.length > 0 && (
          <div style={{ marginTop: 16, borderTop: '1px dashed #f0f0f0', paddingTop: 12 }}>
            <Typography.Text strong>审批记录</Typography.Text>
            <Timeline
              style={{ marginTop: 12 }}
              items={approvals.map((a, i) => ({
                key: `${a.reviewerId}-${i}`,
                color: a.decision === 'approve' ? 'green' : 'red',
                children: (
                  <div>
                    <Space wrap>
                      <Typography.Text strong>{memberNameOf(memberNames, a.reviewerId)}</Typography.Text>
                      <Tag color={a.decision === 'approve' ? 'green' : 'red'}>
                        {a.decision === 'approve' ? '通过' : '驳回'}
                      </Tag>
                      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                        {a.nodeId ? `${nodeName(a.nodeId)} · ` : ''}
                        {fmtTime(a.createdAt)}
                      </Typography.Text>
                    </Space>
                    {a.comment && <div style={{ whiteSpace: 'pre-wrap' }}>{a.comment}</div>}
                  </div>
                ),
              }))}
            />
          </div>
        )}
      </Card>

      {!t.draft && (
        <Card title="成果物列表（按步骤组织 · 当前轮次单份文档）">
          <ArtifactBrowser
            artifacts={roundArtifacts}
            nodes={t.workflow?.nodes}
            memberNames={memberNames}
            documentContext={{ scope: 'task', workItemId: id }}
            canEdit={canEditCurrentArtifact}
            onEdit={setEditingArtifact}
          />
        </Card>
      )}

      {!t.draft && (
        <Card
          title="台账列表（不参与轮次）"
          extra={
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              台账型文档 round_no 恒 0，可随时修改
            </Typography.Text>
          }
        >
          <LedgerArtifactsList
            artifacts={t.workflow?.artifacts}
            nodes={nodes}
            memberNames={memberNames}
            canEdit={canEditLedgerArtifact}
            onEdit={setEditingArtifact}
            onView={setViewing}
          />
        </Card>
      )}

      {!t.draft && (
        <Card
          title="节点文件备份（不参与评审）"
          extra={
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              类台账：可随时上传多份，不参与评审与门禁，仅作资料备份
            </Typography.Text>
          }
        >
          {nodes.length === 0 ? (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              未加载到任务流实例。
            </Typography.Text>
          ) : (
            <Space direction="vertical" size={16} style={{ width: '100%' }}>
              {nodes.map((n) => (
                <div key={n.id}>
                  <Typography.Text strong style={{ fontSize: 13 }}>
                    {n.name}
                  </Typography.Text>
                  <div style={{ marginTop: 6 }}>
                    <NodeFilesPanel
                      scope="task"
                      workItemId={id}
                      nodeId={n.id}
                      files={t.workflow?.files}
                      canUpload={perms.canEditWorkItem}
                      memberNames={memberNames}
                      onChanged={invalidate}
                    />
                  </div>
                </div>
              ))}
            </Space>
          )}
        </Card>
      )}

      <MembersCard
        title={`任务成员（${(t.members ?? []).length + (t.assigneeId ? 1 : 0)}）`}
        endpoint={`/tasks/${id}/members`}
        members={t.members ?? []}
        candidateMembers={iterationMembersQuery.data?.items ?? []}
        roleOptions={TASK_MEMBER_ROLE_OPTIONS}
        canManage={canManageTaskMembers}
        onChanged={invalidate}
        assignee={
          t.assigneeId
            ? { userId: t.assigneeId, label: memberNameOf(memberNames, t.assigneeId) }
            : undefined
        }
        extraNote="任务成员只能从所属迭代成员中选择；负责人固定列在首位，变更请通过「编辑任务」修改（原负责人自动转为成员，新负责人若原为成员或跟踪者自动转为负责人）。跟踪者（watcher）仅订阅任务进展邮件，不影响权限。"
      />

      <Card
        title={
          prefs.taskSubtaskView === 'list'
            ? '子任务（树形列表 · 逐级展开）'
            : '子任务（卡片）'
        }
        extra={
          <Space>
            <Segmented
              size="small"
              disabled={prefsLoading}
              value={prefs.taskSubtaskView}
              onChange={(v) => update({ taskSubtaskView: v as DisplayMode })}
              options={DISPLAY_MODE_OPTIONS}
            />
            {t.kind !== 'bug' && perms.canEditWorkItem && (
              <Button size="small" type="primary" onClick={() => setDecomposeOpen(true)}>
                拆解子任务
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
            roots={t.children ?? []}
            memberNames={memberNames}
          />
        ) : (t.children ?? []).length === 0 ? (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无子任务" />
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div
              style={{
                display: 'grid',
                gridTemplateColumns: 'repeat(auto-fill, minmax(240px, 1fr))',
                gap: 12,
              }}
            >
              {(t.children ?? []).map((c) => (
                <Card
                  key={c.id}
                  size="small"
                  hoverable
                  onClick={() => navigate(`/tasks/${c.id}`)}
                  style={{ cursor: 'pointer' }}
                >
                  <Space size={6} wrap style={{ marginBottom: 4 }}>
                    <Typography.Text strong style={{ fontSize: 12 }}>
                      {c.draft ? '草稿' : c.number}
                    </Typography.Text>
                    <Tag color={taskStatusMeta[c.status]?.color} style={{ marginInlineEnd: 0 }}>
                      {taskStatusMeta[c.status]?.label ?? c.status}
                    </Tag>
                    <Tag color={taskKindMeta[c.kind]?.color} style={{ marginInlineEnd: 0 }}>
                      {taskKindMeta[c.kind]?.label ?? c.kind}
                    </Tag>
                    <Tag color={priorityMeta[c.priority]?.color} style={{ marginInlineEnd: 0 }}>
                      {priorityMeta[c.priority]?.label ?? c.priority}
                    </Tag>
                  </Space>
                  <div style={{ fontSize: 13 }}>{c.title}</div>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {c.assigneeId ? memberNameOf(memberNames, c.assigneeId) : '未指派'}
                  </Typography.Text>
                </Card>
              ))}
            </div>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              卡片视图只展示直接子任务；多级子任务请切换列表视图逐级展开。
            </Typography.Text>
          </div>
        )}
      </Card>

      {historyNodeIds.length > 0 && (
        <Card
          title="历史轮次（评审驳回封存）"
          extra={
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              评审驳回后本轮文档与评审记录一并封存，按轮次依次展示
            </Typography.Text>
          }
        >
          <Space direction="vertical" size={16} style={{ width: '100%' }}>
            {historyNodeIds.map((nodeId) => (
              <div key={nodeId}>
                <Typography.Text strong style={{ fontSize: 13 }}>
                  {nodeName(nodeId)}
                </Typography.Text>
                <div style={{ marginTop: 8 }}>
                  <ArtifactHistoryRounds
                    nodeId={nodeId}
                    artifactHistory={t.workflow?.artifactHistory}
                    approvalHistory={t.workflow?.approvalHistory}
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
        title={`AI 预评审报告 · ${aiPreview?.nodeName ?? ''}`}
        onCancel={() => setAiPreview(null)}
        footer={<Button onClick={() => setAiPreview(null)}>关闭</Button>}
        width={760}
      >
        <div style={{ border: '1px solid #f0f0f0', borderRadius: 6, padding: '10px 14px' }}>
          <Markdown text={aiPreview?.content ?? ''} />
        </div>
      </Modal>

      <Modal
        title={
          material?.mode === 'attach'
            ? `补挂材料 · ${materialNode?.name ?? ''}`
            : `录入并提交成果物 · ${materialNode?.name ?? ''}`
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
            artifacts={t.workflow?.artifacts}
            memberNames={memberNames}
            onDone={closeMaterial}
          />
        )}
      </Modal>

      <Modal
        title={`修改材料 · ${materialNode?.name ?? ''}`}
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
            artifacts={t.workflow?.artifacts}
            memberNames={memberNames}
            onDone={() => {
              setEditingArtifact(null)
              invalidate()
            }}
          />
        )}
      </Modal>

      <Modal
        title="拆解子任务"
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
                    title={`子任务 ${field.name + 1}`}
                    extra={
                      fields.length > 1 ? (
                        <Button size="small" type="text" danger onClick={() => remove(field.name)}>
                          移除
                        </Button>
                      ) : undefined
                    }
                    style={{ marginBottom: 8 }}
                  >
                    <Form.Item
                      name={[field.name, 'title']}
                      label="标题"
                      rules={[{ required: true, message: '请输入标题' }]}
                    >
                      <Input />
                    </Form.Item>
                    <Form.Item name={[field.name, 'description']} label="描述（可选）">
                      <Input.TextArea rows={2} />
                    </Form.Item>
                    <Space size={12}>
                      <Form.Item name={[field.name, 'kind']} label="类型" initialValue="dev">
                        <Select
                          style={{ width: 120 }}
                          options={TASK_KINDS.filter((k) => k !== 'bug').map((k) => ({
                            value: k,
                            label: taskKindMeta[k]?.label ?? k,
                          }))}
                        />
                      </Form.Item>
                      <Form.Item name={[field.name, 'priority']} label="优先级" initialValue="normal">
                        <Select
                          style={{ width: 120 }}
                          options={PRIORITIES.map((p) => ({
                            value: p,
                            label: priorityMeta[p]?.label ?? p,
                          }))}
                        />
                      </Form.Item>
                      <Form.Item name={[field.name, 'assigneeId']} label="负责人（可选）">
                        <Select
                          style={{ width: 160 }}
                          allowClear
                          showSearch
                          optionFilterProp="label"
                          placeholder="待认领"
                          options={memberOptions}
                        />
                      </Form.Item>
                    </Space>
                  </Card>
                ))}
                <Button type="dashed" onClick={() => add({})} block>
                  + 添加子任务
                </Button>
              </>
            )}
          </Form.List>
        </Form>
      </Modal>

      <Modal
        title="发起中止请求"
        open={cancelOpen}
        onCancel={() => setCancelOpen(false)}
        confirmLoading={requestCancelMut.isPending}
        onOk={() => cancelForm.submit()}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
          正式任务不可删除；中止是唯一的终止出口。请求提交后由产品 owner / pm 审批，
          批准后任务转为「已取消」，历史与留痕完整保留。
        </Typography.Paragraph>
        <Form
          form={cancelForm}
          layout="vertical"
          onFinish={(v: { reason: string }) => requestCancelMut.mutate(v)}
        >
          <Form.Item
            name="reason"
            label="中止理由"
            rules={[{ required: true, message: '请填写中止理由（审批与审计留痕依据）' }]}
          >
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="驳回中止请求"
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
            label="驳回理由"
            rules={[{ required: true, message: '驳回必须填写理由' }]}
          >
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="编辑任务"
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
            description: string
            priority: string
            assigneeId?: string
            moduleIds?: string[]
          }) => updateMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item name="title" label="标题" rules={[{ required: true, message: '请输入标题' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="description" label="描述">
            <Input.TextArea autoSize={{ minRows: 8, maxRows: 20 }} />
          </Form.Item>
          <Form.Item name="priority" label="优先级">
            <Select
              style={{ width: 160 }}
              options={PRIORITIES.map((p) => ({ value: p, label: priorityMeta[p]?.label ?? p }))}
            />
          </Form.Item>
          <Form.Item name="assigneeId" label="负责人">
            <Select
              style={{ width: 220 }}
              allowClear
              showSearch
              optionFilterProp="label"
              placeholder="待认领"
              options={memberOptions}
            />
          </Form.Item>
          <Form.Item name="moduleIds" label="关联模块">
            <TreeSelect
              multiple
              allowClear
              treeDefaultExpandAll
              placeholder="不关联模块"
              style={{ width: '100%' }}
              treeData={moduleTreeData(modulesQuery.data?.items ?? [])}
            />
          </Form.Item>
          <Form.Item name="range" label="计划开始与结束日期（可选）">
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
