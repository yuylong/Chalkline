// 全局 Provider 配置（admin）：一张「服务器列表」——每条记录一个服务器的
// 类型（git / svn / outline / redmine）、名称与地址。没有「默认 git / 默认 svn /
// 默认 outline / 默认 redmine」的概念；列表上方是类型按钮条，可快速筛选
// 「所有」或某一类型。任何选择 provider 的地方（迭代绑定、我的凭据）都从
// 这张列表取下拉建议，也可手填地址。凭据（token / API key）仍只从环境变量 /
// 个人凭据读取，本页不涉及。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  App,
  Button,
  Card,
  Form,
  Input,
  Modal,
  Popconfirm,
  Segmented,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
} from 'antd'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiDelete, apiGet, apiPatch, apiPost } from '../../shared/api'
import type {
  ListEnvelope,
  ProviderEndpointCreate,
  ProviderEndpointUpdate,
  ProviderEndpointView,
} from '../../shared/types'
import { ApiErrorBanner } from '../../shared/ui'
import { fmtTime } from '../../shared/status'

interface EndpointForm {
  kind: string
  label: string
  baseUrl: string
  note?: string
}

const ENDPOINT_KIND_VALUES = ['git', 'svn', 'outline', 'redmine']

export default function ProviderConfigs() {
  const { t } = useTranslation('config')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [kindFilter, setKindFilter] = useState<string>('all')

  const endpointKinds = ENDPOINT_KIND_VALUES.map((value) => ({ value, label: t(`provider.${value}`) }))

  const httpUrlRule = {
    validator: (_: unknown, v?: string) => {
      const s = (v ?? '').trim()
      if (!s) return Promise.reject(new Error(t('url.required')))
      try {
        const u = new URL(s)
        if (u.protocol !== 'http:' && u.protocol !== 'https:') {
          return Promise.reject(new Error(t('url.protocol')))
        }
        if (u.username || u.password) {
          return Promise.reject(new Error(t('url.creds')))
        }
        return Promise.resolve()
      } catch {
        return Promise.reject(new Error(t('url.invalid')))
      }
    },
  }

  const [epCreating, setEpCreating] = useState(false)
  const [epEditing, setEpEditing] = useState<ProviderEndpointView | null>(null)
  const [epForm] = Form.useForm<EndpointForm>()

  const { data: endpoints, isPending: epPending, isError: epError, error } = useQuery({
    queryKey: ['provider-endpoints'],
    queryFn: () => apiGet<ListEnvelope<ProviderEndpointView>>('/integration/endpoints'),
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['provider-endpoints'] })
  }

  const epCreateMut = useMutation({
    mutationFn: (v: EndpointForm) =>
      apiPost<ProviderEndpointView>('/integration/endpoints', {
        kind: v.kind,
        label: v.label.trim(),
        baseUrl: v.baseUrl.trim(),
        note: (v.note ?? '').trim(),
      } satisfies ProviderEndpointCreate),
    onSuccess: () => {
      message.success(t('providers.added'))
      setEpCreating(false)
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const epUpdateMut = useMutation({
    mutationFn: (v: { id: string; body: ProviderEndpointUpdate }) =>
      apiPatch<ProviderEndpointView>(`/integration/endpoints/${v.id}`, v.body),
    onSuccess: () => {
      message.success(t('providers.updated'))
      setEpEditing(null)
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const epToggleMut = useMutation({
    mutationFn: (v: { id: string; enabled: boolean }) =>
      apiPatch<ProviderEndpointView>(`/integration/endpoints/${v.id}`, { enabled: v.enabled }),
    onSuccess: () => void invalidate(),
    onError: (err: Error) => message.error(err.message),
  })

  const epDeleteMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/integration/endpoints/${id}`),
    onSuccess: () => {
      message.success(t('providers.deleted'))
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const openEpEdit = (e: ProviderEndpointView) => {
    setEpEditing(e)
    epForm.setFieldsValue({ kind: e.kind, label: e.label, baseUrl: e.baseUrl, note: e.note })
  }

  const items = endpoints?.items ?? []
  const filtered = useMemo(
    () => (kindFilter === 'all' ? items : items.filter((e) => e.kind === kindFilter)),
    [items, kindFilter],
  )
  // 类型按钮条：「所有」+ 每种类型（带数量），一键筛选列表。
  const filterOptions = useMemo(() => {
    const count = (kind?: string) =>
      kind ? items.filter((e) => e.kind === kind).length : items.length
    return [
      { value: 'all', label: t('providers.filter.all', { count: count() }) },
      ...ENDPOINT_KIND_VALUES.map((kind) => ({ value: kind, label: `${kind} · ${count(kind)}` })),
    ]
  }, [items, t])

  return (
    <Card
      title={t('providers.title')}
      extra={
        <Button
          type="primary"
          size="small"
          onClick={() => {
            epForm.resetFields()
            setEpCreating(true)
          }}
        >
          {t('providers.add')}
        </Button>
      }
    >
      <Typography.Paragraph type="secondary" style={{ marginTop: 0 }}>
        {t('providers.intro')}
      </Typography.Paragraph>
      <Segmented
        value={kindFilter}
        onChange={(v) => setKindFilter(v as string)}
        options={filterOptions}
        style={{ marginBottom: 12 }}
      />
      {epError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Table<ProviderEndpointView>
          rowKey="id"
          loading={epPending}
          scroll={{ x: 'max-content' }}
          dataSource={filtered}
          pagination={false}
          locale={{ emptyText: t('providers.empty') }}
          columns={[
            {
              title: t('providers.col.kind'),
              dataIndex: 'kind',
              width: 130,
              render: (v: string, r) => (
                <Space direction="vertical" size={0}>
                  <Tag>{v}</Tag>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {r.kindLabel}
                  </Typography.Text>
                </Space>
              ),
            },
            {
              title: t('providers.col.name'),
              dataIndex: 'label',
              width: 180,
              render: (v: string, r) => (
                <Space direction="vertical" size={0}>
                  <Typography.Text strong>{v}</Typography.Text>
                  {r.note && (
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {r.note}
                    </Typography.Text>
                  )}
                </Space>
              ),
            },
            {
              title: t('providers.col.baseUrl'),
              dataIndex: 'baseUrl',
              ellipsis: true,
              render: (v: string) => <Typography.Text code>{v}</Typography.Text>,
            },
            {
              title: t('providers.col.enabled'),
              dataIndex: 'enabled',
              width: 90,
              render: (v: boolean, r) => (
                <Switch
                  size="small"
                  checked={v}
                  loading={epToggleMut.isPending}
                  onChange={(checked) => epToggleMut.mutate({ id: r.id, enabled: checked })}
                />
              ),
            },
            {
              title: t('providers.col.updatedAt'),
              dataIndex: 'updatedAt',
              width: 160,
              render: (v?: string) =>
                v ? (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {fmtTime(v)}
                  </Typography.Text>
                ) : (
                  <Typography.Text type="secondary">—</Typography.Text>
                ),
            },
            {
              title: t('providers.col.ops'),
              key: 'op',
              width: 140,
              render: (_, r) => (
                <Space size={4}>
                  <Button size="small" onClick={() => openEpEdit(r)}>
                    {t('common:action.edit')}
                  </Button>
                  <Popconfirm
                    title={t('providers.deleteConfirm')}
                    description={t('providers.deleteConfirmDesc')}
                    onConfirm={() => epDeleteMut.mutate(r.id)}
                  >
                    <Button size="small" danger>
                      {t('common:action.delete')}
                    </Button>
                  </Popconfirm>
                </Space>
              ),
            },
          ]}
        />
      )}

      <Modal
        title={epEditing ? t('providers.editTitle') : t('providers.addTitle')}
        open={epCreating || epEditing !== null}
        onCancel={() => {
          setEpCreating(false)
          setEpEditing(null)
        }}
        confirmLoading={epCreateMut.isPending || epUpdateMut.isPending}
        onOk={() => epForm.submit()}
        destroyOnHidden
      >
        <Form<EndpointForm>
          form={epForm}
          layout="vertical"
          onFinish={(v) => {
            if (epEditing) {
              epUpdateMut.mutate({
                id: epEditing.id,
                body: {
                  label: v.label.trim(),
                  baseUrl: v.baseUrl.trim(),
                  note: (v.note ?? '').trim(),
                },
              })
            } else {
              epCreateMut.mutate(v)
            }
          }}
          style={{ marginTop: 16 }}
        >
          <Form.Item name="kind" label={t('providers.form.kind')} rules={[{ required: true }]}>
            <Select options={endpointKinds} disabled={epEditing !== null} />
          </Form.Item>
          <Form.Item
            name="label"
            label={t('providers.form.name')}
            rules={[{ required: true, message: t('providers.form.nameRequired') }]}
          >
            <Input placeholder={t('providers.form.namePlaceholder')} />
          </Form.Item>
          <Form.Item name="baseUrl" label={t('providers.form.baseUrl')} rules={[httpUrlRule]}>
            <Input placeholder="https://git.example.com" />
          </Form.Item>
          <Form.Item name="note" label={t('providers.form.note')}>
            <Input placeholder={t('providers.form.notePlaceholder')} />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
