// 修改密码（右上角头像菜单）：校验当前平台密码后设置新密码。
// LDAP-only 成员的密码由目录服务管理，平台不提供修改入口。
import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, App, Button, Card, Form, Input } from 'antd'
import { apiGet, apiPost } from '../../shared/api'
import type { WhoamiView } from '../../shared/types'

interface PasswordForm {
  currentPassword: string
  newPassword: string
  confirmPassword: string
}

export default function Password() {
  const { message } = App.useApp()
  const [form] = Form.useForm<PasswordForm>()

  const { data } = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  const ldapOnly = data?.user.authSource === 'ldap'

  const changeMut = useMutation({
    mutationFn: (v: PasswordForm) =>
      apiPost<{ status: string }>('/auth/me/password', {
        currentPassword: v.currentPassword,
        newPassword: v.newPassword,
      }),
    onSuccess: () => {
      message.success('密码已修改，下次登录请使用新密码')
      form.resetFields()
    },
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Card title="修改密码" style={{ maxWidth: 480 }}>
      {ldapOnly ? (
        <Alert
          type="info"
          showIcon
          message="当前账号使用 LDAP 认证"
          description="密码由目录服务统一管理，请在 LDAP（或域账号）中修改，平台不保存该密码。"
        />
      ) : (
        <>
          {data?.user.authSource === 'both' && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
              message="双认证账号：这里修改的是平台本地密码，LDAP 密码仍由目录服务管理。"
            />
          )}
          <Form<PasswordForm>
            form={form}
            layout="vertical"
            onFinish={(v) => changeMut.mutate(v)}
            style={{ marginTop: 8 }}
          >
            <Form.Item
              name="currentPassword"
              label="当前密码"
              rules={[{ required: true, message: '请输入当前密码' }]}
            >
              <Input.Password autoComplete="current-password" />
            </Form.Item>
            <Form.Item
              name="newPassword"
              label="新密码"
              rules={[{ required: true, min: 8, message: '至少 8 位' }]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
            <Form.Item
              name="confirmPassword"
              label="确认新密码"
              dependencies={['newPassword']}
              rules={[
                { required: true, message: '请再次输入新密码' },
                ({ getFieldValue }) => ({
                  validator(_, value) {
                    if (!value || getFieldValue('newPassword') === value) return Promise.resolve()
                    return Promise.reject(new Error('两次输入的新密码不一致'))
                  },
                }),
              ]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
            <Button type="primary" htmlType="submit" loading={changeMut.isPending}>
              修改密码
            </Button>
          </Form>
        </>
      )}
    </Card>
  )
}
