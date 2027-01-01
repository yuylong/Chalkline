// 个人属性（右上角头像菜单）：维护本人显示名、邮箱、界面语言与个人时区。
// 用户名、角色、状态、认证来源只读展示——这些由 admin 在「用户管理」调整。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Checkbox, Descriptions, Form, Input, Select, Space, Tag, Typography } from 'antd'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'
import { apiGet, apiPatch } from '../../shared/api'
import {
  ALL_NOTIFY_EVENT_TYPES,
  COMMON_TIMEZONES,
  NOTIFY_EVENT_CATEGORIES,
  useLocalePreference,
  useUserPreferences,
} from '../../shared/preferences'
import type { UpdateProfileInput, UserView, WhoamiView } from '../../shared/types'
import { ApiErrorBanner, PageLoading } from '../../shared/ui'

const ROLE_COLORS: Record<string, string> = {
  admin: 'red',
  pm: 'blue',
  reviewer: 'purple',
  dev: 'green',
  tester: 'cyan',
  tm: 'volcano',
}

export default function Profile() {
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('profile')
  const { locale, changeLocale } = useLocalePreference()
  const { prefs, update: updatePrefs } = useUserPreferences()
  const [form] = Form.useForm<UpdateProfileInput>()

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  const user = data?.user

  useEffect(() => {
    if (user) form.setFieldsValue({ displayName: user.displayName, email: user.email })
  }, [user, form])

  const updateMut = useMutation({
    mutationFn: (v: UpdateProfileInput) => apiPatch<UserView>('/auth/me', v),
    onSuccess: (updated) => {
      message.success(t('updated'))
      queryClient.setQueryData<WhoamiView>(['whoami'], (prev) =>
        prev ? { ...prev, user: updated } : prev,
      )
      // 用户管理（admin）与其他页面的成员展示可能已缓存，失效即可。
      queryClient.invalidateQueries({ queryKey: ['users'] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  if (isPending && !user) return <PageLoading />
  if (isError) return <ApiErrorBanner error={error} />

  const authSource = user?.authSource ?? 'local'
  const enabledEventTypes = prefs.emailEventTypes ?? ALL_NOTIFY_EVENT_TYPES

  return (
    <>
      <Card title={t('title')} style={{ maxWidth: 640 }}>
      <Descriptions column={1} size="small" bordered style={{ marginBottom: 24 }}>
        <Descriptions.Item label={t('username')}>{user?.username ?? '—'}</Descriptions.Item>
        <Descriptions.Item label={t('roles')}>
          <Space size={4} wrap>
            {(user?.roles ?? []).map((r) => (
              <Tag key={r} color={ROLE_COLORS[r] ?? 'default'}>
                {r}
              </Tag>
            ))}
          </Space>
        </Descriptions.Item>
        <Descriptions.Item label={t('status')}>
          {user?.status === 'active' ? (
            <Tag color="green">{t('statusActive')}</Tag>
          ) : (
            <Tag color="red">{t('statusDisabled')}</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label={t('authSource')}>
          <Tag color="default">{t(`authSourceLabels.${authSource}`, { defaultValue: authSource })}</Tag>
        </Descriptions.Item>
        <Descriptions.Item label={t('language')}>
          <Space size={12} wrap>
            <LanguageSwitcher locale={locale} onChange={changeLocale} />
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {t('languageExtra')}
            </Typography.Text>
          </Space>
        </Descriptions.Item>
        <Descriptions.Item label={t('timezone')}>
          <Space size={12} wrap>
            <Select
              value={prefs.timezone || ''}
              onChange={(tz: string) => updatePrefs({ timezone: tz || '' })}
              options={[{ value: '', label: t('timezoneDefault') }, ...COMMON_TIMEZONES]}
              showSearch
              optionFilterProp="label"
              style={{ minWidth: 240 }}
            />
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {t('timezoneExtra')}
            </Typography.Text>
          </Space>
        </Descriptions.Item>
      </Descriptions>
      <Form<UpdateProfileInput>
        form={form}
        layout="vertical"
        onFinish={(v) => updateMut.mutate(v)}
      >
        <Form.Item
          name="displayName"
          label={t('displayName')}
          rules={[{ required: true, message: t('displayNameRequired') }]}
        >
          <Input placeholder={t('displayNamePlaceholder')} />
        </Form.Item>
        <Form.Item
          name="email"
          label={t('email')}
          extra={t('emailExtra')}
          rules={[
            { required: true, message: t('emailRequired') },
            { type: 'email', message: t('emailInvalid') },
          ]}
        >
          <Input placeholder={t('emailPlaceholder')} />
        </Form.Item>
        <Button type="primary" htmlType="submit" loading={updateMut.isPending}>
          {t('save')}
        </Button>
      </Form>
      </Card>
      <Card title={t('notifications.title')} style={{ maxWidth: 640, marginTop: 24 }}>
        <Typography.Paragraph type="secondary" style={{ marginTop: 0 }}>
          {t('notifications.intro')}
        </Typography.Paragraph>
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          {NOTIFY_EVENT_CATEGORIES.map((cat) => (
            <div key={cat.key}>
              <Typography.Text strong>{t(`notifications.categories.${cat.key}`)}</Typography.Text>
              <div style={{ marginTop: 6 }}>
                <Checkbox.Group
                  value={cat.events.filter((ev) => enabledEventTypes.includes(ev))}
                  options={cat.events.map((ev) => ({
                    label: t(`notifications.events.${ev.replace('.', '_')}`),
                    value: ev,
                  }))}
                  onChange={(vals) => {
                    const selected = vals as string[]
                    const others = enabledEventTypes.filter((ev) => !cat.events.includes(ev))
                    const next = new Set([...others, ...selected])
                    updatePrefs({
                      emailEventTypes: ALL_NOTIFY_EVENT_TYPES.filter((ev) => next.has(ev)),
                    })
                  }}
                />
              </div>
            </div>
          ))}
        </Space>
        <Space style={{ marginTop: 16 }} wrap>
          <Button onClick={() => updatePrefs({ emailEventTypes: [...ALL_NOTIFY_EVENT_TYPES] })}>
            {t('notifications.enableAll')}
          </Button>
          <Button onClick={() => updatePrefs({ emailEventTypes: [] })}>
            {t('notifications.disableAll')}
          </Button>
          <Button onClick={() => updatePrefs({ emailEventTypes: null })}>
            {t('notifications.reset')}
          </Button>
        </Space>
      </Card>
    </>
  )
}
