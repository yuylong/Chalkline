// MCP 接入管理：API Key（PAT）签发与吊销 + 只读连接信息。
// Key 明文只在签发时展示一次；列表仅含本人 Key（后端按 actor 过滤，用户间互不可见）。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  App,
  Button,
  Card,
  Descriptions,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
  Typography,
} from 'antd'
import { useState } from 'react'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { apiDelete, apiGet, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { ListEnvelope, PATCreated, PATView } from '../../shared/types'

// 控制台与 MCP 端点同源（nginx 反代 /mcp），直接用当前 origin 展示。
const MCP_ENDPOINT = `${window.location.origin}/mcp`

interface KeyForm {
  name: string
  ttlDays: number
}

function patStatus(t: TFunction, p: PATView): { label: string; color: string } {
  if (p.revoked) return { label: t('mcp.status.revoked'), color: 'default' }
  if (new Date(p.expiresAt).getTime() <= Date.now()) {
    return { label: t('mcp.status.expired'), color: 'orange' }
  }
  return { label: t('mcp.status.valid'), color: 'green' }
}

export default function McpKeys() {
  const { t } = useTranslation('admin')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [open, setOpen] = useState(false)
  const [issued, setIssued] = useState<PATCreated | null>(null)
  const [form] = Form.useForm<KeyForm>()

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['pats'],
    queryFn: () => apiGet<ListEnvelope<PATView>>('/auth/pats'),
  })

  const createMut = useMutation({
    mutationFn: (v: KeyForm) => apiPost<PATCreated>('/auth/pat', { name: v.name, ttlDays: v.ttlDays }),
    onSuccess: (created) => {
      setOpen(false)
      form.resetFields()
      setIssued(created)
      queryClient.invalidateQueries({ queryKey: ['pats'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  const revokeMut = useMutation({
    mutationFn: (id: string) => apiDelete(`/auth/pats/${id}`),
    onSuccess: () => {
      message.success(t('mcp.revoked'))
      queryClient.invalidateQueries({ queryKey: ['pats'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Space direction="vertical" size={16} style={{ width: '100%' }}>
      <Card title={t('mcp.connectionTitle')}>
        <Alert
          type="info"
          showIcon
          message={t('mcp.connectionAlert')}
          style={{ marginBottom: 16 }}
        />
        <Descriptions column={1} size="small" bordered>
          <Descriptions.Item label={t('mcp.endpoint')}>
            <Typography.Text copyable code>
              {MCP_ENDPOINT}
            </Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label={t('mcp.method')}>
            <Typography.Text code>POST</Typography.Text>
            <Typography.Text type="secondary"> · streamable HTTP</Typography.Text>
          </Descriptions.Item>
          <Descriptions.Item label={t('mcp.authHeader')}>
            <Typography.Text code>{t('mcp.authHeaderValue')}</Typography.Text>
          </Descriptions.Item>
        </Descriptions>
        <Typography.Paragraph type="secondary" style={{ marginTop: 12, marginBottom: 0 }}>
          {t('mcp.connectionNote')}
        </Typography.Paragraph>
      </Card>

      <Card
        title={t('mcp.myKeysTitle')}
        extra={
          <Space>
            <Typography.Text type="secondary">{t('mcp.myKeysExtra')}</Typography.Text>
            <Button type="primary" onClick={() => setOpen(true)}>
              {t('mcp.generate')}
            </Button>
          </Space>
        }
      >
        {isError ? (
          <ApiErrorBanner error={error} />
        ) : (
          <Table<PATView>
            rowKey="id"
            loading={isPending}
            scroll={{ x: 'max-content' }}
            dataSource={data?.items ?? []}
            pagination={false}
            columns={[
              { title: t('mcp.col.name'), dataIndex: 'name', width: 200 },
              {
                title: t('mcp.col.status'),
                key: 'status',
                width: 100,
                render: (_, r) => {
                  const s = patStatus(t, r)
                  return <Tag color={s.color}>{s.label}</Tag>
                },
              },
              {
                title: t('mcp.col.createdAt'),
                dataIndex: 'createdAt',
                width: 170,
                render: (v: string) => (
                  <Typography.Text type="secondary">{fmtTime(v)}</Typography.Text>
                ),
              },
              {
                title: t('mcp.col.expiresAt'),
                dataIndex: 'expiresAt',
                width: 170,
                render: (v: string) => (
                  <Typography.Text type="secondary">{fmtTime(v)}</Typography.Text>
                ),
              },
              {
                title: t('mcp.col.ops'),
                key: 'op',
                width: 110,
                render: (_, r) =>
                  r.revoked ? (
                    <Typography.Text type="secondary">—</Typography.Text>
                  ) : (
                    <Popconfirm
                      title={t('mcp.revokeConfirm')}
                      description={t('mcp.revokeConfirmDesc')}
                      onConfirm={() => revokeMut.mutate(r.id)}
                    >
                      <Button size="small" danger>
                        {t('mcp.revoke')}
                      </Button>
                    </Popconfirm>
                  ),
              },
            ]}
          />
        )}
      </Card>

      <Modal
        title={t('mcp.generate')}
        open={open}
        onCancel={() => setOpen(false)}
        confirmLoading={createMut.isPending}
        onOk={() => form.submit()}
        destroyOnHidden
      >
        <Form<KeyForm>
          form={form}
          layout="vertical"
          initialValues={{ name: '', ttlDays: 90 }}
          onFinish={(v) => createMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item name="name" label={t('mcp.form.name')} extra={t('mcp.form.nameExtra')}>
            <Input placeholder={t('mcp.form.namePlaceholder')} />
          </Form.Item>
          <Form.Item
            name="ttlDays"
            label={t('mcp.form.ttlDays')}
            extra={t('mcp.form.ttlExtra')}
            rules={[{ required: true, message: t('mcp.form.ttlRequired') }]}
          >
            <InputNumber min={1} max={365} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('mcp.generatedTitle')}
        open={issued !== null}
        onCancel={() => setIssued(null)}
        onOk={() => setIssued(null)}
        okText={t('mcp.savedOk')}
        cancelButtonProps={{ style: { display: 'none' } }}
      >
        <Alert
          type="warning"
          showIcon
          message={t('mcp.generatedAlert')}
          style={{ marginBottom: 16 }}
        />
        <Typography.Paragraph copyable={{ text: issued?.token }} code style={{ wordBreak: 'break-all' }}>
          {issued?.token}
        </Typography.Paragraph>
      </Modal>
    </Space>
  )
}
