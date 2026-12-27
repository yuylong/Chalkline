// 邮箱配置（admin）：SMTP 发件服务器可视化维护，保存后投递器下一轮即生效。
// 密码经后端 AES-GCM 加密落库（密钥 CHALKLINE_SECRET_KEY），本页只显示
// 「已配置 / 未配置」，永不回显明文；通知按事件发给相关成员（成员设置里的邮箱），
// CHALKLINE_NOTIFY_EMAILS 仅作解析不出相关成员时的兜底收件人。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Form, Input, InputNumber, Popconfirm, Select, Space, Switch, Tag, Typography } from 'antd'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { apiGet, apiPatch, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { SMTPConfigUpdate, SMTPConfigView } from '../../shared/types'

interface SmtpForm {
  enabled: boolean
  host: string
  port: number
  username: string
  from: string
  tlsMode: string
  tlsSkipVerify: boolean
  authMethod: string
  consoleUrl: string
  password?: string
}

export default function SmtpConfig() {
  const { t } = useTranslation('config')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [form] = Form.useForm<SmtpForm>()

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['smtp-config'],
    queryFn: () => apiGet<SMTPConfigView>('/integration/smtp'),
  })

  useEffect(() => {
    if (data) {
      form.setFieldsValue({
        enabled: data.enabled,
        host: data.host,
        port: data.port,
        username: data.username,
        from: data.from,
        tlsMode: data.tlsMode,
        tlsSkipVerify: data.tlsSkipVerify,
        authMethod: data.authMethod,
        consoleUrl: data.consoleUrl,
        password: '',
      })
    }
  }, [data, form])

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['smtp-config'] })

  const saveMut = useMutation({
    mutationFn: (v: SmtpForm) => {
      const body: SMTPConfigUpdate = {
        enabled: v.enabled,
        host: v.host.trim(),
        port: v.port,
        username: v.username.trim(),
        from: v.from.trim(),
        tlsMode: v.tlsMode ?? '', // 清除选择 = 清除库内设置，回退环境变量
        tlsSkipVerify: v.tlsSkipVerify,
        authMethod: v.authMethod ?? '', // 清除选择 = 清除库内设置，回退环境变量
        consoleUrl: (v.consoleUrl ?? '').trim(), // 留空 = 清除库内设置，回退环境变量
      }
      if (v.password && v.password.trim() !== '') body.password = v.password
      return apiPatch<SMTPConfigView>('/integration/smtp', body)
    },
    onSuccess: () => {
      message.success(t('smtp.saved'))
      form.setFieldValue('password', '')
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const clearPwMut = useMutation({
    mutationFn: () => apiPatch<SMTPConfigView>('/integration/smtp', { password: '' }),
    onSuccess: () => {
      message.success(t('smtp.clearedPassword'))
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const testMut = useMutation({
    mutationFn: () => apiPost<{ sent: boolean }>('/integration/smtp/test', {}),
    onSuccess: () => message.success(t('smtp.testSent')),
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Card title={t('smtp.title')} extra={<Typography.Text type="secondary">{t('smtp.subtitle')}</Typography.Text>}>
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Form<SmtpForm>
          form={form}
          layout="vertical"
          onFinish={(v) => saveMut.mutate(v)}
          disabled={isPending || saveMut.isPending}
          style={{ maxWidth: 560 }}
        >
          <Form.Item name="enabled" label={t('smtp.form.enabled')} valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item
            name="consoleUrl"
            label={t('smtp.form.consoleUrl')}
            extra={
              data?.envConsoleUrl
                ? t('smtp.form.consoleUrlEnv', { value: data.envConsoleUrl })
                : t('smtp.form.consoleUrlExtra')
            }
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  let u: URL
                  try {
                    u = new URL(s)
                  } catch {
                    return Promise.reject(new Error(t('smtp.form.consoleUrlInvalid')))
                  }
                  if (u.protocol !== 'http:' && u.protocol !== 'https:') {
                    return Promise.reject(new Error(t('smtp.form.consoleUrlInvalid')))
                  }
                  if (u.search || u.hash || u.username || u.password) {
                    return Promise.reject(new Error(t('smtp.form.consoleUrlQueryInvalid')))
                  }
                  return Promise.resolve()
                },
              },
            ]}
          >
            <Input placeholder="https://chalkline.example.com" />
          </Form.Item>
          <Form.Item
            name="host"
            label={t('smtp.form.host')}
            extra={data?.envHost ? t('smtp.form.envDefault', { value: data.envHost }) : t('smtp.form.emptyDefault')}
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  if (/[ /@:]/.test(s) || s.includes('://')) {
                    return Promise.reject(new Error(t('smtp.form.hostInvalid')))
                  }
                  return Promise.resolve()
                },
              },
            ]}
          >
            <Input placeholder="smtp.example.com" />
          </Form.Item>
          <Form.Item name="port" label={t('smtp.form.port')} extra={t('smtp.form.portExtra')}>
            <InputNumber min={0} max={65535} style={{ width: 160 }} />
          </Form.Item>
          <Form.Item
            name="tlsMode"
            label={t('smtp.form.tlsMode')}
            extra={
              data?.envTlsMode
                ? t('smtp.form.tlsModeEnv', { value: data.envTlsMode })
                : t('smtp.form.tlsModeExtra')
            }
          >
            <Select
              allowClear
              style={{ width: 200 }}
              placeholder={t('smtp.form.useEnvDefault')}
              options={[
                { value: 'none', label: t('smtp.tlsMode.none') },
                { value: 'starttls', label: t('smtp.tlsMode.starttls') },
                { value: 'tls', label: t('smtp.tlsMode.tls') },
              ]}
            />
          </Form.Item>
          <Form.Item
            name="tlsSkipVerify"
            label={t('smtp.form.tlsSkipVerify')}
            valuePropName="checked"
            extra={t('smtp.form.tlsSkipVerifyExtra')}
          >
            <Switch />
          </Form.Item>
          <Form.Item
            name="authMethod"
            label={t('smtp.form.authMethod')}
            extra={
              data?.envAuthMethod
                ? t('smtp.form.authMethodEnv', { value: data.envAuthMethod })
                : t('smtp.form.authMethodExtra')
            }
          >
            <Select
              allowClear
              style={{ width: 280 }}
              placeholder={t('smtp.form.useEnvDefault')}
              options={[
                { value: 'auto', label: t('smtp.authMethod.auto') },
                { value: 'plain', label: t('smtp.authMethod.plain') },
                { value: 'login', label: t('smtp.authMethod.login') },
                { value: 'cram-md5', label: t('smtp.authMethod.cramMd5') },
              ]}
            />
          </Form.Item>
          <Form.Item name="username" label={t('smtp.form.username')}>
            <Input autoComplete="off" />
          </Form.Item>
          <Form.Item
            name="password"
            label={t('smtp.form.password')}
            extra={
              <Space size={8}>
                {data?.passwordConfigured ? (
                  <Tag color="green">{t('configured')}</Tag>
                ) : (
                  <Tag color="orange">{t('notConfigured')}</Tag>
                )}
                <Popconfirm
                  title={t('smtp.clearPasswordConfirm')}
                  description={t('smtp.clearPasswordDesc')}
                  onConfirm={() => clearPwMut.mutate()}
                >
                  <Button size="small" danger loading={clearPwMut.isPending}>
                    {t('smtp.clearPassword')}
                  </Button>
                </Popconfirm>
              </Space>
            }
          >
            <Input.Password placeholder={t('smtp.form.passwordPlaceholder')} autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            name="from"
            label={t('smtp.form.from')}
            extra={data?.envFrom ? t('smtp.form.envDefault', { value: data.envFrom }) : t('smtp.form.emptyDefault')}
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  return /^[^\s@]+@[^\s@]+$/.test(s)
                    ? Promise.resolve()
                    : Promise.reject(new Error(t('smtp.form.fromInvalid')))
                },
              },
            ]}
          >
            <Input placeholder="chalk@example.com" />
          </Form.Item>

          <Form.Item label={t('smtp.form.fallbackRecipients')} extra={t('smtp.form.fallbackRecipientsExtra')}>
            {data?.envRecipients.length ? (
              <Space size={4} wrap>
                {data.envRecipients.map((r) => (
                  <Tag key={r}>{r}</Tag>
                ))}
              </Space>
            ) : (
              <Tag>{t('smtp.form.noFallbackRecipients')}</Tag>
            )}
          </Form.Item>

          <Form.Item style={{ marginBottom: 0 }}>
            <Space>
              <Button type="primary" htmlType="submit" loading={saveMut.isPending}>
                {t('action.saveConfig')}
              </Button>
              <Popconfirm
                title={t('smtp.testConfirm')}
                description={t('smtp.testConfirmDesc')}
                onConfirm={() => testMut.mutate()}
                disabled={!data?.enabled}
              >
                <Button loading={testMut.isPending} disabled={!data?.enabled}>
                  {t('smtp.sendTest')}
                </Button>
              </Popconfirm>
              {data?.updatedAt && (
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {t('lastUpdated', { time: fmtTime(data.updatedAt) })}
                </Typography.Text>
              )}
            </Space>
          </Form.Item>
        </Form>
      )}
    </Card>
  )
}
