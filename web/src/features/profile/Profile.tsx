// 个人属性（右上角头像菜单）：维护本人显示名与邮箱。
// 用户名、角色、状态、认证来源只读展示——这些由 admin 在「用户管理」调整。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Descriptions, Form, Input, Space, Tag, Typography } from 'antd'
import { useEffect } from 'react'
import { apiGet, apiPatch } from '../../shared/api'
import { userLabel } from '../../shared/status'
import type { UpdateProfileInput, UserView, WhoamiView } from '../../shared/types'
import { ApiErrorBanner, PageLoading } from '../../shared/ui'

const AUTH_SOURCE_LABELS: Record<string, string> = {
  local: '本地认证',
  ldap: 'LDAP 认证',
  both: '双认证',
}

const ROLE_COLORS: Record<string, string> = {
  admin: 'red',
  pm: 'blue',
  reviewer: 'purple',
  dev: 'green',
  qa: 'orange',
  tester: 'cyan',
  tm: 'volcano',
}

export default function Profile() {
  const queryClient = useQueryClient()
  const { message } = App.useApp()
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
      message.success('个人属性已更新')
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

  return (
    <Card title="个人属性" style={{ maxWidth: 640 }}>
      <Typography.Paragraph type="secondary" style={{ marginTop: 0 }}>
        {user ? userLabel(user) : '…'}：用户名与角色由管理员维护，这里只可修改显示名与邮箱。
      </Typography.Paragraph>
      <Descriptions column={1} size="small" bordered style={{ marginBottom: 24 }}>
        <Descriptions.Item label="用户名">{user?.username ?? '—'}</Descriptions.Item>
        <Descriptions.Item label="角色">
          <Space size={4} wrap>
            {(user?.roles ?? []).map((r) => (
              <Tag key={r} color={ROLE_COLORS[r] ?? 'default'}>
                {r}
              </Tag>
            ))}
          </Space>
        </Descriptions.Item>
        <Descriptions.Item label="状态">
          {user?.status === 'active' ? <Tag color="green">启用</Tag> : <Tag color="red">停用</Tag>}
        </Descriptions.Item>
        <Descriptions.Item label="认证方式">
          <Tag color="default">{AUTH_SOURCE_LABELS[user?.authSource ?? 'local'] ?? user?.authSource}</Tag>
        </Descriptions.Item>
      </Descriptions>
      <Form<UpdateProfileInput>
        form={form}
        layout="vertical"
        onFinish={(v) => updateMut.mutate(v)}
      >
        <Form.Item
          name="displayName"
          label="姓名"
          rules={[{ required: true, message: '请输入姓名' }]}
        >
          <Input placeholder="如 张三" />
        </Form.Item>
        <Form.Item
          name="email"
          label="邮箱"
          extra="任务通知等邮件会发送到该地址"
          rules={[
            { required: true, message: '请输入邮箱' },
            { type: 'email', message: '需为合法邮箱' },
          ]}
        >
          <Input placeholder="name@example.com" />
        </Form.Item>
        <Button type="primary" htmlType="submit" loading={updateMut.isPending}>
          保存
        </Button>
      </Form>
    </Card>
  )
}
