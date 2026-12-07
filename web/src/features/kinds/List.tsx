// 材料类型（pm / admin，侧栏「流程配置」）：内置类型由迁移 seed，自定义类型在此维护。
// 类型定义决定门禁材料的允许来源（不变量 14）与「单份 / 台账」语义；
// 删除是严格守卫——内置不可删，被工作流模板或存量材料引用时不可删，只能归档；删除入口仅 admin。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  App,
  Button,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
} from 'antd'
import { useState } from 'react'
import { apiDelete, apiGet, apiPatch, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import type { ArtifactKindView, ListEnvelope, WhoamiView } from '../../shared/types'
import { ApiErrorBanner } from '../../shared/ui'

/** 材料类型允许声明的来源（redmine 仅用于流程记录，不承载材料）。 */
const MATERIAL_PROVIDERS = [
  { value: 'outline', label: 'outline（知识库）' },
  { value: 'inline', label: 'inline（平台内 Markdown）' },
  { value: 'git', label: 'git（代码库）' },
  { value: 'svn', label: 'svn（代码库）' },
  { value: 'file', label: 'file（附件）' },
  { value: 'url', label: 'url（外链）' },
]

interface KindForm {
  key: string
  label: string
  description?: string
  providers: string[]
  multi: boolean
  archived?: boolean
}

export default function ArtifactKindList() {
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [form] = Form.useForm<KindForm>()
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<ArtifactKindView | null>(null)
  const [open, setOpen] = useState(false)

  const query = useQuery({
    queryKey: ['artifact-kinds', 'all'],
    queryFn: () => apiGet<ListEnvelope<ArtifactKindView>>('/artifact-kinds?includeArchived=true'),
  })
  const items = query.data?.items ?? []
  // 删除（不可恢复）只开放给 admin，避免 PM 看到必 403 的入口。
  const { data: whoami } = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  const canDelete = whoami?.user.roles.includes('admin') ?? false

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['artifact-kinds'] })
  }

  const createMut = useMutation({
    mutationFn: (v: KindForm) =>
      apiPost<ArtifactKindView>('/artifact-kinds', {
        key: v.key.trim(),
        label: v.label.trim(),
        description: (v.description ?? '').trim(),
        providers: v.providers,
        multi: v.multi,
      }),
    onSuccess: () => {
      message.success('材料类型已创建')
      setOpen(false)
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const updateMut = useMutation({
    mutationFn: (v: { key: string; body: Record<string, unknown> }) =>
      apiPatch<ArtifactKindView>(`/artifact-kinds/${v.key}`, v.body),
    onSuccess: () => {
      message.success('材料类型已更新')
      setOpen(false)
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const deleteMut = useMutation({
    mutationFn: (key: string) => apiDelete(`/artifact-kinds/${key}`),
    onSuccess: () => {
      message.success('材料类型已删除')
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const toggleArchivedMut = useMutation({
    mutationFn: (v: { key: string; archived: boolean }) =>
      apiPatch<ArtifactKindView>(`/artifact-kinds/${v.key}`, { archived: v.archived }),
    onSuccess: (_data, v) => {
      message.success(v.archived ? '已归档（新建材料时不再出现）' : '已恢复')
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const openCreate = () => {
    setCreating(true)
    setEditing(null)
    form.resetFields()
    form.setFieldsValue({ providers: ['inline'], multi: false })
    setOpen(true)
  }

  const openEdit = (row: ArtifactKindView) => {
    setCreating(false)
    setEditing(row)
    form.resetFields()
    form.setFieldsValue({
      key: row.key,
      label: row.label,
      description: row.description,
      providers: row.providers,
      multi: row.multi,
      archived: row.archived,
    })
    setOpen(true)
  }

  const submit = async () => {
    const v = await form.validateFields()
    if (creating) {
      createMut.mutate(v)
      return
    }
    if (!editing) return
    const body: Record<string, unknown> = {
      label: v.label.trim(),
      description: (v.description ?? '').trim(),
    }
    if (!editing.builtin) body.providers = v.providers
    body.archived = v.archived ?? false
    updateMut.mutate({ key: editing.key, body })
  }

  return (
    <div>
      <Typography.Title level={4} style={{ marginTop: 0 }}>
        材料类型
      </Typography.Title>
      <Space direction="vertical" size={12} style={{ width: '100%' }}>
        <Typography.Text type="secondary">
          材料类型决定门禁材料的允许来源与单份/台账语义。内置类型不可删除；被工作流模板或存量材料
          引用的类型不可删除/归档，只能先解除引用（归档后既有数据仍可读，但新建下拉框不再出现）。
        </Typography.Text>
        {query.isError && <ApiErrorBanner error={query.error as Error} />}
        <Space>
          <Button type="primary" onClick={openCreate}>
            新建材料类型
          </Button>
          <Button onClick={invalidate}>刷新</Button>
        </Space>
        <Table<ArtifactKindView>
          rowKey="key"
          scroll={{ x: 'max-content' }}
          size="small"
          loading={query.isPending}
          dataSource={items}
          pagination={false}
          columns={[
            {
              title: 'Key',
              dataIndex: 'key',
              width: 180,
              render: (key: string) => <Typography.Text code>{key}</Typography.Text>,
            },
            { title: '名称', dataIndex: 'label', width: 140 },
            {
              title: '允许来源',
              dataIndex: 'providers',
              render: (ps: string[]) => (
                <Space size={4} wrap>
                  {ps.map((p) => (
                    <Tag key={p}>{p}</Tag>
                  ))}
                </Space>
              ),
            },
            {
              title: '基数',
              dataIndex: 'multi',
              width: 110,
              render: (multi: boolean) =>
                multi ? <Tag color="purple">台账（多份）</Tag> : <Tag>单份</Tag>,
            },
            {
              title: '状态',
              width: 150,
              render: (_: unknown, row) => (
                <Space size={4} wrap>
                  {row.builtin ? <Tag color="blue">内置</Tag> : <Tag>自定义</Tag>}
                  {row.archived ? <Tag color="default">已归档</Tag> : <Tag color="green">启用</Tag>}
                </Space>
              ),
            },
            {
              title: '更新时间',
              dataIndex: 'updatedAt',
              width: 150,
              render: (v?: string) => (v ? fmtTime(v) : '—'),
            },
            {
              title: '操作',
              width: 220,
              render: (_: unknown, row) => (
                <Space size={4} wrap>
                  <Button size="small" type="link" onClick={() => openEdit(row)}>
                    编辑
                  </Button>
                  <Button
                    size="small"
                    type="link"
                    onClick={() => toggleArchivedMut.mutate({ key: row.key, archived: !row.archived })}
                  >
                    {row.archived ? '恢复' : '归档'}
                  </Button>
                  {canDelete && (
                    <Popconfirm
                      title={`删除材料类型 ${row.key}？`}
                      description="只有从未被模板/材料引用过的自定义类型才能删除；被引用时会提示占用情况。"
                      okText="删除"
                      okButtonProps={{ danger: true }}
                      onConfirm={() => deleteMut.mutate(row.key)}
                      disabled={row.builtin}
                    >
                      <Button size="small" type="link" danger disabled={row.builtin}>
                        删除
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
              ),
            },
          ]}
        />
      </Space>

      <Modal
        open={open}
        title={creating ? '新建材料类型' : `编辑材料类型 · ${editing?.key ?? ''}`}
        onCancel={() => setOpen(false)}
        onOk={submit}
        confirmLoading={createMut.isPending || updateMut.isPending}
        okText={creating ? '创建' : '保存'}
        destroyOnHidden
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="key"
            label="Key（不可变）"
            rules={[
              { required: true, message: '请填写 key' },
              {
                pattern: /^[a-z][a-z0-9_]{1,49}$/,
                message: '小写字母开头的 snake_case（2–50 位，仅 a-z0-9_）',
              },
            ]}
          >
            <Input disabled={!creating} placeholder="如 customer_note" />
          </Form.Item>
          <Form.Item
            name="label"
            label="显示名称"
            rules={[{ required: true, message: '请填写显示名称' }, { max: 40 }]}
          >
            <Input placeholder="如 客户会议记录" />
          </Form.Item>
          <Form.Item name="description" label="说明（可选）">
            <Input.TextArea rows={2} placeholder="这类材料用于什么场景、期望包含哪些内容" />
          </Form.Item>
          <Form.Item
            name="providers"
            label="允许来源"
            rules={[{ required: true, message: '至少选择一个来源' }]}
            extra={editing?.builtin ? '内置类型的允许来源不可修改' : undefined}
          >
            <Select
              mode="multiple"
              options={MATERIAL_PROVIDERS}
              disabled={editing?.builtin}
              placeholder="选择允许的来源"
            />
          </Form.Item>
          <Form.Item
            name="multi"
            label="台账型（同节点可多份）"
            valuePropName="checked"
            extra="创建后不可修改：每份材料按顺序追加，不覆盖上一份，也不作废审批。"
          >
            <Switch disabled={!creating} />
          </Form.Item>
          {!creating && (
            <Form.Item name="archived" label="归档（不再出现在新建下拉框）" valuePropName="checked">
              <Switch />
            </Form.Item>
          )}
        </Form>
      </Modal>
    </div>
  )
}
