// 登录页：用户名密码换会话；服务端写入 HttpOnly Cookie，再次打开无需重新登录。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Form, Input, Typography } from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useNavigate } from 'react-router'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'
import { useI18nLocale } from '../../i18n/I18nProvider'
import { apiLogin, probeSession } from '../../shared/api'
import { userLabel } from '../../shared/status'

export default function Login() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { t } = useTranslation('auth')
  const { locale, setLocale } = useI18nLocale()
  const [error, setError] = useState('')

  // 已有有效会话时直接回首页（例如收藏的是 /login）。
  const session = useQuery({ queryKey: ['session'], queryFn: probeSession, retry: false })

  const loginMut = useMutation({
    mutationFn: (v: { username: string; password: string }) => apiLogin(v.username, v.password),
    onSuccess: (result) => {
      // 上一次未登录探测留下的 null 缓存必须清掉，否则路由守卫会立刻弹回登录页。
      queryClient.removeQueries({ queryKey: ['session'] })
      message.success(t('welcome', { name: userLabel(result.user) }))
      navigate('/', { replace: true })
    },
    onError: (err: Error) => setError(err.message),
  })

  if (session.data) return <Navigate to="/" replace />

  const brandTitle = t('brandTitle')

  return (
    <div
      style={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        background: '#f6f7f9',
        padding: 16,
      }}
    >
      <Card style={{ width: '100%', maxWidth: 380 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flex: 1, minWidth: 0 }}>
            <img src="/favicon.svg" alt="" width={32} height={32} style={{ flexShrink: 0 }} />
            <Typography.Title level={3} style={{ margin: 0 }}>
              Chalk<span style={{ color: '#c2410c' }}>line</span>
              {brandTitle ? ` ${brandTitle}` : ''}
            </Typography.Title>
          </div>
          {/* 未登录时语言仅本地生效（localStorage 兜底），登录后以账号语言偏好为准 */}
          <LanguageSwitcher locale={locale} onChange={(next) => setLocale(next)} compact />
        </div>
        <Typography.Text type="secondary">{t('subtitle')}</Typography.Text>
        <Form
          layout="vertical"
          style={{ marginTop: 24 }}
          onFinish={(v: { username: string; password: string }) => {
            setError('')
            loginMut.mutate(v)
          }}
        >
          <Form.Item
            name="username"
            label={t('username')}
            rules={[{ required: true, message: t('usernameRequired') }]}
          >
            <Input autoFocus autoComplete="username" />
          </Form.Item>
          <Form.Item
            name="password"
            label={t('password')}
            rules={[{ required: true, message: t('passwordRequired') }]}
          >
            <Input.Password autoComplete="current-password" />
          </Form.Item>
          {error && (
            <Form.Item>
              <Typography.Text type="danger">{error}</Typography.Text>
            </Form.Item>
          )}
          <Button type="primary" htmlType="submit" block loading={loginMut.isPending}>
            {t('submit')}
          </Button>
        </Form>
      </Card>
    </div>
  )
}
