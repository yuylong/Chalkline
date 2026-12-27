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
import { useTranslation } from 'react-i18next'
import { apiDelete, apiGet, apiPatch, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import type { ArtifactKindView, ListEnvelope, WhoamiView } from '../../shared/types'
import { ApiErrorBanner } from '../../shared/ui'

/** 材料类型允许声明的来源（redmine 仅用于流程记录，不承载材料）。 */
const MATERIAL_PROVIDER_VALUES = ['outline', 'inline', 'git', 'svn', 'file', 'url']

interface KindForm {
  key: string
  label: string
  description?: string
  providers: string[]
  multi: boolean
  archived?: boolean
}

export default function ArtifactKindList() {
  const { t } = useTranslation('config')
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
      message.success(t('kinds.created'))
      setOpen(false)
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const updateMut = useMutation({
    mutationFn: (v: { key: string; body: Record<string, unknown> }) =>
      apiPatch<ArtifactKindView>(`/artifact-kinds/${v.key}`, v.body),
    onSuccess: () => {
      message.success(t('kinds.updated'))
      setOpen(false)
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const deleteMut = useMutation({
    mutationFn: (key: string) => apiDelete(`/artifact-kinds/${key}`),
    onSuccess: () => {
      message.success(t('kinds.deleted'))
      invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const toggleArchivedMut = useMutation({
    mutationFn: (v: { key: string; archived: boolean }) =>
      apiPatch<ArtifactKindView>(`/artifact-kinds/${v.key}`, { archived: v.archived }),
    onSuccess: (_data, v) => {
      message.success(v.archived ? t('kinds.archivedMsg') : t('kinds.restoredMsg'))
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

  const providerOptions = MATERIAL_PROVIDER_VALUES.map((value) => ({
    value,
    label: t(`provider.${value}`),
  }))

  return (
    <div>
      <Typography.Title level={4} style={{ marginTop: 0 }}>
        {t('kinds.title')}
      </Typography.Title>
      <Space direction="vertical" size={12} style={{ width: '100%' }}>
        <Typography.Text type="secondary">{t('kinds.intro')}</Typography.Text>
        {query.isError && <ApiErrorBanner error={query.error as Error} />}
        <Space>
          <Button type="primary" onClick={openCreate}>
            {t('kinds.create')}
          </Button>
          <Button onClick={invalidate}>{t('common:action.refresh')}</Button>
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
              title: t('kinds.col.key'),
              dataIndex: 'key',
              width: 180,
              render: (key: string) => <Typography.Text code>{key}</Typography.Text>,
            },
            { title: t('kinds.col.label'), dataIndex: 'label', width: 140 },
            {
              title: t('kinds.col.providers'),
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
              title: t('kinds.col.multiplicity'),
              dataIndex: 'multi',
              width: 110,
              render: (multi: boolean) =>
                multi ? (
                  <Tag color="purple">{t('kinds.ledger')}</Tag>
                ) : (
                  <Tag>{t('kinds.single')}</Tag>
                ),
            },
            {
              title: t('kinds.col.status'),
              width: 150,
              render: (_: unknown, row) => (
                <Space size={4} wrap>
                  {row.builtin ? (
                    <Tag color="blue">{t('kinds.builtin')}</Tag>
                  ) : (
                    <Tag>{t('kinds.custom')}</Tag>
                  )}
                  {row.archived ? (
                    <Tag color="default">{t('kinds.archived')}</Tag>
                  ) : (
                    <Tag color="green">{t('kinds.active')}</Tag>
                  )}
                </Space>
              ),
            },
            {
              title: t('kinds.col.updatedAt'),
              dataIndex: 'updatedAt',
              width: 150,
              render: (v?: string) => (v ? fmtTime(v) : '—'),
            },
            {
              title: t('kinds.col.ops'),
              width: 220,
              render: (_: unknown, row) => (
                <Space size={4} wrap>
                  <Button size="small" type="link" onClick={() => openEdit(row)}>
                    {t('common:action.edit')}
                  </Button>
                  <Button
                    size="small"
                    type="link"
                    onClick={() => toggleArchivedMut.mutate({ key: row.key, archived: !row.archived })}
                  >
                    {row.archived ? t('kinds.restore') : t('kinds.archive')}
                  </Button>
                  {canDelete && (
                    <Popconfirm
                      title={t('kinds.deleteConfirm', { key: row.key })}
                      description={t('kinds.deleteConfirmDesc')}
                      okText={t('common:action.delete')}
                      okButtonProps={{ danger: true }}
                      onConfirm={() => deleteMut.mutate(row.key)}
                      disabled={row.builtin}
                    >
                      <Button size="small" type="link" danger disabled={row.builtin}>
                        {t('common:action.delete')}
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
        title={creating ? t('kinds.create') : t('kinds.editTitle', { key: editing?.key ?? '' })}
        onCancel={() => setOpen(false)}
        onOk={submit}
        confirmLoading={createMut.isPending || updateMut.isPending}
        okText={creating ? t('kinds.createAction') : t('common:action.save')}
        destroyOnHidden
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="key"
            label={t('kinds.form.key')}
            rules={[
              { required: true, message: t('kinds.form.keyRequired') },
              {
                pattern: /^[a-z][a-z0-9_]{1,49}$/,
                message: t('kinds.form.keyPattern'),
              },
            ]}
          >
            <Input disabled={!creating} placeholder={t('kinds.form.keyPlaceholder')} />
          </Form.Item>
          <Form.Item
            name="label"
            label={t('kinds.form.label')}
            rules={[{ required: true, message: t('kinds.form.labelRequired') }, { max: 40 }]}
          >
            <Input placeholder={t('kinds.form.labelPlaceholder')} />
          </Form.Item>
          <Form.Item name="description" label={t('kinds.form.description')}>
            <Input.TextArea rows={2} placeholder={t('kinds.form.descriptionPlaceholder')} />
          </Form.Item>
          <Form.Item
            name="providers"
            label={t('kinds.form.providers')}
            rules={[{ required: true, message: t('kinds.form.providersRequired') }]}
            extra={editing?.builtin ? t('kinds.form.providersLocked') : undefined}
          >
            <Select
              mode="multiple"
              options={providerOptions}
              disabled={editing?.builtin}
              placeholder={t('kinds.form.providersPlaceholder')}
            />
          </Form.Item>
          <Form.Item
            name="multi"
            label={t('kinds.form.multi')}
            valuePropName="checked"
            extra={t('kinds.form.multiExtra')}
          >
            <Switch disabled={!creating} />
          </Form.Item>
          {!creating && (
            <Form.Item name="archived" label={t('kinds.form.archived')} valuePropName="checked">
              <Switch />
            </Form.Item>
          )}
        </Form>
      </Modal>
    </div>
  )
}
