// 我的凭据：成员自助维护本人在外部系统（outline / redmine / git / svn）的
// 写权限 Key。凭据按 (provider, 服务器地址) 生效——地址从全局服务器列表选择，
// 也可手填。分发成果物 / 流程记录时优先以本人身份出站，外部系统可见
// 「对应员工提交」；未配置时回退公共凭据（迭代级 → 环境变量）。
// Key 加密保存、永不回显；留空提交表示保持已保存的凭据。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  App,
  AutoComplete,
  Button,
  Card,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Typography,
} from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiDelete, apiGet, apiPut } from '../../shared/api'
import type {
  ListEnvelope,
  ProviderEndpointView,
  UserCredentialSet,
  UserCredentialView,
} from '../../shared/types'
import { ApiErrorBanner } from '../../shared/ui'
import { fmtTime } from '../../shared/status'

const PROVIDER_VALUES = ['outline', 'redmine', 'git', 'svn']

const AUTH_TYPE_VALUES = ['token', 'basic']

interface CredentialForm {
  provider: string
  baseUrl?: string
  authType?: string
  authUsername?: string
  authSecret?: string
}

export default function MyCredentials() {
  const { t } = useTranslation('admin')
  const queryClient = useQueryClient()
  const { message } = App.useApp()

  const providerOptions = PROVIDER_VALUES.map((value) => ({
    value,
    label: t(`config:provider.${value}`),
  }))
  const authTypeOptions = AUTH_TYPE_VALUES.map((value) => ({
    value,
    label: t(`credentials.authType.${value}`),
  }))

  const httpUrlRule = {
    validator: (_: unknown, v?: string) => {
      const s = (v ?? '').trim()
      if (!s) return Promise.resolve()
      try {
        const u = new URL(s)
        if (u.protocol !== 'http:' && u.protocol !== 'https:') {
          return Promise.reject(new Error(t('config:url.protocol')))
        }
        if (u.username || u.password) {
          return Promise.reject(new Error(t('config:url.creds')))
        }
        return Promise.resolve()
      } catch {
        return Promise.reject(new Error(t('config:url.invalid')))
      }
    },
  }
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm<CredentialForm>()

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['my-credentials'],
    queryFn: () => apiGet<ListEnvelope<UserCredentialView>>('/me/credentials'),
  })

  // 全局服务器列表（成员可读已启用项）：凭据适用地址的下拉建议，也可手填。
  const { data: endpoints } = useQuery({
    queryKey: ['provider-endpoints'],
    queryFn: () => apiGet<ListEnvelope<ProviderEndpointView>>('/integration/endpoints'),
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['my-credentials'] })
    // 绑定视图上的「以我的 Key 提交」标注随之刷新。
    void queryClient.invalidateQueries({ queryKey: ['iteration'] })
    void queryClient.invalidateQueries({ queryKey: ['current-iteration'] })
  }

  const saveMut = useMutation({
    mutationFn: (v: CredentialForm) =>
      apiPut<UserCredentialView>('/me/credentials', {
        provider: v.provider,
        baseUrl: (v.baseUrl ?? '').trim(),
        authType: v.authType ?? '',
        authUsername: v.authType === 'basic' ? (v.authUsername ?? '').trim() : '',
        authSecret: (v.authSecret ?? '').trim(),
      } satisfies UserCredentialSet),
    onSuccess: () => {
      message.success(t('credentials.saved'))
      setOpen(false)
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const deleteMut = useMutation({
    mutationFn: (v: { provider: string; baseUrl: string }) =>
      apiDelete(
        `/me/credentials/${encodeURIComponent(v.provider)}?baseUrl=${encodeURIComponent(v.baseUrl)}`,
      ),
    onSuccess: () => {
      message.success(t('credentials.deleted'))
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const openCreate = () => {
    form.resetFields()
    setOpen(true)
  }

  const openEdit = (c: UserCredentialView) => {
    form.setFieldsValue({
      provider: c.provider,
      baseUrl: c.baseUrl ?? '',
      authType: c.authType || undefined,
      authUsername: c.authUsername,
      authSecret: '',
    })
    setOpen(true)
  }

  return (
    <Card
      title={t('credentials.title')}
      extra={
        <Button type="primary" size="small" onClick={openCreate}>
          {t('credentials.add')}
        </Button>
      }
    >
      <Typography.Paragraph type="secondary" style={{ marginTop: 0 }}>
        {t('credentials.intro')}
      </Typography.Paragraph>
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Table<UserCredentialView>
          rowKey={(r) => `${r.provider}|${r.baseUrl ?? ''}`}
          loading={isPending}
          scroll={{ x: 'max-content' }}
          dataSource={data?.items ?? []}
          pagination={false}
          locale={{ emptyText: t('credentials.empty') }}
          columns={[
            {
              title: 'Provider',
              dataIndex: 'provider',
              width: 150,
              render: (v: string, r) => (
                <Space direction="vertical" size={0}>
                  <Tag>{v}</Tag>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {r.providerLabel}
                  </Typography.Text>
                </Space>
              ),
            },
            {
              title: t('credentials.col.baseUrl'),
              dataIndex: 'baseUrl',
              ellipsis: true,
              render: (v?: string) =>
                v ? (
                  <Typography.Text code>{v}</Typography.Text>
                ) : (
                  <Typography.Text type="secondary">{t('credentials.unspecifiedUrl')}</Typography.Text>
                ),
            },
            {
              title: t('credentials.col.authType'),
              dataIndex: 'authType',
              width: 130,
              render: (v: string | undefined, r) =>
                v === 'basic' ? (
                  <Tag>basic · {r.authUsername}</Tag>
                ) : v ? (
                  <Tag>token</Tag>
                ) : (
                  <Tag color="orange">{t('credentials.authUnset')}</Tag>
                ),
            },
            {
              title: 'Key',
              dataIndex: 'secretConfigured',
              width: 110,
              render: (v: boolean) =>
                v ? (
                  <Tag color="green">{t('config:configured')}</Tag>
                ) : (
                  <Tag color="orange">{t('config:notConfigured')}</Tag>
                ),
            },
            {
              title: t('credentials.col.updatedAt'),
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
              title: t('credentials.col.ops'),
              key: 'op',
              width: 140,
              render: (_, r) => (
                <Space size={4}>
                  <Button size="small" onClick={() => openEdit(r)}>
                    {t('common:action.update')}
                  </Button>
                  <Popconfirm
                    title={t('credentials.deleteConfirm')}
                    description={t('credentials.deleteConfirmDesc')}
                    onConfirm={() =>
                      deleteMut.mutate({ provider: r.provider, baseUrl: r.baseUrl ?? '' })
                    }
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
        title={t('credentials.modalTitle')}
        open={open}
        onCancel={() => setOpen(false)}
        confirmLoading={saveMut.isPending}
        onOk={() => form.submit()}
        destroyOnHidden
      >
        <Form<CredentialForm> form={form} layout="vertical" onFinish={(v) => saveMut.mutate(v)}>
          <Form.Item
            name="provider"
            label="Provider"
            rules={[{ required: true, message: t('credentials.form.providerRequired') }]}
            extra={t('credentials.form.providerExtra')}
          >
            <Select options={providerOptions} />
          </Form.Item>
          <Form.Item noStyle shouldUpdate={(a, b) => a.provider !== b.provider}>
            {({ getFieldValue }) => {
              const kind: string | undefined = getFieldValue('provider')
              const options = (endpoints?.items ?? [])
                .filter((e) => e.kind === kind)
                .map((e) => ({ value: e.baseUrl, label: `${e.label}${e.note ? ` · ${e.note}` : ''}` }))
              return (
                <Form.Item
                  name="baseUrl"
                  label={t('credentials.form.baseUrl')}
                  rules={[{ required: true, message: t('credentials.form.baseUrlRequired') }, httpUrlRule]}
                  extra={t('credentials.form.baseUrlExtra')}
                >
                  <AutoComplete options={options}>
                    <Input suffix={<span style={{ opacity: 0.45 }}>▾</span>} placeholder="https://git.example.com" />
                  </AutoComplete>
                </Form.Item>
              )
            }}
          </Form.Item>
          <Form.Item
            name="authType"
            label={t('credentials.form.authType')}
            rules={[{ required: true, message: t('credentials.form.authTypeRequired') }]}
          >
            <Select options={authTypeOptions} />
          </Form.Item>
          <Form.Item noStyle shouldUpdate={(a, b) => a.authType !== b.authType}>
            {({ getFieldValue }) =>
              getFieldValue('authType') === 'basic' ? (
                <Form.Item
                  name="authUsername"
                  label={t('credentials.form.authUsername')}
                  rules={[{ required: true, message: t('credentials.form.authUsernameRequired') }]}
                >
                  <Input autoComplete="off" />
                </Form.Item>
              ) : null
            }
          </Form.Item>
          <Form.Item
            name="authSecret"
            label={t('credentials.form.authSecret')}
            extra={t('credentials.form.authSecretExtra')}
          >
            <Input.Password placeholder="••••••" autoComplete="new-password" />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
