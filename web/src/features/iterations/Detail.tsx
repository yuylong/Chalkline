// 迭代详情 + 看板：顶部固定基本信息（不随题签切换），主体按题签拆分——
// 进度（阶段泳道 / 当前节点摘要 / 进度图表）、任务、成员、配置（基本信息编辑 + Provider 配置）。
// 题签走下级路径（/iterations/:id/progress|tasks|members|config），不带子路径 = 第一个题签（进度）；
// 无权查看 / 管理配置项时「配置」题签隐藏。
// 另可作为「当前迭代」首页复用（IterationPane 显式传 iterationId；首页题签用本地状态、默认进度）。
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  App,
  Button,
  Card,
  DatePicker,
  Descriptions,
  Form,
  Input,
  List,
  Modal,
  Progress,
  Segmented,
  Skeleton,
  Space,
  Tabs,
  Tag,
  Typography,
} from 'antd'
import dayjs from 'dayjs'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useLocation, useNavigate, useParams } from 'react-router'
import { apiDelete, apiGet, apiPatch, apiPut } from '../../shared/api'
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
  userLabel,
} from '../../shared/status'
import { DetailError, PageLoading } from '../../shared/ui'
import type {
  Blocker,
  CurrentIterationView,
  DisplayMode,
  InstanceView,
  IterationDetail,
  IterationView,
  ListEnvelope,
  MemberView,
  NextActionReport,
  ProductDetail,
  TaskView,
  WhoamiView,
} from '../../shared/types'
import { CurrentNodeSummary } from '../gates/CurrentNodePanel'
import { ITERATION_MEMBER_ROLE_OPTIONS, MembersCard } from '../../shared/members'
import TaskBoard from './Board'
import IterationCharts from './Charts'
import CreateTaskModal from './CreateTaskModal'
import { IterationProvidersCard } from './Providers'
import TaskList from './TaskList'

/** 迭代详情页题签：下级路径即题签 key（/progress、/tasks、/members、/config）。 */
export type IterationTab = 'progress' | 'tasks' | 'members' | 'config'
const ITERATION_TABS: readonly IterationTab[] = ['progress', 'tasks', 'members', 'config']
const isIterationTab = (value: string): value is IterationTab =>
  (ITERATION_TABS as readonly string[]).includes(value)

export default function IterationDetailRoute() {
  const { id = '', tab = '' } = useParams()
  // 非法题签路径回到默认入口（不带子路径 = 第一个题签）。
  if (tab !== '' && !isIterationTab(tab)) return <Navigate to={`/iterations/${id}`} replace />
  return <IterationPane iterationId={id} tabKey={tab} />
}

/**
 * IterationPane 渲染单个迭代的完整看板；被路由页与「当前迭代」首页共用。
 * tabKey 为路由下级路径的题签 key（空串 = 默认第一个题签）；不传时题签用本地状态（首页复用）。
 */
export function IterationPane({ iterationId, tabKey }: { iterationId: string; tabKey?: string }) {
  const id = iterationId
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('iterations')
  const { prefs, loading: prefsLoading, update } = useUserPreferences()
  // 题签本地状态：「当前迭代」首页（无下级路径）复用本组件时使用；详情页由 URL 下级路径驱动。
  const [localTab, setLocalTab] = useState<IterationTab>('progress')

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

  // 新建一级任务弹窗（模块树与任务流模板仅在弹窗打开时拉取）；
  // 是否允许建该类型任务由后端按当前阶段 allows_task_kinds 白名单校验。
  const [taskOpen, setTaskOpen] = useState(false)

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

  // 题签：进度 / 任务 / 成员 / 配置；「配置」在无权查看 / 管理配置项（非成员 / 只读访客）时隐藏。
  const canSeeConfig =
    it.permissions.canEditWorkItem ||
    it.providers.canManageCredential ||
    it.providers.canManageBinding
  const requestedTab: IterationTab =
    tabKey === undefined ? localTab : isIterationTab(tabKey) ? tabKey : 'progress'
  const activeTab: IterationTab =
    requestedTab === 'config' && !canSeeConfig ? 'progress' : requestedTab
  const changeTab = (key: IterationTab) => {
    if (tabKey === undefined) setLocalTab(key)
    else navigate(`/iterations/${id}/${key}`)
  }
  // 链接直接指向无权访问的题签路径：回到默认入口，避免地址栏与内容不一致。
  if (tabKey !== undefined && activeTab !== requestedTab) {
    return <Navigate to={`/iterations/${id}`} replace />
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <Card
        title={
          <Button size="small" onClick={() => navigate(`/products/${it.productId}`)}>
            ← {t('detail.backToProduct')}
          </Button>
        }
        extra={
          // 「设为当前 / 取消当前」属于个人操作，固定在右上角；编辑基本信息已移入「配置」题签。
          (it.status === 'planned' || it.status === 'active') &&
          (isCurrent ? (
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
          ))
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

      <Tabs
        activeKey={activeTab}
        onChange={(key) => changeTab(key as IterationTab)}
        items={[
          {
            key: 'progress',
            label: t('detail.tabs.progress'),
            children: (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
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

                <Card title={t('detail.charts.title')}>
                  <IterationCharts
                    tasks={tasks}
                    workflows={wfMap}
                    members={membersQuery.data?.items ?? []}
                    startsOn={it.startsOn}
                    endsOn={it.endsOn}
                  />
                </Card>
              </div>
            ),
          },
          {
            key: 'tasks',
            label: t('detail.tabs.tasks'),
            children: (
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
            ),
          },
          {
            key: 'members',
            label: t('detail.tabs.members'),
            children: (
              <MembersCard
                title={t('detail.members.title', { count: (it.members ?? []).length })}
                endpoint={`/iterations/${id}/members`}
                members={it.members ?? []}
                candidateMembers={productMembers}
                roleOptions={ITERATION_MEMBER_ROLE_OPTIONS}
                canManage={canManageIterationMembers}
                onChanged={() => queryClient.invalidateQueries({ queryKey: ['iteration', id] })}
              />
            ),
          },
          ...(canSeeConfig
            ? [
                {
                  key: 'config' as const,
                  label: t('detail.tabs.config'),
                  children: (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
                      <Card
                        title={t('detail.config.basicTitle')}
                        extra={
                          perms.canEditWorkItem && (
                            <Button size="small" type="primary" onClick={() => setEditOpen(true)}>
                              {t('detail.actions.editBasic')}
                            </Button>
                          )
                        }
                      >
                        <Descriptions column={1} size="small" bordered>
                          <Descriptions.Item label={t('detail.config.nameLabel')}>{it.name}</Descriptions.Item>
                          <Descriptions.Item label={t('detail.config.goalLabel')}>
                            {it.goal || t('detail.noGoal')}
                          </Descriptions.Item>
                          <Descriptions.Item label={t('detail.config.rangeLabel')}>
                            {fmtDate(it.startsOn)} ~ {fmtDate(it.endsOn)}
                          </Descriptions.Item>
                        </Descriptions>
                      </Card>
                      <IterationProvidersCard
                        providers={it.providers}
                        onChanged={() => queryClient.invalidateQueries({ queryKey: ['iteration', id] })}
                      />
                    </div>
                  ),
                },
              ]
            : []),
        ]}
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

      <CreateTaskModal
        open={taskOpen}
        iterationId={id}
        iterationName={it.name}
        productId={productId}
        memberOptions={memberOptions}
        iterationNodes={stages}
        onClose={() => setTaskOpen(false)}
      />
    </div>
  )
}
