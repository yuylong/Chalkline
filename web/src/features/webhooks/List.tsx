// Webhook 订阅管理（M3，admin）：事件推送到外部系统的订阅 CRUD。
// 签名密钥是全局 CHALKLINE_WEBHOOK_SECRET（凭据不落库），本页只管理 URL / 事件类型 / 状态。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Form, Input, Modal, Popconfirm, Select, Space, Switch, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiDelete, apiGet, apiPatch, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { ListEnvelope, WebhookView } from '../../shared/types'

const EVENT_TYPES = [
  'node.started',
  'node.ready',
  'node.passed',
  'node.rejected',
  'gate.pending',
  'gate.overdue',
  'gate.escalated',
  'task.assigned',
  'iteration.closed',
]

interface WebhookForm {
  name: string
  url: string
  eventTypes?: string[]
}

export default function WebhookList() {
  const { t } = useTranslation('config')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm<WebhookForm>()

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['webhooks'],
    queryFn: () => apiGet<ListEnvelope<WebhookView>>('/webhooks'),
  })

  const createMut = useMutation({
    mutationFn: (v: WebhookForm) =>
      apiPost<WebhookView>('/webhooks', {
        name: v.name,
        url: v.url,
        eventTypes: v.eventTypes ?? [],
      }),
    onSuccess: () => {
      message.success(t('webhooks.created'))
      setOpen(false)
      form.resetFields()
      queryClient.invalidateQueries({ queryKey: ['webhooks'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  const toggleMut = useMutation({
    mutationFn: (v: { id: string; status: string }) =>
      apiPatch<WebhookView>(`/webhooks/${v.id}`, { status: v.status }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['webhooks'] }),
    onError: (err: Error) => message.error(err.message),
  })

  const deleteMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/webhooks/${id}`),
    onSuccess: () => {
      message.success(t('webhooks.deleted'))
      queryClient.invalidateQueries({ queryKey: ['webhooks'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Card
      title={t('webhooks.title')}
      extra={
        <Space>
          <Typography.Text type="secondary">{t('webhooks.signature')}</Typography.Text>
          <Button type="primary" onClick={() => setOpen(true)}>
            {t('webhooks.create')}
          </Button>
        </Space>
      }
    >
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Table<WebhookView>
          rowKey="id"
          scroll={{ x: 'max-content' }}
          loading={isPending}
          dataSource={data?.items ?? []}
          pagination={false}
          columns={[
            { title: t('webhooks.col.name'), dataIndex: 'name', width: 160 },
            {
              title: t('webhooks.col.url'),
              dataIndex: 'url',
              ellipsis: true,
              render: (v: string) => (
                <Typography.Link href={v} target="_blank" rel="noreferrer">
                  {v}
                </Typography.Link>
              ),
            },
            {
              title: t('webhooks.col.eventTypes'),
              dataIndex: 'eventTypes',
              width: 220,
              render: (v: string[]) =>
                v.length ? (
                  <Space size={4} wrap>
                    {v.map((ev) => (
                      <Tag key={ev}>{ev}</Tag>
                    ))}
                  </Space>
                ) : (
                  <Tag color="blue">{t('webhooks.all')}</Tag>
                ),
            },
            {
              title: t('webhooks.col.status'),
              dataIndex: 'status',
              width: 90,
              render: (v: string) =>
                v === 'active' ? (
                  <Tag color="green">{t('webhooks.status.active')}</Tag>
                ) : (
                  <Tag>{t('webhooks.status.paused')}</Tag>
                ),
            },
            {
              title: t('webhooks.col.lastDelivery'),
              key: 'delivery',
              width: 200,
              render: (_, r) =>
                r.lastDeliveryAt ? (
                  <Space size={4}>
                    <Tag color={r.lastDeliveryOk ? 'green' : 'red'}>
                      {r.lastDeliveryOk ? t('webhooks.deliveryOk') : t('webhooks.deliveryFail')}
                    </Tag>
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      {fmtTime(r.lastDeliveryAt)}
                    </Typography.Text>
                  </Space>
                ) : (
                  <Typography.Text type="secondary">{t('webhooks.notDelivered')}</Typography.Text>
                ),
            },
            {
              title: t('webhooks.col.ops'),
              key: 'op',
              width: 150,
              render: (_, r) => (
                <Space>
                  <Switch
                    size="small"
                    checked={r.status === 'active'}
                    onChange={(checked) =>
                      toggleMut.mutate({ id: r.id, status: checked ? 'active' : 'paused' })
                    }
                  />
                  <Popconfirm title={t('webhooks.deleteConfirm')} onConfirm={() => deleteMut.mutate(r.id)}>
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
        title={t('webhooks.modalTitle')}
        open={open}
        onCancel={() => setOpen(false)}
        confirmLoading={createMut.isPending}
        onOk={() => form.submit()}
        destroyOnHidden
      >
        <Form<WebhookForm>
          form={form}
          layout="vertical"
          onFinish={(v) => createMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="name"
            label={t('webhooks.form.name')}
            rules={[{ required: true, message: t('webhooks.form.nameRequired') }]}
          >
            <Input placeholder={t('webhooks.form.namePlaceholder')} />
          </Form.Item>
          <Form.Item
            name="url"
            label={t('webhooks.form.url')}
            rules={[
              { required: true, message: t('webhooks.form.urlRequired') },
              { type: 'url', message: t('webhooks.form.urlInvalid') },
            ]}
          >
            <Input placeholder="https://ci.example.com/hooks/chalkline" />
          </Form.Item>
          <Form.Item name="eventTypes" label={t('webhooks.form.eventTypes')}>
            <Select
              mode="multiple"
              allowClear
              placeholder={t('webhooks.form.eventTypesPlaceholder')}
              options={EVENT_TYPES.map((ev) => ({ value: ev, label: ev }))}
            />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
