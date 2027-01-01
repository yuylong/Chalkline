// 用户管理（admin）：成员列表、创建、改显示名/邮箱/角色/启禁用/语言/时区、重置密码。
// 权限判定在后端（admin 之外的请求返回 403），前端只做展示与请求发起。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Form, Input, Modal, Select, Space, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { SUPPORTED_LOCALES } from '../../i18n'
import { apiGet, apiPatch, apiPost } from '../../shared/api'
import { timezoneSelectOptions } from '../../shared/preferences'
import type { CreateUserInput, ListEnvelope, UpdateUserInput, UserView } from '../../shared/types'
import { ApiErrorBanner } from '../../shared/ui'

const ROLE_VALUES = ['admin', 'pm', 'reviewer', 'dev', 'tester', 'tm']

const ROLE_COLORS: Record<string, string> = {
  admin: 'red',
  pm: 'blue',
  reviewer: 'purple',
  dev: 'green',
  tester: 'cyan',
  tm: 'volcano',
}

const AUTH_SOURCE_VALUES = ['local', 'ldap', 'both']

const AUTH_SOURCE_LABEL_KEYS: Record<string, string> = {
  local: 'users.authSource.local',
  ldap: 'users.authSource.ldap',
  both: 'users.authSource.both',
}

const AUTH_SOURCE_COLORS: Record<string, string> = {
  local: 'default',
  ldap: 'geekblue',
  both: 'cyan',
}

