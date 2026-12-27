// 产品详情：基本信息、迭代列表（跳看板）、成员表、模块表（树形展开，点击查看/编辑/删除）。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  App,
  Button,
  Card,
  DatePicker,
  Descriptions,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  TreeSelect,
  Typography,
  type FormInstance,
} from 'antd'
import dayjs from 'dayjs'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'
import { apiDelete, apiGet, apiPatch, apiPost, apiPut } from '../../shared/api'
import { fmtDate, fmtTime, iterationStatusMeta, memberRoleMeta, memberNameMap, memberNameOf, metaLabel, MEMBER_ROLES, taskKindMeta, userLabel } from '../../shared/status'
import { ApiErrorBanner, DetailError, PageLoading } from '../../shared/ui'
import { formToProviders, ProviderBindingFields, type ProviderFormValues } from '../iterations/Providers'
import type {
  CurrentIterationView,
  IterationView,
  ListEnvelope,
  MemberView,
  ModuleView,
  ProductDetail,
  ProductView,
  UserView,
  WhoamiView,
  WorkflowView,
} from '../../shared/types'

// Tree 用 key、TreeSelect 用 value，同一形状两处复用。
type ModuleNode = { title: string; key: string; value: string; children?: ModuleNode[] }

function toTreeNodes(mods: ModuleView[]): ModuleNode[] {
  return mods.map((m) => ({
    title: m.name,
    key: m.id,
    value: m.id,
    children: m.children?.length ? toTreeNodes(m.children) : undefined,
  }))
}

/** 平铺模块树为 id → 模块映射（点击节点取基本信息用）。 */
function flattenModules(mods: ModuleView[], out: Map<string, ModuleView> = new Map()): Map<string, ModuleView> {
  for (const m of mods) {
    out.set(m.id, m)
    if (m.children?.length) flattenModules(m.children, out)
  }
  return out
}

/** 全部模块 id（含子孙），用于表格默认全展开。 */
function collectModuleKeys(mods: ModuleView[], out: string[] = []): string[] {
  for (const m of mods) {
    out.push(m.id)
    if (m.children?.length) collectModuleKeys(m.children, out)
  }
  return out
}

/** 表格行：去掉空的 children 数组，避免渲染出点不开的空展开箭头。 */
function toRows(mods: ModuleView[]): ModuleView[] {
  return mods.map((m) =>
    m.children?.length ? { ...m, children: toRows(m.children) } : { ...m, children: undefined },
  )
}

/** 模块基本信息表单值（建/改共用）。 */
type ModuleInfoFormValues = {
  parentId?: string
  name: string
  sortOrder?: number
  description?: string
  techStack?: string[]
  ownerId?: string
  developers?: string[]
  testers?: string[]
}

/** 产品编辑表单值（名称、描述、默认工作流）。 */
type ProductEditForm = {
  name: string
  description?: string
  defaultIterationWorkflowId: string
  defaultTaskWorkflowId: string
}

function toInfoPayload(v: ModuleInfoFormValues) {
  return {
    description: v.description ?? '',
    techStack: v.techStack ?? [],
    ownerId: v.ownerId ?? '',
    developers: v.developers ?? [],
    testers: v.testers ?? [],
  }
}

