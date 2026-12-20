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
import { useNavigate, useParams } from 'react-router'
import { apiDelete, apiGet, apiPatch, apiPost, apiPut } from '../../shared/api'
import { fmtDate, fmtTime, iterationStatusMeta, memberRoleMeta, memberNameMap, memberNameOf, MEMBER_ROLES, taskKindMeta, userLabel } from '../../shared/status'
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
      .map((w) => ({ value: w.id, label: `${w.name}（v${w.version}）` }))

  const createModuleMut = useMutation({
    mutationFn: (v: ModuleInfoFormValues) =>
      apiPost<ModuleView>(`/products/${id}/modules`, {
        parentId: v.parentId ?? '',
        name: v.name,
        sortOrder: v.sortOrder ?? 0,
        info: toInfoPayload(v),
      }),
    onSuccess: () => {
      message.success('模块已创建')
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
      message.success('模块已保存')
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
      message.success('模块已删除')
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
          title: '该模块子树内有任务挂靠',
          content: `共 ${tasks} 个任务挂靠此模块子树。强制删除会解除挂靠关系（任务本身保留），确认删除？`,
          okText: '强制删除',
          okButtonProps: { danger: true },
          cancelText: '取消',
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
      message.success('成员已保存')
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
      message.success('成员已移除')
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
      message.success('迭代已创建')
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
      message.success('已设为当前迭代，登录后首页直接进入')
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
      message.success('产品已归档')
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
      message.success('产品已保存')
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
              title={canManageMembers ? undefined : '仅产品负责人或管理员可编辑'}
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
              编辑
            </Button>
            {canArchive ? (
              <Popconfirm
                title="确认归档该产品？"
                description="归档后只读保留历史；仍有未收尾迭代时会拒绝"
                onConfirm={() => archiveMut.mutate()}
              >
                <Button size="small" danger loading={archiveMut.isPending}>
                  归档产品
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
            { key: 'status', label: '状态', children: p.status === 'active' ? '活跃' : '已归档' },
            { key: 'createdBy', label: '创建人', children: memberNameOf(memberNames, p.createdBy) },
            { key: 'itwf', label: '默认迭代工作流', children: wfName(p.defaultIterationWorkflowId) },
            { key: 'tswf', label: '默认任务工作流', children: wfName(p.defaultTaskWorkflowId) },
            {
              key: 'kindwf',
              label: '按类型默认任务流',
              children:
                Object.entries(p.taskWorkflowDefaults ?? {}).length > 0
                  ? Object.entries(p.taskWorkflowDefaults)
                      .map(([k, wf]) => `${taskKindMeta[k]?.label ?? k}：${wfName(wf)}`)
                      .join('；')
                  : '—',
            },
            { key: 'created', label: '创建时间', children: fmtTime(p.createdAt) },
            { key: 'desc', label: '描述', span: 'filled', children: p.description || '—' },
          ]}
        />
      </Card>

      <Card
        title="迭代"
        extra={<Button size="small" type="primary" onClick={() => setIterationOpen(true)}>新建迭代</Button>}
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
              { title: '编号', dataIndex: 'number', width: '11%' },
              { title: '名称', dataIndex: 'name', width: '18%' },
              {
                title: '目标',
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
                title: '状态',
                dataIndex: 'status',
                width: '9%',
                render: (v: string) => {
                  const m = iterationStatusMeta[v]
                  return m ? <Tag color={m.color}>{m.label}</Tag> : v
                },
              },
              {
                title: '起止',
                key: 'range',
                width: '19%',
                render: (_, r) => `${fmtDate(r.startsOn)} ~ ${fmtDate(r.endsOn)}`,
              },
              {
                title: '当前迭代',
                key: 'current',
                width: '15%',
                render: (_, r) => {
                  if (r.status !== 'planned' && r.status !== 'active') return '—'
                  if (current?.iteration?.id === r.id) return <Tag color="orange">当前迭代</Tag>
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
                      设为当前
                    </Button>
                  )
                },
              },
            ]}
          />
        )}
      </Card>

      <Card
        title={`成员（${p.members.length}）`}
        extra={
          <Button
            size="small"
            onClick={() => setMemberOpen(true)}
            disabled={!canManageMembers}
            title={canManageMembers ? undefined : '仅产品负责人或管理员可添加成员'}
          >
            添加成员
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
              title: '成员',
              key: 'user',
              render: (_, r) => userLabel(r),
            },
            {
              title: '产品角色',
              dataIndex: 'role',
              width: 150,
              render: (v: string, record) => {
                // 有管理权时可直接改角色（复用 upsert 接口）；否则只读展示。
                if (!canManageMembers) {
                  const m = memberRoleMeta[v]
                  return m ? <Tag color={m.color}>{m.label}</Tag> : v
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
                      label: memberRoleMeta[r]?.label ?? r,
                    }))}
                  />
                )
              },
            },
            { title: '加入时间', dataIndex: 'createdAt', width: 160, render: (v: string) => fmtTime(v) },
            {
              title: '操作',
              key: 'op',
              width: 90,
              render: (_, record) => (
                <Popconfirm
                  title="确认移除该成员？"
                  description="其未终结任务需先转派，移除失败会提示原因"
                  onConfirm={() => removeMemberMut.mutate(record.userId)}
                >
                  <Button size="small" danger>
                    移除
                  </Button>
                </Popconfirm>
              ),
            },
          ]}
        />
      </Card>

      <Card
        title={`模块（${moduleIndex.size}）`}
        extra={
          <Button
            size="small"
            disabled={!canCreateModule}
            title={canCreateModule ? undefined : '需要产品成员身份并持 pm 角色，或管理员'}
            onClick={() => setModuleOpen(true)}
          >
            新建模块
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
                title: '模块名称',
                dataIndex: 'name',
                width: 260,
                render: (v: string) => <Typography.Text strong>{v}</Typography.Text>,
              },
              {
                title: '主要责任人',
                dataIndex: 'ownerId',
                width: 140,
                ellipsis: true,
                render: (v: string) => memberNameOf(memberNames, v),
              },
              {
                title: '技术栈',
                dataIndex: 'techStack',
                width: 240,
                render: (v: string[]) =>
                  v.length ? (
                    // 单行裁切，避免标签换行把行高撑开；悬停看全量。
                    <div
                      title={v.join('、')}
                      style={{ display: 'flex', gap: 4, overflow: 'hidden', whiteSpace: 'nowrap' }}
                    >
                      {v.map((t) => (
                        <Tag key={t} color="blue" style={{ marginInlineEnd: 0 }}>
                          {t}
                        </Tag>
                      ))}
                    </div>
                  ) : (
                    '—'
                  ),
              },
              {
                // 说明单行展示，超长由 ellipsis 省略（悬停 title 看全文）。
                title: '模块说明',
                dataIndex: 'description',
                ellipsis: true,
                render: (v: string) => v || '—',
              },
              {
                title: '操作',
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
                    编辑
                  </Button>
                ),
              },
            ]}
          />
        ) : (
          <Typography.Text type="secondary">暂无模块</Typography.Text>
        )}
      </Card>

      <Modal
        title="新建模块"
        open={moduleOpen}
        onCancel={() => setModuleOpen(false)}
        confirmLoading={createModuleMut.isPending}
        onOk={() => moduleForm.submit()}
        destroyOnHidden
      >
        <Form form={moduleForm} layout="vertical" onFinish={(v) => createModuleMut.mutate(v)} style={{ marginTop: 16 }}>
          <Form.Item name="parentId" label="父模块（不选则建在根级）" initialValue="">
            <TreeSelect
              allowClear
              treeDefaultExpandAll
              placeholder="根级"
              treeData={toTreeNodes(p.modules)}
            />
          </Form.Item>
          <Form.Item name="name" label="模块名" rules={[{ required: true, message: '请输入模块名' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="sortOrder" label="排序号" initialValue={0}>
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
        title="添加成员"
        open={memberOpen}
        onCancel={() => setMemberOpen(false)}
        confirmLoading={upsertMemberMut.isPending}
        onOk={() => memberForm.submit()}
        destroyOnHidden
      >
        <Form form={memberForm} layout="vertical" onFinish={(v) => upsertMemberMut.mutate(v)} style={{ marginTop: 16 }}>
          <Form.Item
            name="userId"
            label="选择成员"
            rules={[{ required: true, message: '请选择成员' }]}
            extra={candidates.isError ? '候选列表加载失败，请重试' : undefined}
          >
            <Select
              showSearch
              optionFilterProp="label"
              placeholder="输入姓名或用户名搜索"
              loading={candidates.isPending}
              options={candidateOptions}
              notFoundContent={candidates.isPending ? '加载中…' : '没有可加入的成员'}
            />
          </Form.Item>
          <Form.Item name="role" label="产品角色" initialValue="member" rules={[{ required: true }]}>
            <Select
              options={MEMBER_ROLES.map((r) => ({
                value: r,
                label: memberRoleMeta[r]?.label ?? r,
              }))}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="编辑产品"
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
          <Form.Item name="name" label="产品名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="description" label="描述">
            <Input.TextArea rows={3} />
          </Form.Item>
          <Form.Item
            name="defaultIterationWorkflowId"
            label="默认迭代工作流"
            rules={[{ required: true, message: '请选择默认迭代工作流' }]}
          >
            <Select placeholder="选择迭代工作流" options={workflowOptions('iteration')} />
          </Form.Item>
          <Form.Item
            name="defaultTaskWorkflowId"
            label="默认任务工作流"
            rules={[{ required: true, message: '请选择默认任务工作流' }]}
          >
            <Select placeholder="选择任务工作流" options={workflowOptions('task')} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="新建迭代"
        open={iterationOpen}
        onCancel={() => setIterationOpen(false)}
        confirmLoading={createIterationMut.isPending}
        onOk={() => iterationForm.submit()}
        destroyOnHidden
      >
        <Form form={iterationForm} layout="vertical" onFinish={(v) => createIterationMut.mutate(v)} style={{ marginTop: 16 }}>
          <Form.Item name="name" label="迭代名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="goal" label="目标">
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item
            name="range"
            label="起止日期"
            rules={[{ required: true, message: '请选择起止日期' }]}
          >
            <DatePicker.RangePicker style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="workflowId" label="生命周期工作流（不选则用产品默认）">
            <Select
              allowClear
              placeholder="产品默认"
              options={(workflows?.items ?? [])
                .filter((w) => w.scope === 'iteration' && w.status === 'active')
                .map((w) => ({ value: w.id, label: `${w.name}（v${w.version}）` }))}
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
  return (
    <>
      <Form.Item name="description" label="功能简介">
        <Input.TextArea rows={3} maxLength={2000} showCount placeholder="该模块负责什么、边界在哪" />
      </Form.Item>
      <Form.Item name="techStack" label="技术栈（标签，可多选/自由输入）">
        <Select
          mode="tags"
          allowClear
          placeholder="如 go、react、postgresql"
          tokenSeparators={[',', ' ']}
        />
      </Form.Item>
      <Form.Item name="ownerId" label="主要责任人">
        <Select
          allowClear
          showSearch
          optionFilterProp="label"
          placeholder="未指定"
          options={memberOptions}
        />
      </Form.Item>
      <Form.Item name="developers" label="开发者（可多选）">
        <Select mode="multiple" allowClear showSearch optionFilterProp="label" options={memberOptions} />
      </Form.Item>
      <Form.Item name="testers" label="测试者（可多选）">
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
  if (!module) return null
  const names = (ids: string[]) =>
    ids.length ? ids.map((uid) => memberNameOf(memberNames, uid)).join('、') : '—'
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
              编辑
            </Button>
            <Popconfirm
              title="确认删除该模块？"
              description="将删除整棵子模块树；有任务挂靠时会再次确认"
              okText="删除"
              okButtonProps={{ danger: true }}
              onConfirm={onDelete}
            >
              <Button size="small" danger loading={deleting}>
                删除
              </Button>
            </Popconfirm>
          </Space>
        )
      }
    >
      {editing ? (
        <Form form={form} layout="vertical" onFinish={(v) => onSave(v as { name: string } & Record<string, unknown>)}>
          <Form.Item name="name" label="模块名" rules={[{ required: true, message: '请输入模块名' }]}>
            <Input />
          </Form.Item>
          <ModuleInfoFields memberOptions={memberOptions} />
          <Form.Item style={{ marginBottom: 0, textAlign: 'right' }}>
            <Space>
              <Button onClick={onCancelEdit}>取消</Button>
              <Button type="primary" htmlType="submit" loading={saving}>
                保存
              </Button>
            </Space>
          </Form.Item>
        </Form>
      ) : (
        <Descriptions
          column={1}
          size="small"
          items={[
            { key: 'desc', label: '功能简介', children: module.description || '—' },
            {
              key: 'tech',
              label: '技术栈',
              children: module.techStack.length
                ? module.techStack.map((t) => (
                    <Tag key={t} color="blue">
                      {t}
                    </Tag>
                  ))
                : '—',
            },
            { key: 'owner', label: '主要责任人', children: memberNameOf(memberNames, module.ownerId) },
            { key: 'devs', label: '开发者', children: names(module.developers) },
            { key: 'testers', label: '测试者', children: names(module.testers) },
          ]}
        />
      )}
    </Drawer>
  )
}
