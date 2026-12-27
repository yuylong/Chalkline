// LDAP 认证配置（admin）：LDAP 服务器可视化维护 + 连通性测试。
// 绑定密码经后端 AES-GCM 加密落库（密钥 CHALKLINE_SECRET_KEY），本页只显示
// 「已配置 / 未配置」，永不回显；成员认证来源（本地/LDAP/双认证）在用户管理页设置。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Switch, Tag, Typography } from 'antd'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiGet, apiPatch, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { LDAPConfigUpdate, LDAPConfigView, LDAPTestResult } from '../../shared/types'

interface LdapForm {
  enabled: boolean
  host: string
  port: number
  tlsMode: string
  tlsSkipVerify: boolean
  bindDn: string
  userSearchBase: string
  userSearchFilter: string
  timeoutSeconds: number
  bindPassword?: string
}

export default function LdapConfig() {
  const { t } = useTranslation('config')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [form] = Form.useForm<LdapForm>()
  const [bindTestForm] = Form.useForm<{ username: string; password: string }>()
  const [bindTestOpen, setBindTestOpen] = useState(false)

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['ldap-config'],
    queryFn: () => apiGet<LDAPConfigView>('/auth/ldap'),
  })

  useEffect(() => {
    if (data) {
      form.setFieldsValue({
        enabled: data.enabled,
        host: data.host,
        port: data.port,
        tlsMode: data.tlsMode,
        tlsSkipVerify: data.tlsSkipVerify,
        bindDn: data.bindDn,
        userSearchBase: data.userSearchBase,
        userSearchFilter: data.userSearchFilter,
        timeoutSeconds: data.timeoutSeconds,
        bindPassword: '',
      })
    }
  }, [data, form])

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['ldap-config'] })

  const saveMut = useMutation({
    mutationFn: (v: LdapForm) => {
      const body: LDAPConfigUpdate = {
        enabled: v.enabled,
        host: v.host.trim(),
        port: v.port,
        tlsMode: v.tlsMode,
        tlsSkipVerify: v.tlsSkipVerify,
        bindDn: v.bindDn.trim(),
        userSearchBase: v.userSearchBase.trim(),
        userSearchFilter: v.userSearchFilter.trim(),
        timeoutSeconds: v.timeoutSeconds,
      }
      if (v.bindPassword && v.bindPassword.trim() !== '') body.bindPassword = v.bindPassword
      return apiPatch<LDAPConfigView>('/auth/ldap', body)
    },
    onSuccess: () => {
      message.success(t('ldap.saved'))
      form.setFieldValue('bindPassword', '')
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const clearPwMut = useMutation({
    mutationFn: () => apiPatch<LDAPConfigView>('/auth/ldap', { bindPassword: '' }),
    onSuccess: () => {
      message.success(t('ldap.clearedPassword'))
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const testMut = useMutation({
    mutationFn: () => apiPost<LDAPTestResult>('/auth/ldap/test', {}),
    onSuccess: () => message.success(t('ldap.testOk')),
    onError: (err: Error) => message.error(err.message),
  })

  const bindTestMut = useMutation({
    mutationFn: (v: { username: string; password: string }) =>
      apiPost<LDAPTestResult>('/auth/ldap/test', { username: v.username, password: v.password }),
    onSuccess: (r) => {
      message.success(t('ldap.bindTestOk', { username: r.username }))
      setBindTestOpen(false)
      bindTestForm.resetFields()
    },
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Card title={t('ldap.title')} extra={<Typography.Text type="secondary">{t('ldap.subtitle')}</Typography.Text>}>
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Form<LdapForm>
          form={form}
          layout="vertical"
          onFinish={(v) => saveMut.mutate(v)}
          disabled={isPending || saveMut.isPending}
          style={{ maxWidth: 560 }}
        >
          <Form.Item
            name="enabled"
            label={t('ldap.form.enabled')}
            valuePropName="checked"
            extra={t('ldap.form.enabledExtra')}
          >
            <Switch />
          </Form.Item>
          <Form.Item
            name="host"
            label={t('ldap.form.host')}
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  if (/[ /@:]/.test(s) || s.includes('://')) {
                    return Promise.reject(new Error(t('ldap.form.hostInvalid')))
                  }
                  return Promise.resolve()
                },
              },
            ]}
          >
            <Input placeholder="ldap.example.com" />
          </Form.Item>
          <Form.Item name="port" label={t('ldap.form.port')} extra={t('ldap.form.portExtra')}>
            <InputNumber min={0} max={65535} style={{ width: 160 }} />
          </Form.Item>
          <Form.Item name="tlsMode" label={t('ldap.form.tlsMode')}>
            <Select
              style={{ width: 240 }}
              options={[
                { value: 'none', label: t('ldap.tlsMode.none') },
                { value: 'starttls', label: t('ldap.tlsMode.starttls') },
                { value: 'tls', label: t('ldap.tlsMode.tls') },
              ]}
            />
          </Form.Item>
          <Form.Item
            name="tlsSkipVerify"
            label={t('ldap.form.tlsSkipVerify')}
            valuePropName="checked"
            extra={t('ldap.form.tlsSkipVerifyExtra')}
          >
            <Switch />
          </Form.Item>
          <Form.Item name="bindDn" label={t('ldap.form.bindDn')} extra={t('ldap.form.bindDnExtra')}>
            <Input autoComplete="off" placeholder="cn=admin,dc=example,dc=com" />
          </Form.Item>
          <Form.Item
            name="bindPassword"
            label={t('ldap.form.bindPassword')}
            extra={
              <Space size={8}>
                {data?.bindPasswordConfigured ? (
                  <Tag color="green">{t('configured')}</Tag>
                ) : (
                  <Tag color="orange">{t('notConfigured')}</Tag>
                )}
                <Popconfirm
                  title={t('ldap.clearPasswordConfirm')}
                  description={t('ldap.clearPasswordDesc')}
                  onConfirm={() => clearPwMut.mutate()}
                >
                  <Button size="small" danger loading={clearPwMut.isPending}>
                    {t('ldap.clearPassword')}
                  </Button>
                </Popconfirm>
              </Space>
            }
          >
            <Input.Password placeholder={t('ldap.form.passwordPlaceholder')} autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            name="userSearchBase"
            label={t('ldap.form.userSearchBase')}
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  return /=/.test(s)
                    ? Promise.resolve()
                    : Promise.reject(new Error(t('ldap.form.userSearchBaseInvalid')))
                },
              },
            ]}
          >
            <Input placeholder="ou=people,dc=example,dc=com" />
          </Form.Item>
          <Form.Item
            name="userSearchFilter"
            label={t('ldap.form.userSearchFilter')}
            extra={t('ldap.form.userSearchFilterExtra')}
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  if (!s.includes('%s')) return Promise.reject(new Error(t('ldap.form.filterMissingPlaceholder')))
                  if (!s.startsWith('(') || !s.endsWith(')')) {
                    return Promise.reject(new Error(t('ldap.form.filterInvalid')))
                  }
                  return Promise.resolve()
                },
              },
            ]}
          >
            <Input placeholder="(uid=%s)" autoComplete="off" />
          </Form.Item>
          <Form.Item name="timeoutSeconds" label={t('ldap.form.timeoutSeconds')}>
            <InputNumber min={1} max={120} style={{ width: 160 }} />
          </Form.Item>

          <Form.Item style={{ marginBottom: 0 }}>
            <Space>
              <Button type="primary" htmlType="submit" loading={saveMut.isPending}>
                {t('action.saveConfig')}
              </Button>
              <Popconfirm
                title={t('ldap.testConfirm')}
                description={t('ldap.testConfirmDesc')}
                onConfirm={() => testMut.mutate()}
                disabled={!data?.enabled}
              >
                <Button loading={testMut.isPending} disabled={!data?.enabled}>
                  {t('ldap.testButton')}
                </Button>
              </Popconfirm>
              <Button disabled={!data?.enabled} onClick={() => setBindTestOpen(true)}>
                {t('ldap.bindTestButton')}
              </Button>
              {data?.updatedAt && (
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {t('lastUpdated', { time: fmtTime(data.updatedAt) })}
                </Typography.Text>
              )}
            </Space>
          </Form.Item>
        </Form>
      )}

      <Modal
        title={t('ldap.bindTestModalTitle')}
        open={bindTestOpen}
        onCancel={() => setBindTestOpen(false)}
        confirmLoading={bindTestMut.isPending}
        onOk={() => bindTestForm.submit()}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary" style={{ marginTop: 12 }}>
          {t('ldap.bindTestIntro')}
        </Typography.Paragraph>
        <Form<{ username: string; password: string }>
          form={bindTestForm}
          layout="vertical"
          onFinish={(v) => bindTestMut.mutate(v)}
        >
          <Form.Item name="username" label={t('ldap.form.username')} rules={[{ required: true, message: t('ldap.form.usernameRequired') }]}>
            <Input placeholder={t('ldap.form.usernamePlaceholder')} autoComplete="off" />
          </Form.Item>
          <Form.Item name="password" label={t('ldap.form.password')} rules={[{ required: true, message: t('ldap.form.passwordRequired') }]}>
            <Input.Password autoComplete="new-password" />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
