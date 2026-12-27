// 产品列表：我的产品 + 创建产品（默认工作流经 PATCH /products/{id} 落地）。
// M3 规模化：搜索 / 状态过滤 / 分页（服务端检索）+ 跨产品概览统计。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Form, Input, Modal, Select, Space, Statistic, Table, Tag, Tooltip, Typography } from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { apiGet, apiPatch, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { ListEnvelope, OverviewView, ProductListResult, ProductView, WorkflowView } from '../../shared/types'

interface CreateForm {
  key: string
  name: string
  description?: string
  defaultIterationWorkflowId?: string
  defaultTaskWorkflowId?: string
}

const PAGE_SIZE = 20

export default function ProductList() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('products')
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm<CreateForm>()
  const [q, setQ] = useState('')
  const [status, setStatus] = useState<string | undefined>(undefined)
  const [page, setPage] = useState(1)

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['products', q, status, page],
    queryFn: () => {
      const params = new URLSearchParams()
      if (q) params.set('q', q)
      if (status) params.set('status', status)
      params.set('limit', String(PAGE_SIZE))
      params.set('offset', String((page - 1) * PAGE_SIZE))
      return apiGet<ProductListResult>(`/products?${params.toString()}`)
    },
  })
  const { data: overview } = useQuery({
    queryKey: ['overview'],
    queryFn: () => apiGet<OverviewView>('/overview'),
  })
  const { data: workflows } = useQuery({
    queryKey: ['workflows'],
    queryFn: () => apiGet<ListEnvelope<WorkflowView>>('/workflows'),
  })

  const activeByScope = (scope: string) =>
    (workflows?.items ?? []).filter((w) => w.scope === scope && w.status === 'active')

  const createMut = useMutation({
    mutationFn: async (v: CreateForm) => {
      // 创建接口只收 key/name/description；默认工作流建后补设（PATCH）。
      const created = await apiPost<ProductView>('/products', {
        key: v.key,
        name: v.name,
        description: v.description ?? '',
      })
      if (v.defaultIterationWorkflowId || v.defaultTaskWorkflowId) {
        await apiPatch<ProductView>(`/products/${created.id}`, {
          defaultIterationWorkflowId: v.defaultIterationWorkflowId,
          defaultTaskWorkflowId: v.defaultTaskWorkflowId,
        })
      }
      return created
    },
    onSuccess: (created) => {
      message.success(t('list.created', { name: created.name }))
      setOpen(false)
      form.resetFields()
      queryClient.invalidateQueries({ queryKey: ['products'] })
      queryClient.invalidateQueries({ queryKey: ['overview'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  if (isError) return <ApiErrorBanner error={error} />

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 12 }}>
        <Typography.Title level={4} style={{ margin: 0 }}>
          {t('list.title')}
        </Typography.Title>
        <Button type="primary" onClick={() => setOpen(true)}>
          {t('list.create')}
        </Button>
      </div>

      {overview && (
        <Space wrap size={[32, 12]} style={{ marginBottom: 16, background: '#fff', padding: '12px 16px', borderRadius: 8 }}>
          <Statistic title={t('list.overview.products')} value={overview.products} />
          <Statistic title={t('list.overview.activeIterations')} value={overview.activeIterations} />
          <Statistic title={t('list.overview.openTasks')} value={overview.openTasks} />
          <Statistic title={t('list.overview.pendingGates')} value={overview.pendingGates} />
          <Statistic
            title={t('list.overview.overdueGates')}
            value={overview.overdueGates}
            valueStyle={overview.overdueGates > 0 ? { color: '#cf1322' } : undefined}
          />
        </Space>
      )}

      <Space style={{ marginBottom: 12 }}>
        <Input.Search
          allowClear
          placeholder={t('list.searchPlaceholder')}
          style={{ width: 240 }}
          onSearch={(v) => {
            setQ(v)
            setPage(1)
          }}
        />
        <Select
          allowClear
          placeholder={t('list.statusPlaceholder')}
          style={{ width: 140 }}
          value={status}
          onChange={(v) => {
            setStatus(v)
            setPage(1)
          }}
          options={[
            { value: 'active', label: t('productStatus.active') },
            { value: 'archived', label: t('productStatus.archived') },
          ]}
        />
      </Space>

      <Table<ProductView>
        rowKey="id"
        loading={isPending}
        tableLayout="fixed"
        dataSource={data?.items ?? []}
        pagination={{
          current: page,
          pageSize: PAGE_SIZE,
          total: data?.total ?? 0,
          showSizeChanger: false,
          onChange: setPage,
        }}
        onRow={(record) => ({ onClick: () => navigate(`/products/${record.id}`), style: { cursor: 'pointer' } })}
        columns={[
          { title: t('list.columns.key'), dataIndex: 'key', width: '10%', render: (v: string) => <Tag>{v}</Tag> },
          { title: t('list.columns.name'), dataIndex: 'name', width: '20%', ellipsis: true },
          {
            title: t('list.columns.status'),
            dataIndex: 'status',
            width: '10%',
            render: (v: string) =>
              v === 'active' ? <Tag color="green">{t('productStatus.active')}</Tag> : <Tag>{t('productStatus.archived')}</Tag>,
          },
          {
            title: t('list.columns.description'),
            dataIndex: 'description',
            width: '42%',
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
          { title: t('list.columns.createdAt'), dataIndex: 'createdAt', width: '18%', render: (v: string) => fmtTime(v) },
        ]}
      />

      <Modal
        title={t('list.create')}
        open={open}
        onCancel={() => setOpen(false)}
        confirmLoading={createMut.isPending}
        onOk={() => form.submit()}
        destroyOnHidden
      >
        <Form
          form={form}
          layout="vertical"
          onFinish={(v: CreateForm) => createMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="key"
            label={t('list.form.keyLabel')}
            rules={[
              { required: true, message: t('list.form.keyRequired') },
              { pattern: /^[A-Z]{2,8}$/, message: t('list.form.keyPattern') },
            ]}
          >
            <Input placeholder={t('list.form.keyPlaceholder')} />
          </Form.Item>
          <Form.Item name="name" label={t('list.form.nameLabel')} rules={[{ required: true, message: t('list.form.nameRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="description" label={t('list.form.descriptionLabel')}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item
            name="defaultIterationWorkflowId"
            label={t('list.form.iterationWorkflowLabel')}
          >
            <Select
              allowClear
              placeholder={t('list.form.iterationWorkflowPlaceholder')}
              options={activeByScope('iteration').map((w) => ({
                value: w.id,
                label: t('workflowOption', { name: w.name, version: w.version }),
              }))}
            />
          </Form.Item>
          <Form.Item name="defaultTaskWorkflowId" label={t('list.form.taskWorkflowLabel')}>
            <Select
              allowClear
              placeholder={t('list.form.taskWorkflowPlaceholder')}
              options={activeByScope('task').map((w) => ({
                value: w.id,
                label: t('workflowOption', { name: w.name, version: w.version }),
              }))}
            />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