export default function UserList() {
  const { t } = useTranslation('admin')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [createOpen, setCreateOpen] = useState(false)
  const [editing, setEditing] = useState<UserView | null>(null)
  const [resetTarget, setResetTarget] = useState<UserView | null>(null)
  const [createForm] = Form.useForm<CreateUserInput>()
  const [editForm] = Form.useForm<UpdateUserInput>()
  const [resetForm] = Form.useForm<{ password: string }>()
  const createAuthSource = Form.useWatch('authSource', createForm) ?? 'local'

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['users'],
    queryFn: () => apiGet<ListEnvelope<UserView>>('/users'),
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['users'] })

  const createMut = useMutation({
    mutationFn: (v: CreateUserInput) => apiPost<UserView>('/users', v),
    onSuccess: () => {
      message.success(t('users.created'))
      setCreateOpen(false)
      createForm.resetFields()
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const updateMut = useMutation({
    mutationFn: (v: { id: string; body: UpdateUserInput }) =>
      apiPatch<UserView>(`/users/${v.id}`, v.body),
    onSuccess: () => {
      message.success(t('users.updated'))
      setEditing(null)
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const resetMut = useMutation({
    mutationFn: (v: { id: string; password: string }) =>
      apiPost<{ status: string }>(`/users/${v.id}/password`, { password: v.password }),
    onSuccess: () => {
      message.success(t('users.passwordReset'))
      setResetTarget(null)
      resetForm.resetFields()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const openEdit = (u: UserView) => {
    setEditing(u)
    editForm.setFieldsValue({
      displayName: u.displayName,
      email: u.email,
      roles: u.roles,
      status: u.status,
      authSource: u.authSource || 'local',
      locale: u.locale || 'zh-CN',
      timezone: u.timezone || '',
    })
  }

  const roleOptions = ROLE_VALUES.map((value) => ({ value, label: t(`users.roleOption.${value}`) }))
  const authSourceOptions = AUTH_SOURCE_VALUES.map((value) => ({
    value,
    label: t(`users.authSource.${value}Option`),
  }))
  const localeOptions = SUPPORTED_LOCALES.map((value) => ({
    value,
    label: t(value === 'en-US' ? 'common:locale.enUS' : 'common:locale.zhCN'),
  }))
  const timezoneOptions = [
    { value: '', label: t('users.form.timezoneDefault') },
    ...timezoneSelectOptions(),
  ]

  return (
    <Card
      title={t('users.title')}
      extra={
        <Button type="primary" onClick={() => setCreateOpen(true)}>
          {t('users.create')}
        </Button>
      }
    >
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Table<UserView>
          rowKey="id"
          loading={isPending}
          scroll={{ x: 'max-content' }}
          dataSource={data?.items ?? []}
          pagination={false}
          columns={[
            { title: t('users.col.username'), dataIndex: 'username', width: 160 },
            {
              title: t('users.col.displayName'),
              dataIndex: 'displayName',
              width: 160,
              render: (v: string) => v || <Typography.Text type="secondary">—</Typography.Text>,
            },
            { title: t('users.col.email'), dataIndex: 'email', ellipsis: true },
            {
              title: t('users.col.roles'),
              dataIndex: 'roles',
              width: 280,
              render: (v: string[]) => (
                <Space size={4} wrap>
                  {v.map((r) => (
                    <Tag key={r} color={ROLE_COLORS[r] ?? 'default'}>
                      {r}
                    </Tag>
                  ))}
                </Space>
              ),
            },
            {
              title: t('users.col.status'),
              dataIndex: 'status',
              width: 90,
              render: (v: string) =>
                v === 'active' ? (
                  <Tag color="green">{t('users.status.active')}</Tag>
                ) : (
                  <Tag color="red">{t('users.status.disabled')}</Tag>
                ),
            },
            {
              title: t('users.col.auth'),
              dataIndex: 'authSource',
              width: 100,
              render: (v: string) => {
                const key = AUTH_SOURCE_LABEL_KEYS[v ?? 'local']
                return (
                  <Tag color={AUTH_SOURCE_COLORS[v ?? 'local'] ?? 'default'}>{key ? t(key) : v}</Tag>
                )
              },
            },
            {
              title: t('users.col.ops'),
              key: 'op',
              width: 200,
              render: (_, r) => (
                <Space>
                  <Button size="small" onClick={() => openEdit(r)}>
                    {t('common:action.edit')}
                  </Button>
                  {/* ldap-only 成员本地密码为随机占位，重置无意义。 */}
                  {(r.authSource ?? 'local') !== 'ldap' && (
                    <Button size="small" onClick={() => setResetTarget(r)}>
                      {t('users.resetPassword')}
                    </Button>
                  )}
                </Space>
              ),
            },
          ]}
        />
      )}

      <Modal
        title={t('users.create')}
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        confirmLoading={createMut.isPending}
        onOk={() => createForm.submit()}
        destroyOnHidden
      >
        <Form<CreateUserInput>
          form={createForm}
          layout="vertical"
          initialValues={{ roles: ['dev'], authSource: 'local', locale: 'zh-CN', timezone: '' }}
          onFinish={(v) => createMut.mutate(v)}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="username"
            label={t('users.form.username')}
            rules={[
              { required: true, message: t('users.form.usernameRequired') },
              { pattern: /^[a-z0-9][a-z0-9_.-]{1,31}$/, message: t('users.form.usernamePattern') },
            ]}
          >
            <Input placeholder={t('users.form.usernamePlaceholder')} autoComplete="off" />
          </Form.Item>
          <Form.Item
            name="displayName"
            label={t('users.form.displayName')}
            rules={[{ required: true, message: t('users.form.displayNameRequired') }]}
          >
            <Input placeholder={t('users.form.displayNamePlaceholder')} />
          </Form.Item>
          <Form.Item
            name="email"
            label={t('users.form.email')}
            rules={[
              { required: true, message: t('users.form.emailRequired') },
              { type: 'email', message: t('users.form.emailInvalid') },
            ]}
          >
            <Input placeholder="name@example.com" />
          </Form.Item>
          <Form.Item name="authSource" label={t('users.form.authSource')} extra={t('users.form.authSourceExtra')}>
            <Select options={authSourceOptions} />
          </Form.Item>
          {createAuthSource !== 'ldap' && (
            <Form.Item
              name="password"
              label={t('users.form.initialPassword')}
              rules={[{ required: true, min: 8, message: t('users.form.passwordMin') }]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
          )}
          <Form.Item
            name="roles"
            label={t('users.form.roles')}
            rules={[{ required: true, message: t('users.form.rolesRequired') }]}
          >
            <Select mode="multiple" options={roleOptions} placeholder={t('users.form.rolesPlaceholder')} />
          </Form.Item>
          <Form.Item name="locale" label={t('users.form.locale')}>
            <Select options={localeOptions} />
          </Form.Item>
          <Form.Item name="timezone" label={t('users.form.timezone')}>
            <Select
              showSearch
              optionFilterProp="label"
              options={timezoneOptions}
              style={{ width: '100%' }}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={editing ? t('users.editTitleWithName', { username: editing.username }) : t('users.editTitle')}
        open={editing !== null}
        onCancel={() => setEditing(null)}
        confirmLoading={updateMut.isPending}
        onOk={() => editForm.submit()}
        destroyOnHidden
      >
        <Form<UpdateUserInput>
          form={editForm}
          layout="vertical"
          onFinish={(v) => editing && updateMut.mutate({ id: editing.id, body: v })}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="displayName"
            label={t('users.form.displayName')}
            rules={[{ required: true, message: t('users.form.displayNameRequired') }]}
          >
            <Input placeholder={t('users.form.displayNamePlaceholder')} />
          </Form.Item>
          <Form.Item
            name="email"
            label={t('users.form.email')}
            rules={[
              { required: true, message: t('users.form.emailRequired') },
              { type: 'email', message: t('users.form.emailInvalid') },
            ]}
          >
            <Input placeholder="name@example.com" />
          </Form.Item>
          <Form.Item
            name="roles"
            label={t('users.form.roles')}
            rules={[{ required: true, message: t('users.form.rolesRequired') }]}
          >
            <Select mode="multiple" options={roleOptions} />
          </Form.Item>
          <Form.Item name="status" label={t('users.form.status')} rules={[{ required: true }]}>
            <Select
              options={[
                { value: 'active', label: t('users.status.active') },
                { value: 'disabled', label: t('users.status.disabled') },
              ]}
            />
          </Form.Item>
          <Form.Item
            name="authSource"
            label={t('users.form.authSource')}
            extra={t('users.form.authSourceEditExtra')}
          >
            <Select options={authSourceOptions} />
          </Form.Item>
          <Form.Item name="locale" label={t('users.form.locale')}>
            <Select options={localeOptions} />
          </Form.Item>
          <Form.Item name="timezone" label={t('users.form.timezone')}>
            <Select
              showSearch
              optionFilterProp="label"
              options={timezoneOptions}
              style={{ width: '100%' }}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={
          resetTarget
            ? t('users.resetTitleWithName', { username: resetTarget.username })
            : t('users.resetTitle')
        }
        open={resetTarget !== null}
        onCancel={() => setResetTarget(null)}
        confirmLoading={resetMut.isPending}
        onOk={() => resetForm.submit()}
        destroyOnHidden
      >
        <Form<{ password: string }>
          form={resetForm}
          layout="vertical"
          onFinish={(v) => resetTarget && resetMut.mutate({ id: resetTarget.id, password: v.password })}
          style={{ marginTop: 16 }}
        >
          <Form.Item
            name="password"
            label={t('users.form.newPassword')}
            rules={[{ required: true, min: 8, message: t('users.form.passwordMin') }]}
          >
            <Input.Password autoComplete="new-password" />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
