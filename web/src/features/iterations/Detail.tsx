// 迭代详情 + 看板（合并页）：基本信息、阶段泳道（生命周期节点，并行并列
// 展示，点击进入节点详情页）、当前节点摘要、任务看板、进度图表。
// 另可作为「当前迭代」首页复用（IterationPane 显式传 iterationId）。
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  App,
  Button,
  Card,
  DatePicker,
  Form,
  Input,
  List,
  Modal,
  Progress,
  Segmented,
  Select,
  Skeleton,
  Space,
  Switch,
  Tag,
  TreeSelect,
  Typography,
} from 'antd'
import dayjs from 'dayjs'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate, useParams } from 'react-router'
import { apiDelete, apiGet, apiPatch, apiPost, apiPut } from '../../shared/api'
import { LocalDocumentField } from '../../shared/DocumentField'
import { displayModeOptions, useUserPreferences } from '../../shared/preferences'
import {
  ACTIONABLE_STATUSES,
  fmtDate,
  fmtTime,
  iterationStatusMeta,
  memberNameMap,
  metaLabel,
  nextActionStatusMeta,
  nodeStatusMeta,
  PRIORITIES,
  priorityMeta,
  TASK_KINDS,
  taskKindMeta,
  userLabel,
} from '../../shared/status'
import { DetailError, PageLoading, moduleTreeData } from '../../shared/ui'
import type {
  Blocker,
  CreateTaskInput,
  CurrentIterationView,
  DisplayMode,
  InstanceView,
  IterationDetail,
  IterationView,
  ListEnvelope,
  MemberView,
  ModuleView,
  NextActionReport,
  ProductDetail,
  TaskView,
  WhoamiView,
  WorkflowView,
} from '../../shared/types'
import { CurrentNodeSummary } from '../gates/CurrentNodePanel'
import { ITERATION_MEMBER_ROLE_OPTIONS, MembersCard } from '../../shared/members'
import TaskBoard from './Board'
import IterationCharts from './Charts'
import { IterationProvidersCard } from './Providers'
import TaskList from './TaskList'

export default function IterationDetailRoute() {
  const { id = '' } = useParams()
  return <IterationPane iterationId={id} />
}