export default function ProductDetail() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('products')

  const [moduleOpen, setModuleOpen] = useState(false)
  const [memberOpen, setMemberOpen] = useState(false)
  const [iterationOpen, setIterationOpen] = useState(false)
  const [productEditOpen, setProductEditOpen] = useState(false)
  // 模块详情抽屉：selectedModuleId 非空即打开；moduleEditing 为编辑态。
  const [selectedModuleId, setSelectedModuleId] = useState<string | null>(null)
  const [moduleEditing, setModuleEditing] = useState(false)
  // 模块表格展开项：null 表示「跟随数据默认全展开」，用户手动折叠后转为显式列表。
  const [moduleExpandedKeys, setModuleExpandedKeys] = useState<string[] | null>(null)
  const [productForm] = Form.useForm<ProductEditForm>()
  const [moduleForm] = Form.useForm<ModuleInfoFormValues>()
  const [editForm] = Form.useForm<{ name: string } & Omit<ModuleInfoFormValues, 'parentId' | 'sortOrder' | 'name'>>()
  const [memberForm] = Form.useForm<{ userId: string; role: string }>()
  const [iterationForm] = Form.useForm<
    {
      name: string
      goal?: string
      range: [dayjs.Dayjs, dayjs.Dayjs]
      workflowId?: string
    } & ProviderFormValues
  >()

  const detail = useQuery({
    queryKey: ['product', id],
    queryFn: () => apiGet<ProductDetail>(`/products/${id}`),
  })
  const iterations = useQuery({
    queryKey: ['iterations', id],
    queryFn: () => apiGet<ListEnvelope<IterationView>>(`/products/${id}/iterations`),
  })
  const { data: workflows } = useQuery({
    queryKey: ['workflows'],
    queryFn: () => apiGet<ListEnvelope<WorkflowView>>('/workflows'),
  })

  const wfName = (wfId: string) =>
    (workflows?.items ?? []).find((w) => w.id === wfId)?.name ?? wfId
  const workflowOptions = (scope: string) =>
    (workflows?.items ?? [])
      .filter((w) => w.scope === scope && w.status === 'active')
      .map((w) => ({ value: w.id, label: t('workflowOption', { name: w.name, version: w.version }) }))

  const createModuleMut = useMutation({
    mutationFn: (v: ModuleInfoFormValues) =>
      apiPost<ModuleView>(`/products/${id}/modules`, {
        parentId: v.parentId ?? '',
        name: v.name,
        sortOrder: v.sortOrder ?? 0,
        info: toInfoPayload(v),
      }),
    onSuccess: () => {
      message.success(t('detail.messages.moduleCreated'))
      setModuleOpen(false)
      moduleForm.resetFields()
      // 回到默认全展开，让新建的子模块可见。
      setModuleExpandedKeys(null)
      queryClient.invalidateQueries({ queryKey: ['product', id] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  const updateModuleMut = useMutation({
    mutationFn: (v: { moduleId: string; values: ModuleInfoFormValues }) =>
      apiPatch<ModuleView>(`/products/${id}/modules/${v.moduleId}`, {
        name: v.values.name,
        info: toInfoPayload(v.values),
      }),
    onSuccess: () => {
      message.success(t('detail.messages.moduleSaved'))
      setModuleEditing(false)
      queryClient.invalidateQueries({ queryKey: ['product', id] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  // 删除模块子树：有任务挂靠时后端 409 MODULE_HAS_TASKS，确认后带 force 重试。
  const deleteModuleMut = useMutation({
    mutationFn: (v: { moduleId: string; force: boolean }) =>
      apiDelete(`/products/${id}/modules/${v.moduleId}${v.force ? '?force=true' : ''}`),
    onSuccess: () => {
      message.success(t('detail.messages.moduleDeleted'))
      setSelectedModuleId(null)
      setModuleEditing(false)
      // 子树整体消失，回到默认全展开，避免残留失效 key。
      setModuleExpandedKeys(null)
      queryClient.invalidateQueries({ queryKey: ['product', id] })
    },
    onError: (err: Error) => {
      const apiErr = err as { code?: string; details?: { tasks?: number } }
      if (apiErr.code === 'MODULE_HAS_TASKS') {
        const tasks = apiErr.details?.tasks ?? 0
        Modal.confirm({
          title: t('detail.moduleDeleteBlocked.title'),
          content: t('detail.moduleDeleteBlocked.content', { count: tasks }),
          okText: t('detail.moduleDeleteBlocked.confirm'),
          okButtonProps: { danger: true },
          cancelText: t('common:action.cancel'),
          onOk: () => deleteModuleMut.mutate({ moduleId: selectedModuleId ?? '', force: true }),
        })
        return
      }
      message.error(err.message)
    },
  })

  const upsertMemberMut = useMutation({
    mutationFn: (v: { userId: string; role: string }) =>
      apiPost(`/products/${id}/members`, v),
    onSuccess: () => {
      message.success(t('detail.messages.memberSaved'))
      setMemberOpen(false)
      memberForm.resetFields()
      queryClient.invalidateQueries({ queryKey: ['product', id] })
      queryClient.invalidateQueries({ queryKey: ['members', id] })
      queryClient.invalidateQueries({ queryKey: ['member-candidates', id] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  const removeMemberMut = useMutation({
    mutationFn: (uid: string) => apiDelete(`/products/${id}/members/${uid}`),
    onSuccess: () => {
      message.success(t('common:members.removed'))
      queryClient.invalidateQueries({ queryKey: ['product', id] })
      queryClient.invalidateQueries({ queryKey: ['members', id] })
      queryClient.invalidateQueries({ queryKey: ['member-candidates', id] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  const createIterationMut = useMutation({
    mutationFn: (
      v: { name: string; goal?: string; range: [dayjs.Dayjs, dayjs.Dayjs]; workflowId?: string } & ProviderFormValues,
    ) =>
      apiPost<IterationView>(`/products/${id}/iterations`, {
        name: v.name,
        goal: v.goal ?? '',
        startsOn: v.range[0].format('YYYY-MM-DD'),
        endsOn: v.range[1].format('YYYY-MM-DD'),
        workflowId: v.workflowId ?? '',
        // 迭代级 provider 绑定：成果物必选（inline 亦需显式选择），随迭代固化。
        providers: formToProviders(v),
      }),
    onSuccess: () => {
      message.success(t('detail.messages.iterationCreated'))
      setIterationOpen(false)
      iterationForm.resetFields()
      queryClient.invalidateQueries({ queryKey: ['iterations', id] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  // 当前迭代：在迭代列表里一键设为当前迭代（首页直达），无需先进迭代详情。
  const { data: current } = useQuery({
    queryKey: ['current-iteration'],
    queryFn: () => apiGet<CurrentIterationView>('/current-iteration'),
  })
  const setCurrentMut = useMutation({
    mutationFn: (iterationId: string) =>
      apiPut<IterationView>('/current-iteration', { iterationId }),
    onSuccess: () => {
      message.success(t('detail.messages.currentSet'))
      queryClient.invalidateQueries({ queryKey: ['current-iteration'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  // M3 归档：产品 owner / admin；仍有未收尾迭代时后端 409 并提示原因。
  const { data: whoami } = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  const archiveMut = useMutation({
    mutationFn: () => apiPatch<ProductView>(`/products/${id}`, { archive: true }),
    onSuccess: () => {
      message.success(t('detail.messages.archived'))
      queryClient.invalidateQueries({ queryKey: ['product', id] })
      queryClient.invalidateQueries({ queryKey: ['products'] })
      queryClient.invalidateQueries({ queryKey: ['overview'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  const updateProductMut = useMutation({
    mutationFn: (v: ProductEditForm) =>
      apiPatch<ProductView>(`/products/${id}`, {
        name: v.name,
        description: v.description ?? '',
        defaultIterationWorkflowId: v.defaultIterationWorkflowId,
        defaultTaskWorkflowId: v.defaultTaskWorkflowId,
      }),
    onSuccess: () => {
      message.success(t('detail.messages.saved'))
      setProductEditOpen(false)
      queryClient.invalidateQueries({ queryKey: ['product', id] })
      queryClient.invalidateQueries({ queryKey: ['products'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  // 添加成员改为下拉选择：候选 = 尚未加入本产品的启用成员（产品 owner / admin 可查）。
  const candidates = useQuery({
    queryKey: ['member-candidates', id],
    queryFn: () => apiGet<ListEnvelope<UserView>>(`/products/${id}/member-candidates`),
    enabled: memberOpen,
  })
  const candidateOptions = (candidates.data?.items ?? []).map((u) => ({
    value: u.id,
    label: userLabel(u),
  }))

  if (detail.isError) return <DetailError error={detail.error} />
  if (detail.isPending) return <PageLoading />
  const p = detail.data
  const memberNames = memberNameMap(p.members)
  const moduleIndex = flattenModules(p.modules)
  const allModuleKeys = collectModuleKeys(p.modules)
  const selectedModule = selectedModuleId ? moduleIndex.get(selectedModuleId) : undefined
  // 模块人员字段候选 = 产品成员（owner/member/guest 均可被指定为责任人/开发者/测试者）。
  const memberOptions = p.members.map((m) => ({ value: m.userId, label: userLabel(m) }))
  const myRole = p.members.find((m) => m.userId === whoami?.user.id)?.role
  const myRoles = whoami?.user.roles ?? []
  const isAdmin = myRoles.includes('admin')
  const canManageMembers = isAdmin || myRole === 'owner'
  const canArchive = p.status === 'active' && canManageMembers
  // 与后端对齐：建模块 = 产品 owner/member 且持 pm（或 admin）；改/删模块 = owner（或 admin）。
  const canCreateModule = isAdmin || (myRoles.includes('pm') && (myRole === 'owner' || myRole === 'member'))
  const canEditModule = isAdmin || myRole === 'owner'

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <Card
        extra={
          <Space>
            <Button
              size="small"
              disabled={!canManageMembers}
              title={canManageMembers ? undefined : t('detail.editDisabledHint')}
              onClick={() => {
                productForm.setFieldsValue({
                  name: p.name,
                  description: p.description,
                  defaultIterationWorkflowId: p.defaultIterationWorkflowId,
                  defaultTaskWorkflowId: p.defaultTaskWorkflowId,
                })
                setProductEditOpen(true)
              }}
            >
              {t('common:action.edit')}
            </Button>
            {canArchive ? (
              <Popconfirm
                title={t('detail.archiveConfirm.title')}
                description={t('detail.archiveConfirm.description')}
                onConfirm={() => archiveMut.mutate()}
              >
                <Button size="small" danger loading={archiveMut.isPending}>
                  {t('detail.archive')}
                </Button>
              </Popconfirm>
            ) : null}
          </Space>
        }
      >
        <Typography.Title level={4} style={{ marginTop: 0 }}>
          <Tag>{p.key}</Tag>
          {p.name}
        </Typography.Title>
        <Descriptions
          size="small"
          column={{ xs: 1, sm: 1, md: 2 }}
          items={[
            { key: 'status', label: t('detail.fields.status'), children: p.status === 'active' ? t('productStatus.active') : t('productStatus.archived') },
            { key: 'createdBy', label: t('detail.fields.createdBy'), children: memberNameOf(memberNames, p.createdBy) },
            { key: 'itwf', label: t('detail.fields.defaultIterationWorkflow'), children: wfName(p.defaultIterationWorkflowId) },
            { key: 'tswf', label: t('detail.fields.defaultTaskWorkflow'), children: wfName(p.defaultTaskWorkflowId) },
            {
              key: 'kindwf',
              label: t('detail.fields.taskWorkflowDefaults'),
              children:
                Object.entries(p.taskWorkflowDefaults ?? {}).length > 0
                  ? Object.entries(p.taskWorkflowDefaults)
                      .map(([k, wf]) =>
                        t('detail.workflowPair', { kind: metaLabel(t, taskKindMeta, k), name: wfName(wf) }),
                      )
                      .join(t('detail.pairItemSeparator'))
                  : '—',
            },
            { key: 'created', label: t('detail.fields.createdAt'), children: fmtTime(p.createdAt) },
            { key: 'desc', label: t('detail.fields.description'), span: 'filled', children: p.description || '—' },
          ]}
        />
      </Card>

      <Card
        title={t('detail.iterations.title')}
        extra={<Button size="small" type="primary" onClick={() => setIterationOpen(true)}>{t('detail.iterations.create')}</Button>}
      >
        {iterations.isError ? (
          <ApiErrorBanner error={iterations.error} />
        ) : (
          <Table<IterationView>
            rowKey="id"
            size="small"
            tableLayout="fixed"
            loading={iterations.isPending}
            pagination={false}
            dataSource={iterations.data?.items ?? []}
            onRow={(record) => ({ onClick: () => navigate(`/iterations/${record.id}`), style: { cursor: 'pointer' } })}
            columns={[
              { title: t('detail.iterations.columns.number'), dataIndex: 'number', width: '11%' },
              { title: t('detail.iterations.columns.name'), dataIndex: 'name', width: '18%' },
              {
                title: t('detail.iterations.columns.goal'),
                dataIndex: 'goal',
                width: '28%',
                render: (v: string) =>
                  v ? (
                    <Tooltip title={v} placement="topLeft">
                      <div
                        style={{
                          display: '-webkit-box',
                          WebkitLineClamp: 2,
                          WebkitBoxOrient: 'vertical',
                          overflow: 'hidden',
                          wordBreak: 'break-word',
                          lineHeight: 1.5,
                        }}
                      >
                        {v}
                      </div>
                    </Tooltip>
                  ) : (
                    '—'
                  ),
              },
              {
                title: t('detail.iterations.columns.status'),
                dataIndex: 'status',
                width: '9%',
                render: (v: string) => {
                  const m = iterationStatusMeta[v]
                  return m ? <Tag color={m.color}>{metaLabel(t, iterationStatusMeta, v)}</Tag> : v
                },
              },
              {
                title: t('detail.iterations.columns.range'),
                key: 'range',
                width: '19%',
                render: (_, r) => `${fmtDate(r.startsOn)} ~ ${fmtDate(r.endsOn)}`,
              },
              {
                title: t('detail.iterations.columns.current'),
                key: 'current',
                width: '15%',
                render: (_, r) => {
                  if (r.status !== 'planned' && r.status !== 'active') return '—'
                  if (current?.iteration?.id === r.id) return <Tag color="orange">{t('detail.iterations.currentTag')}</Tag>
                  return (
                    <Button
                      size="small"
                      type="link"
                      style={{ padding: 0 }}
                      loading={setCurrentMut.isPending}
                      onClick={(e) => {
                        e.stopPropagation()
                        setCurrentMut.mutate(r.id)
                      }}
                    >
                      {t('detail.iterations.setCurrent')}
                    </Button>
                  )
                },
              },
            ]}
          />
        )}
      </Card>

      <Card
        title={t('detail.members.title', { count: p.members.length })}
        extra={
          <Button
            size="small"
            onClick={() => setMemberOpen(true)}
            disabled={!canManageMembers}
            title={canManageMembers ? undefined : t('detail.members.addDisabledHint')}
          >
            {t('common:members.add')}
          </Button>
        }
      >
        <Table<MemberView>
          rowKey="userId"
          scroll={{ x: 'max-content' }}
          size="small"
          pagination={false}
          dataSource={p.members}
          columns={[
            {
              title: t('detail.members.columns.member'),
              key: 'user',
              render: (_, r) => userLabel(r),
            },
            {
              title: t('detail.members.columns.role'),
              dataIndex: 'role',
              width: 150,
              render: (v: string, record) => {
                // 有管理权时可直接改角色（复用 upsert 接口）；否则只读展示。
                if (!canManageMembers) {
                  const m = memberRoleMeta[v]
                  return m ? <Tag color={m.color}>{metaLabel(t, memberRoleMeta, v)}</Tag> : v
                }
                return (
                  <Select
                    size="small"
                    value={v}
                    style={{ width: 120 }}
                    loading={upsertMemberMut.isPending}
                    onChange={(role) =>
                      upsertMemberMut.mutate({ userId: record.userId, role })
                    }
                    options={MEMBER_ROLES.map((r) => ({
                      value: r,
                      label: metaLabel(t, memberRoleMeta, r),
                    }))}
                  />
                )
              },
            },
            { title: t('detail.members.columns.joinedAt'), dataIndex: 'createdAt', width: 160, render: (v: string) => fmtTime(v) },
            {
              title: t('detail.members.columns.actions'),
              key: 'op',
              width: 90,
              render: (_, record) => (
                <Popconfirm
                  title={t('common:members.removeConfirm')}
                  description={t('detail.members.removeConfirmDescription')}
                  onConfirm={() => removeMemberMut.mutate(record.userId)}
                >
                  <Button size="small" danger>
                    {t('common:members.remove')}
                  </Button>
                </Popconfirm>
              ),
            },
          ]}
        />
      </Card>

      <Card
        title={t('detail.modules.title', { count: moduleIndex.size })}
        extra={
          <Button
            size="small"
            disabled={!canCreateModule}
            title={canCreateModule ? undefined : t('detail.modules.createDisabledHint')}
            onClick={() => setModuleOpen(true)}
          >
            {t('detail.modules.create')}
          </Button>
        }
      >
        {p.modules.length ? (
          <Table<ModuleView>
            rowKey="id"
            size="small"
            pagination={false}
            scroll={{ x: 1000 }}
            tableLayout="fixed"
            dataSource={toRows(p.modules)}
            expandable={{
              expandedRowKeys: moduleExpandedKeys ?? allModuleKeys,
              onExpandedRowsChange: (keys) => setModuleExpandedKeys(keys.map(String)),
            }}
            onRow={(record) => ({
              onClick: () => {
                setSelectedModuleId(record.id)
                setModuleEditing(false)
              },
              style: { cursor: 'pointer' },
            })}
            columns={[
              {
                title: t('detail.modules.columns.name'),
                dataIndex: 'name',
                width: 260,
                render: (v: string) => <Typography.Text strong>{v}</Typography.Text>,
              },
              {
                title: t('detail.modules.columns.owner'),
                dataIndex: 'ownerId',
                width: 140,
                ellipsis: true,
                render: (v: string) => memberNameOf(memberNames, v),
              },
              {
                title: t('detail.modules.columns.techStack'),
                dataIndex: 'techStack',
                width: 240,
                render: (v: string[]) =>
                  v.length ? (
                    // 单行裁切，避免标签换行把行高撑开；悬停看全量。
                    <div
                      title={v.join(t('detail.listSeparator'))}
                      style={{ display: 'flex', gap: 4, overflow: 'hidden', whiteSpace: 'nowrap' }}
                    >
                      {v.map((tech) => (
                        <Tag key={tech} color="blue" style={{ marginInlineEnd: 0 }}>
                          {tech}
                        </Tag>
                      ))}
                    </div>
                  ) : (
                    '—'
                  ),
              },
              {
                // 说明单行展示，超长由 ellipsis 省略（悬停 title 看全文）。
                title: t('detail.modules.columns.description'),
                dataIndex: 'description',
                ellipsis: true,
                render: (v: string) => v || '—',
              },
              {
                title: t('detail.modules.columns.actions'),
                key: 'op',
                width: 80,
                render: (_, record) => (
                  <Button
                    size="small"
                    type="link"
                    style={{ padding: 0 }}
                    onClick={(e) => {
                      e.stopPropagation()
                      setSelectedModuleId(record.id)
                      setModuleEditing(true)
                      editForm.setFieldsValue({
                        name: record.name,
                        description: record.description,
                        techStack: record.techStack ?? [],
                        ownerId: record.ownerId || undefined,
                        developers: record.developers ?? [],
                        testers: record.testers ?? [],
                      })
                    }}
                  >
                    {t('common:action.edit')}
                  </Button>
                ),
              },
            ]}
          />
        ) : (
          <Typography.Text type="secondary">{t('detail.modules.empty')}</Typography.Text>
        )}
      </Card>

      <Modal
        title={t('detail.modules.create')}
        open={moduleOpen}
        onCancel={() => setModuleOpen(false)}
        confirmLoading={createModuleMut.isPending}
        onOk={() => moduleForm.submit()}
        destroyOnHidden
      >
        <Form form={moduleForm} layout="vertical" onFinish={(v) => createModuleMut.mutate(v)} style={{ marginTop: 16 }}>
          <Form.Item name="parentId" label={t('detail.modules.parentLabel')} initialValue="">
            <TreeSelect
              allowClear
              treeDefaultExpandAll
              placeholder={t('detail.modules.parentPlaceholder')}
              treeData={toTreeNodes(p.modules)}
            />
          </Form.Item>
          <Form.Item name="name" label={t('detail.modules.nameLabel')} rules={[{ required: true, message: t('detail.modules.nameRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="sortOrder" label={t('detail.modules.sortOrderLabel')} initialValue={0}>
            <InputNumber min={0} />
          </Form.Item>
          <ModuleInfoFields memberOptions={memberOptions} />
        </Form>
      </Modal>

      <ModuleInfoDrawer
        module={selectedModule}
        memberNames={memberNames}
        memberOptions={memberOptions}
        canEdit={canEditModule}
        editing={moduleEditing}
        saving={updateModuleMut.isPending}
        deleting={deleteModuleMut.isPending}
        onStartEdit={() => {
          setModuleEditing(true)
          editForm.setFieldsValue({
            name: selectedModule?.name,
            description: selectedModule?.description,
            techStack: selectedModule?.techStack ?? [],
            ownerId: selectedModule?.ownerId || undefined,
            developers: selectedModule?.developers ?? [],
            testers: selectedModule?.testers ?? [],
          })
        }}
        onCancelEdit={() => setModuleEditing(false)}
        onSave={(v) => selectedModule && updateModuleMut.mutate({ moduleId: selectedModule.id, values: v })}
        onDelete={() => selectedModule && deleteModuleMut.mutate({ moduleId: selectedModule.id, force: false })}
        onClose={() => {
          setSelectedModuleId(null)
          setModuleEditing(false)
        }}
        form={editForm}
      />

      <Modal
        title={t('common:members.add')}
        open={memberOpen}
        onCancel={() => setMemberOpen(false)}
        confirmLoading={upsertMemberMut.isPending}
        onOk={() => memberForm.submit()}
        destroyOnHidden
      >
        <Form form={memberForm} layout="vertical" onFinish={(v) => upsertMemberMut.mutate(v)} style={{ marginTop: 16 }}>
          <Form.Item
            name="userId"
            label={t('common:members.selectMember')}
            rules={[{ required: true, message: t('common:members.selectMemberRequired') }]}
            extra={candidates.isError ? t('detail.members.candidatesLoadFailed') : undefined}
          >
            <Select
              showSearch
              optionFilterProp="label"
              placeholder={t('common:members.searchPlaceholder')}
              loading={candidates.isPending}
              options={candidateOptions}
              notFoundContent={candidates.isPending ? t('common:action.loading') : t('detail.members.noAddable')}
            />
          </Form.Item>
          <Form.Item name="role" label={t('detail.members.columns.role')} initialValue="member" rules={[{ required: true }]}>
            <Select
              options={MEMBER_ROLES.map((r) => ({
                value: r,
                label: metaLabel(t, memberRoleMeta, r),
              }))}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('detail.productEdit.title')}
        open={productEditOpen}
        onCancel={() => setProductEditOpen(false)}
        confirmLoading={updateProductMut.isPending}
        onOk={() => productForm.submit()}
        destroyOnHidden
      >
        <Form
          form={productForm}
          layout="vertical"
          onFinish={(v: ProductEditForm) => updateProductMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item name="name" label={t('detail.productEdit.nameLabel')} rules={[{ required: true, message: t('detail.productEdit.nameRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="description" label={t('detail.productEdit.descriptionLabel')}>
            <Input.TextArea rows={3} />
          </Form.Item>
          <Form.Item
            name="defaultIterationWorkflowId"
            label={t('detail.productEdit.iterationWorkflowLabel')}
            rules={[{ required: true, message: t('detail.productEdit.iterationWorkflowRequired') }]}
          >
            <Select placeholder={t('detail.productEdit.iterationWorkflowPlaceholder')} options={workflowOptions('iteration')} />
          </Form.Item>
          <Form.Item
            name="defaultTaskWorkflowId"
            label={t('detail.productEdit.taskWorkflowLabel')}
            rules={[{ required: true, message: t('detail.productEdit.taskWorkflowRequired') }]}
          >
            <Select placeholder={t('detail.productEdit.taskWorkflowPlaceholder')} options={workflowOptions('task')} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('detail.iterations.create')}
        open={iterationOpen}
        onCancel={() => setIterationOpen(false)}
        confirmLoading={createIterationMut.isPending}
        onOk={() => iterationForm.submit()}
        destroyOnHidden
      >
        <Form form={iterationForm} layout="vertical" onFinish={(v) => createIterationMut.mutate(v)} style={{ marginTop: 16 }}>
          <Form.Item name="name" label={t('detail.iterations.nameLabel')} rules={[{ required: true, message: t('detail.iterations.nameRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="goal" label={t('detail.iterations.goalLabel')}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item
            name="range"
            label={t('detail.iterations.rangeLabel')}
            rules={[{ required: true, message: t('detail.iterations.rangeRequired') }]}
          >
            <DatePicker.RangePicker style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="workflowId" label={t('detail.iterations.workflowLabel')}>
            <Select
              allowClear
              placeholder={t('detail.iterations.workflowPlaceholder')}
              options={(workflows?.items ?? [])
                .filter((w) => w.scope === 'iteration' && w.status === 'active')
                .map((w) => ({ value: w.id, label: t('workflowOption', { name: w.name, version: w.version }) }))}
            />
          </Form.Item>
          <ProviderBindingFields />
        </Form>
      </Modal>
    </div>
  )
}

/** 模块基本信息表单字段（新建/编辑共用）。人员候选为产品成员。 */
function ModuleInfoFields({ memberOptions }: { memberOptions: { value: string; label: string }[] }) {
  const { t } = useTranslation('products')
  return (
    <>
      <Form.Item name="description" label={t('detail.modules.info.descriptionLabel')}>
        <Input.TextArea rows={3} maxLength={2000} showCount placeholder={t('detail.modules.info.descriptionPlaceholder')} />
      </Form.Item>
      <Form.Item name="techStack" label={t('detail.modules.info.techStackLabel')}>
        <Select
          mode="tags"
          allowClear
          placeholder={t('detail.modules.info.techStackPlaceholder')}
          tokenSeparators={[',', ' ']}
        />
      </Form.Item>
      <Form.Item name="ownerId" label={t('detail.modules.info.ownerLabel')}>
        <Select
          allowClear
          showSearch
          optionFilterProp="label"
          placeholder={t('detail.modules.info.ownerPlaceholder')}
          options={memberOptions}
        />
      </Form.Item>
      <Form.Item name="developers" label={t('detail.modules.info.developersLabel')}>
        <Select mode="multiple" allowClear showSearch optionFilterProp="label" options={memberOptions} />
      </Form.Item>
      <Form.Item name="testers" label={t('detail.modules.info.testersLabel')}>
        <Select mode="multiple" allowClear showSearch optionFilterProp="label" options={memberOptions} />
      </Form.Item>
    </>
  )
}

/** 模块详情抽屉：查看基本信息，可进入编辑态或删除（有任务挂靠时二次确认）。 */
function ModuleInfoDrawer({
  module,
  memberNames,
  memberOptions,
  canEdit,
  editing,
  saving,
  deleting,
  onStartEdit,
  onCancelEdit,
  onSave,
  onDelete,
  onClose,
  form,
}: {
  module?: ModuleView
  memberNames: Record<string, string>
  memberOptions: { value: string; label: string }[]
  canEdit: boolean
  editing: boolean
  saving: boolean
  deleting: boolean
  onStartEdit: () => void
  onCancelEdit: () => void
  onSave: (v: { name: string } & Record<string, unknown>) => void
  onDelete: () => void
  onClose: () => void
  form: FormInstance
}) {
  const { t } = useTranslation('products')
  if (!module) return null
  const names = (ids: string[]) =>
    ids.length ? ids.map((uid) => memberNameOf(memberNames, uid)).join(t('detail.listSeparator')) : '—'
  return (
    <Drawer
      open={Boolean(module)}
      onClose={onClose}
      width={480}
      title={
        <Space>
          <span>{module.name}</span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {module.path}
          </Typography.Text>
        </Space>
      }
      extra={
        editing || !canEdit ? undefined : (
          <Space>
            <Button size="small" onClick={onStartEdit}>
              {t('common:action.edit')}
            </Button>
            <Popconfirm
              title={t('detail.modules.deleteConfirm.title')}
              description={t('detail.modules.deleteConfirm.description')}
              okText={t('common:action.delete')}
              okButtonProps={{ danger: true }}
              onConfirm={onDelete}
            >
              <Button size="small" danger loading={deleting}>
                {t('common:action.delete')}
              </Button>
            </Popconfirm>
          </Space>
        )
      }
    >
      {editing ? (
        <Form form={form} layout="vertical" onFinish={(v) => onSave(v as { name: string } & Record<string, unknown>)}>
          <Form.Item name="name" label={t('detail.modules.nameLabel')} rules={[{ required: true, message: t('detail.modules.nameRequired') }]}>
            <Input />
          </Form.Item>
          <ModuleInfoFields memberOptions={memberOptions} />
          <Form.Item style={{ marginBottom: 0, textAlign: 'right' }}>
            <Space>
              <Button onClick={onCancelEdit}>{t('common:action.cancel')}</Button>
              <Button type="primary" htmlType="submit" loading={saving}>
                {t('common:action.save')}
              </Button>
            </Space>
          </Form.Item>
        </Form>
      ) : (
        <Descriptions
          column={1}
          size="small"
          items={[
            { key: 'desc', label: t('detail.modules.info.descriptionLabel'), children: module.description || '—' },
            {
              key: 'tech',
              label: t('detail.modules.columns.techStack'),
              children: module.techStack.length
                ? module.techStack.map((tech) => (
                    <Tag key={tech} color="blue">
                      {tech}
                    </Tag>
                  ))
                : '—',
            },
            { key: 'owner', label: t('detail.modules.info.ownerLabel'), children: memberNameOf(memberNames, module.ownerId) },
            { key: 'devs', label: t('detail.modules.info.developers'), children: names(module.developers) },
            { key: 'testers', label: t('detail.modules.info.testers'), children: names(module.testers) },
          ]}
        />
      )}
    </Drawer>
  )
}
