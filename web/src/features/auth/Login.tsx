// 登录页：用户名密码换会话；服务端写入 HttpOnly Cookie，再次打开无需重新登录。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Form, Input, Typography } from 'antd'
import { useState } from 'react'
import { Navigate, useNavigate } from 'react-router'
import { apiLogin, probeSession } from '../../shared/api'
import { userLabel } from '../../shared/status'

export default function Login() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [error, setError] = useState('')

  // 已有有效会话时直接回首页（例如收藏的是 /login）。
  const session = useQuery({ queryKey: ['session'], queryFn: probeSession, retry: false })

  const loginMut = useMutation({
    mutationFn: (v: { username: string; password: string }) => apiLogin(v.username, v.password),
    onSuccess: (result) => {
      // 上一次未登录探测留下的 null 缓存必须清掉，否则路由守卫会立刻弹回登录页。
      queryClient.removeQueries({ queryKey: ['session'] })
      message.success(`欢迎，${userLabel(result.user)}`)
      navigate('/', { replace: true })
    },
    onError: (err: Error) => setError(err.message),
  })

  if (session.data) return <Navigate to="/" replace />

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
          <img src="/favicon.svg" alt="" width={32} height={32} style={{ flexShrink: 0 }} />
          <Typography.Title level={3} style={{ margin: 0 }}>
            Chalk<span style={{ color: '#c2410c' }}>line</span> 墨线
          </Typography.Title>
        </div>
        <Typography.Text type="secondary">规格驱动开发协作平台 · 控制台</Typography.Text>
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
            label="用户名"
            rules={[{ required: true, message: '请输入用户名' }]}
          >
            <Input autoFocus autoComplete="username" />
          </Form.Item>
          <Form.Item
            name="password"
            label="密码"
            rules={[{ required: true, message: '请输入密码' }]}
          >
            <Input.Password autoComplete="current-password" />
          </Form.Item>
          {error && (
            <Form.Item>
              <Typography.Text type="danger">{error}</Typography.Text>
            </Form.Item>
          )}
          <Button type="primary" htmlType="submit" block loading={loginMut.isPending}>
            登录
          </Button>
        </Form>
      </Card>
    </div>
  )
}
