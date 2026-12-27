// 修改密码（右上角头像菜单）：校验当前平台密码后设置新密码。
// LDAP-only 成员的密码由目录服务管理，平台不提供修改入口。
import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, App, Button, Card, Form, Input } from 'antd'
import { useTranslation } from 'react-i18next'
import { apiGet, apiPost } from '../../shared/api'
import type { WhoamiView } from '../../shared/types'

interface PasswordForm {
  currentPassword: string
  newPassword: string
  confirmPassword: string
}

export default function Password() {
  const { message } = App.useApp()
  const { t } = useTranslation('profile')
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
      message.success(t('password.changed'))
      form.resetFields()
    },
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Card title={t('password.title')} style={{ maxWidth: 480 }}>
      {ldapOnly ? (
        <Alert
          type="info"
          showIcon
          message={t('password.ldapOnlyTitle')}
          description={t('password.ldapOnlyDesc')}
        />
      ) : (
        <>
          {data?.user.authSource === 'both' && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
              message={t('password.bothNotice')}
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
              label={t('password.current')}
              rules={[{ required: true, message: t('password.currentRequired') }]}
            >
              <Input.Password autoComplete="current-password" />
            </Form.Item>
            <Form.Item
              name="newPassword"
              label={t('password.new')}
              rules={[{ required: true, min: 8, message: t('password.newRequired') }]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
            <Form.Item
              name="confirmPassword"
              label={t('password.confirm')}
              dependencies={['newPassword']}
              rules={[
                { required: true, message: t('password.confirmRequired') },
                ({ getFieldValue }) => ({
                  validator(_, value) {
                    if (!value || getFieldValue('newPassword') === value) return Promise.resolve()
                    return Promise.reject(new Error(t('password.mismatch')))
                  },
                }),
              ]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
            <Button type="primary" htmlType="submit" loading={changeMut.isPending}>
              {t('password.submit')}
            </Button>
          </Form>
        </>
      )}
    </Card>
  )
}