/** IterationPane 渲染单个迭代的完整看板；被路由页与「当前迭代」首页共用。 */
export function IterationPane({ iterationId }: { iterationId: string }) {
  const id = iterationId
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('iterations')
  const { prefs, loading: prefsLoading, update } = useUserPreferences()

  const openNode = (nodeId: string) =>
    navigate(`/iterations/${id}/node/${nodeId}`, {
      state: { from: location.pathname + location.search },
    })

  // 个人「当前迭代」：标记当前迭代并提供设置/取消入口。
  const currentQuery = useQuery({
    queryKey: ['current-iteration'],
    queryFn: () => apiGet<CurrentIterationView>('/current-iteration'),
  })
  const isCurrent = currentQuery.data?.iteration?.id === id

  const setCurrentMut = useMutation({
    mutationFn: () => apiPut<IterationDetail>('/current-iteration', { iterationId: id }),
    onSuccess: () => {
      message.success(t('detail.messages.currentSet'))
      queryClient.invalidateQueries({ queryKey: ['current-iteration'] })
    },
    onError: (err: Error) => message.error(err.message),
  })
  const clearCurrentMut = useMutation({
    mutationFn: () => apiDelete('/current-iteration'),
    onSuccess: () => {
      message.success(t('detail.messages.currentCleared'))
      queryClient.invalidateQueries({ queryKey: ['current-iteration'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  // 编辑迭代基本信息：仅名称、目标（简介）与计划日期；编号与生命周期模板创建时固化。
  const [editOpen, setEditOpen] = useState(false)
  const [editForm] = Form.useForm<{ name: string; goal?: string; range: [dayjs.Dayjs, dayjs.Dayjs] }>()
  const updateIterationMut = useMutation({
    mutationFn: (v: { name: string; goal?: string; range: [dayjs.Dayjs, dayjs.Dayjs] }) =>
      apiPatch<IterationView>(`/iterations/${id}`, {
        name: v.name,
        goal: v.goal ?? '',
        startsOn: v.range[0].format('YYYY-MM-DD'),
        endsOn: v.range[1].format('YYYY-MM-DD'),
      }),
    onSuccess: () => {
      message.success(t('detail.messages.basicUpdated'))
      setEditOpen(false)
      queryClient.invalidateQueries({ queryKey: ['iteration', id] })
      queryClient.invalidateQueries({ queryKey: ['iterations'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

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
  const tasksQuery = useQuery({
    queryKey: ['tasks', id],
    queryFn: () => apiGet<ListEnvelope<TaskView>>(`/tasks?iterationId=${encodeURIComponent(id)}`),
  })

  const productId = itQuery.data?.productId ?? ''
  const productQuery = useQuery({
    queryKey: ['product', productId],
    queryFn: () => apiGet<ProductDetail>(`/products/${productId}`),
    enabled: productId !== '',
  })
  const membersQuery = useQuery({
    queryKey: ['members', productId],
    queryFn: () => apiGet<ListEnvelope<MemberView>>(`/products/${productId}/members`),
    enabled: productId !== '',
  })

  // 迭代成员管理权限（前端只做展示开关，后端仍强制校验）：
  // 迭代 PM 成员、产品 owner、产品成员+pm、admin。
  const whoamiQuery = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  const productMembers = membersQuery.data?.items ?? []
  const myId = whoamiQuery.data?.user.id ?? ''
  // 服务端算好的查看人操作权限（permissions 随迭代详情下发）；whoami 信息用于材料编辑等本地判定。
  // whoami 拉取期间按只读处理，避免访客短暂看到操作按钮。
  const perms = myId
    ? itQuery.data?.permissions ?? {
        canEditWorkItem: false,
        canApprove: false,
        canManageMembers: false,
        readOnly: true,
      }
    : { canEditWorkItem: false, canApprove: false, canManageMembers: false, readOnly: true }
  const canManageIterationMembers = perms.canManageMembers

  const tasks = tasksQuery.data?.items ?? []

  // 新建一级任务（POST /iterations/{id}/tasks）：模块树与任务流模板仅在弹窗
  // 打开时拉取；是否允许建该类型任务由后端按当前阶段 allows_task_kinds 白名单校验。
  const [taskOpen, setTaskOpen] = useState(false)
  const [taskForm] = Form.useForm<CreateTaskInput & { range?: [dayjs.Dayjs, dayjs.Dayjs] }>()
  const modulesQuery = useQuery({
    queryKey: ['modules', productId],
    queryFn: () => apiGet<ListEnvelope<ModuleView>>(`/products/${productId}/modules`),
    enabled: taskOpen && productId !== '',
  })
  const workflowsQuery = useQuery({
    queryKey: ['workflows'],
    queryFn: () => apiGet<ListEnvelope<WorkflowView>>('/workflows'),
    enabled: taskOpen,
  })
  const createTaskMut = useMutation({
    mutationFn: (v: CreateTaskInput & { range?: [dayjs.Dayjs, dayjs.Dayjs] }) =>
      apiPost<TaskView>(`/iterations/${id}/tasks`, {
        title: v.title,
        description: v.description ?? '',
        kind: v.kind ?? 'dev',
        priority: v.priority ?? 'normal',
        assigneeId: v.assigneeId ?? '',
        moduleIds: v.moduleIds ?? [],
        memberIds: v.memberIds ?? [],
        workflowId: v.workflowId ?? '',
        iterationNodeId: v.iterationNodeId ?? '',
        startsOn: v.range?.[0] ? v.range[0].format('YYYY-MM-DD') : '',
        endsOn: v.range?.[1] ? v.range[1].format('YYYY-MM-DD') : '',
        draft: v.draft ?? false,
      }),
    onSuccess: (res) => {
      message.success(res.draft ? t('detail.messages.draftTaskCreated') : t('detail.messages.taskCreated'))
      setTaskOpen(false)
      taskForm.resetFields()
      queryClient.invalidateQueries({ queryKey: ['tasks', id] })
      queryClient.invalidateQueries({ queryKey: ['iteration', id] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  // 逐任务取实例视图（泳道归类与燃尽时间戳共用，键与任务详情页一致）；
  // 草稿无工作流实例，跳过查询。
  const wfQueries = useQueries({
    queries: tasks.map((t) => ({
      queryKey: ['task-workflow', t.id],
      queryFn: () => apiGet<InstanceView>(`/tasks/${t.id}/workflow`),
      enabled: !t.draft,
    })),
  })
  // 草稿无实例视图（查询被禁用，isPending 恒为 true），用 isLoading 判定真正在拉取。
  const wfLoading = wfQueries.some((q) => q.isLoading) || wfQuery.isLoading
  const wfMap = new Map<string, InstanceView | undefined>()
  tasks.forEach((t, i) => wfMap.set(t.id, wfQueries[i].data))
  const memberNames = memberNameMap(membersQuery.data?.items ?? [])
  const memberOptions = (membersQuery.data?.items ?? []).map((m) => ({
    value: m.userId,
    label: userLabel(m),
  }))

  if (itQuery.isError) return <DetailError error={itQuery.error} />
  if (itQuery.isPending) return <PageLoading />
  const it = itQuery.data

  const stages = wfQuery.data?.nodes ?? []
  const actionable = stages.filter((n) => ACTIONABLE_STATUSES.has(n.status))
  // nextActions 可能为 null（只读查看人：服务端权限过滤后返回空数组，历史版本返回 null），
  // 不能直接 .find，否则整页渲染抛异常。
  const blockersOf = (nodeId: string): Blocker[] | undefined =>
    (nextQuery.data?.nextActions ?? []).find((a) => a.nodeId === nodeId)?.blockers
  const assignedOpenCount = (nodeId: string): number =>
    tasks.filter(
      (task) =>
        task.iterationNodeId === nodeId &&
        !task.draft &&
        task.status !== 'done' &&
        task.status !== 'cancelled',
    ).length

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <Card
        title={
          <Button size="small" onClick={() => navigate(`/products/${it.productId}`)}>
            ← {t('detail.backToProduct')}
          </Button>
        }
        extra={
          <Space>
            {perms.canEditWorkItem && (
              <Button size="small" onClick={() => setEditOpen(true)}>
                {t('detail.actions.editBasic')}
              </Button>
            )}
            {(it.status === 'planned' || it.status === 'active') && (
              isCurrent ? (
                <Space>
                  <Tag color="orange">{t('detail.actions.currentTag')}</Tag>
                  <Button size="small" loading={clearCurrentMut.isPending} onClick={() => clearCurrentMut.mutate()}>
                    {t('detail.actions.clearCurrent')}
                  </Button>
                </Space>
              ) : (
                <Button size="small" type="primary" loading={setCurrentMut.isPending} onClick={() => setCurrentMut.mutate()}>
                  {t('detail.actions.setCurrent')}
                </Button>
              )
            )}
          </Space>
        }
      >
        <Space direction="vertical" size={6} style={{ width: '100%' }}>
          <Space wrap>
            <Typography.Title level={4} style={{ margin: 0 }}>
              <Tag>{it.number}</Tag>
              {it.name}
            </Typography.Title>
            <Tag color={iterationStatusMeta[it.status]?.color}>
              {metaLabel(t, iterationStatusMeta, it.status)}
            </Tag>
            {nextQuery.data && (
              <Tag color={nextActionStatusMeta[nextQuery.data.status]?.color}>
                {t('detail.nextAction', { label: metaLabel(t, nextActionStatusMeta, nextQuery.data.status) })}
              </Tag>
            )}
          </Space>
          <Typography.Text type="secondary">{it.goal || t('detail.noGoal')}</Typography.Text>
          <Space wrap size={24}>
            <span>
              {t('detail.period', { start: fmtDate(it.startsOn), end: fmtDate(it.endsOn) })}
            </span>
            <span>{t('detail.openTasks', { count: it.openTasks })}</span>
            <span>
              {t('detail.workflowTemplate', {
                name:
                  it.workflowVersion > 0
                    ? t('workflowOption', { name: it.workflowName, version: it.workflowVersion })
                    : it.workflowName,
              })}
            </span>
            <span>
              {t('detail.product')}
              <Typography.Link onClick={() => navigate(`/products/${it.productId}`)}>
                {productQuery.data
                  ? t('detail.productWithKey', { name: productQuery.data.name, key: productQuery.data.key })
                  : '…'}
              </Typography.Link>
            </span>
          </Space>
          <Space size={8}>
            <span>{t('detail.lifecycleProgress')}</span>
            <Progress percent={it.progressPct} size="small" style={{ width: 200, margin: 0 }} />
          </Space>
        </Space>
      </Card>

      <Card
        title={
          prefs.iterationNodeView === 'list'
            ? t('detail.stages.listTitle')
            : t('detail.stages.cardTitle')
        }
        extra={
          <Segmented
            size="small"
            disabled={prefsLoading}
            value={prefs.iterationNodeView}
            onChange={(v) => update({ iterationNodeView: v as DisplayMode })}
            options={displayModeOptions(t)}
          />
        }
      >
        {prefsLoading ? (
          <Skeleton active paragraph={{ rows: 2 }} />
        ) : stages.length === 0 ? (
          <Typography.Text type="secondary">{t('detail.stages.empty')}</Typography.Text>
        ) : prefs.iterationNodeView === 'list' ? (
          <List
            size="small"
            bordered
            dataSource={stages}
            renderItem={(n) => {
              const meta = nodeStatusMeta[n.status]
              const active = ACTIONABLE_STATUSES.has(n.status)
              return (
                <List.Item onClick={() => openNode(n.id)} style={{ cursor: 'pointer' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 12, width: '100%' }}>
                    <span style={{ flex: '1 1 auto', minWidth: 0, fontSize: 13, fontWeight: active ? 600 : 400 }}>
                      {n.name}
                    </span>
                    <Tag color={meta?.color ?? 'default'} style={{ marginInlineEnd: 0 }}>
                      {metaLabel(t, nodeStatusMeta, n.status)}
                    </Tag>
                    {assignedOpenCount(n.id) > 0 && (
                      <Tag color="warning" style={{ marginInlineEnd: 0 }}>
                        {t('detail.stages.assignedBlocked', { count: assignedOpenCount(n.id) })}
                      </Tag>
                    )}
                    <Space size={16} style={{ flex: '0 0 auto', fontSize: 12, color: '#999' }}>
                      {n.enteredAt && <span>{t('detail.stageEntered', { time: fmtTime(n.enteredAt) })}</span>}
                      {n.completedAt && <span>{t('detail.stageCompleted', { time: fmtTime(n.completedAt) })}</span>}
                    </Space>
                  </div>
                </List.Item>
              )
            }}
          />
        ) : (
          <div style={{ display: 'flex', gap: 8, overflowX: 'auto' }}>
            {stages.map((n) => {
              const meta = nodeStatusMeta[n.status]
              const active = ACTIONABLE_STATUSES.has(n.status)
              return (
                <Card
                  key={n.id}
                  size="small"
                  hoverable
                  onClick={() => openNode(n.id)}
                  style={{
                    minWidth: 140,
                    flex: '1 1 140px',
                    cursor: 'pointer',
                    borderColor: active ? '#1677ff' : undefined,
                  }}
                >
                  <div style={{ fontWeight: active ? 600 : 400, fontSize: 13 }}>{n.name}</div>
                  <Tag color={meta?.color ?? 'default'} style={{ marginTop: 6 }}>
                    {metaLabel(t, nodeStatusMeta, n.status)}
                  </Tag>
                  {assignedOpenCount(n.id) > 0 && (
                    <Tag color="warning" style={{ marginTop: 4 }}>
                      {t('detail.stages.assignedBlocked', { count: assignedOpenCount(n.id) })}
                    </Tag>
                  )}
                  <div style={{ fontSize: 11, color: '#999', marginTop: 4 }}>
                    {n.enteredAt && <div>{t('detail.stageEntered', { time: fmtTime(n.enteredAt) })}</div>}
                    {n.completedAt && <div>{t('detail.stageCompleted', { time: fmtTime(n.completedAt) })}</div>}
                  </div>
                </Card>
              )
            })}
          </div>
        )}
      </Card>

      <Card title={t('detail.currentNode.title')}>
        {wfQuery.data?.terminal ? (
          <Typography.Text type="secondary">
            {t('detail.currentNode.terminal', {
              status:
                wfQuery.data.terminal === 'done'
                  ? t('detail.currentNode.terminalDone')
                  : t('detail.currentNode.terminalCancelled'),
            })}
          </Typography.Text>
        ) : actionable.length === 0 ? (
          <Typography.Text type="secondary">{t('detail.currentNode.none')}</Typography.Text>
        ) : (
          <Space direction="vertical" size={10} style={{ width: '100%' }}>
            {actionable.map((n) => (
              <CurrentNodeSummary
                key={n.id}
                node={n}
                artifacts={wfQuery.data?.artifacts}
                approvals={wfQuery.data?.approvals}
                blockers={blockersOf(n.id)}
                onClick={() =>
                  navigate(`/iterations/${id}/node/${n.id}`, {
                    state: { from: location.pathname + location.search },
                  })
                }
              />
            ))}
          </Space>
        )}
      </Card>

      <Card
        title={
          prefs.iterationTaskView === 'list'
            ? t('detail.tasks.listTitle')
            : t('detail.tasks.boardTitle')
        }
        extra={
          <Space>
            <Segmented
              size="small"
              disabled={prefsLoading}
              value={prefs.iterationTaskView}
              onChange={(v) => update({ iterationTaskView: v as DisplayMode })}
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
        {prefsLoading ? (
          <Skeleton active paragraph={{ rows: 6 }} />
        ) : prefs.iterationTaskView === 'list' ? (
          <TaskList
            tasks={tasks}
            workflows={wfMap}
            iterationWorkflow={wfQuery.data}
            memberNames={memberNames}
            loading={wfLoading}
          />
        ) : (
          <TaskBoard
            tasks={tasks}
            workflows={wfMap}
            iterationWorkflow={wfQuery.data}
            memberNames={memberNames}
            loading={wfLoading}
          />
        )}
      </Card>

      <Card title={t('detail.charts.title')}>
        <IterationCharts
          tasks={tasks}
          workflows={wfMap}
          members={membersQuery.data?.items ?? []}
          startsOn={it.startsOn}
          endsOn={it.endsOn}
        />
      </Card>

      {/* Provider 配置放在页面最下方：属于初始化配置，不需要日常关注。 */}
      <MembersCard
        title={t('detail.members.title', { count: (it.members ?? []).length })}
        endpoint={`/iterations/${id}/members`}
        members={it.members ?? []}
        candidateMembers={productMembers}
        roleOptions={ITERATION_MEMBER_ROLE_OPTIONS}
        canManage={canManageIterationMembers}
        onChanged={() => queryClient.invalidateQueries({ queryKey: ['iteration', id] })}
      />

      <IterationProvidersCard
        providers={it.providers}
        onChanged={() => queryClient.invalidateQueries({ queryKey: ['iteration', id] })}
      />

      <Modal
        title={t('detail.editModal.title')}
        open={editOpen}
        onCancel={() => setEditOpen(false)}
        confirmLoading={updateIterationMut.isPending}
        onOk={() => editForm.submit()}
        destroyOnHidden
      >
        <Form
          form={editForm}
          layout="vertical"
          initialValues={{
            name: it.name,
            goal: it.goal,
            range: [dayjs(it.startsOn), dayjs(it.endsOn)],
          }}
          onFinish={(v) => updateIterationMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item name="name" label={t('detail.editModal.nameLabel')} rules={[{ required: true, message: t('detail.editModal.nameRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="goal" label={t('detail.editModal.goalLabel')}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="range" label={t('detail.editModal.rangeLabel')} rules={[{ required: true, message: t('detail.editModal.rangeRequired') }]}>
            <DatePicker.RangePicker style={{ width: '100%' }} />
          </Form.Item>
          <Typography.Text type="secondary">
            {t('detail.editModal.hint')}
          </Typography.Text>
        </Form>
      </Modal>

      <Modal
        title={t('detail.tasks.createTask')}
        open={taskOpen}
        onCancel={() => setTaskOpen(false)}
        confirmLoading={createTaskMut.isPending}
        onOk={() => taskForm.submit()}
        destroyOnHidden
      >
        <Form
          form={taskForm}
          layout="vertical"
          onFinish={(v) => createTaskMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="title"
            label={t('detail.taskForm.titleLabel')}
            rules={[{ required: true, message: t('detail.taskForm.titleRequired') }]}
            extra={t('detail.taskForm.titleExtra')}
          >
            <Input />
          </Form.Item>
          <Form.Item name="draft" label={t('detail.taskForm.draftLabel')} valuePropName="checked" initialValue={false}
            extra={t('detail.taskForm.draftExtra')}>
            <Switch checkedChildren={t('tasks.draft')} unCheckedChildren={t('detail.taskForm.formal')} />
          </Form.Item>
          <Form.Item name="description" label={t('detail.taskForm.descriptionLabel')}>
            <LocalDocumentField
              title={t('detail.taskForm.descriptionFieldTitle')}
              context={t('detail.taskForm.descriptionContext', { iteration: it.name })}
              placeholder={t('detail.taskForm.descriptionPlaceholder')}
            />
          </Form.Item>
          <Space size={12} wrap>
            <Form.Item name="kind" label={t('detail.taskForm.kindLabel')} initialValue="dev">
              <Select
                style={{ width: 120 }}
                options={TASK_KINDS.map((k) => ({ value: k, label: metaLabel(t, taskKindMeta, k) }))}
              />
            </Form.Item>
            <Form.Item name="priority" label={t('detail.taskForm.priorityLabel')} initialValue="normal">
              <Select
                style={{ width: 120 }}
                options={PRIORITIES.map((p) => ({ value: p, label: metaLabel(t, priorityMeta, p) }))}
              />
            </Form.Item>
            <Form.Item name="assigneeId" label={t('detail.taskForm.assigneeLabel')}>
              <Select
                style={{ width: 160 }}
                allowClear
                showSearch
                optionFilterProp="label"
                placeholder={t('detail.taskForm.assigneePlaceholder')}
                options={memberOptions}
              />
            </Form.Item>
          </Space>
          <Form.Item
            name="iterationNodeId"
            label={t('detail.taskForm.iterationNodeLabel')}
            extra={t('detail.taskForm.iterationNodeExtra')}
          >
            <Select
              style={{ width: 220 }}
              allowClear
              placeholder={t('detail.taskForm.iterationNodePlaceholder')}
              options={stages.map((n) => ({ value: n.id, label: n.name }))}
            />
          </Form.Item>
          <Form.Item name="range" label={t('detail.taskForm.rangeLabel')}>
            <DatePicker.RangePicker style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="moduleIds" label={t('detail.taskForm.modulesLabel')}>
            <TreeSelect
              multiple
              allowClear
              treeDefaultExpandAll
              placeholder={t('detail.taskForm.modulesPlaceholder')}
              style={{ width: '100%' }}
              treeData={moduleTreeData(modulesQuery.data?.items ?? [])}
            />
          </Form.Item>
          <Form.Item name="workflowId" label={t('detail.taskForm.workflowLabel')}>
            <Select
              allowClear
              placeholder={t('detail.taskForm.workflowPlaceholder')}
              loading={workflowsQuery.isPending}
              options={(workflowsQuery.data?.items ?? [])
                .filter((w) => w.scope === 'task' && w.status === 'active')
                .map((w) => ({ value: w.id, label: t('workflowOption', { name: w.name, version: w.version }) }))}
            />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
