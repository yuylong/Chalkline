// 迭代级 Provider 绑定：成果物（必选）/ 流程记录（可选）/ 代码库（可选，可多个）。
// 连接信息随迭代固化，节点详情页据此展示可点击的跳转入口；首次提交成果物后冻结。
// baseURL 下拉建议来自全局服务器列表（admin 维护的多个 git / svn / redmine / outline），
// 也可手填任意地址；未配置个人凭据时提示回退公共 Key 出站。
import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, App, AutoComplete, Button, Card, Form, Input, Modal, Select, Space, Tag, Typography } from 'antd'
import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { apiGet, apiPut } from '../../shared/api'
import type {
  IterationProviderInput,
  IterationProviderView,
  IterationProvidersView,
  ListEnvelope,
  ProviderEndpointView,
} from '../../shared/types'

/** 分类展示元数据。 */
export const PROVIDER_CATEGORY_META: Record<string, { labelKey: string; color: string; hintKey: string }> = {
  artifact: { labelKey: 'providers.category.artifact', color: 'orange', hintKey: 'providers.hint.required' },
  process: { labelKey: 'providers.category.process', color: 'blue', hintKey: 'providers.hint.optional' },
  code: { labelKey: 'providers.category.code', color: 'geekblue', hintKey: 'providers.hint.optional' },
}

/** 每类可选的 provider（与后端 workitem.categoryProviders 对齐）。 */
export const CATEGORY_PROVIDER_OPTIONS: Record<string, { value: string; labelKey: string }[]> = {
  artifact: [
    { value: 'inline', labelKey: 'providers.options.artifactInline' },
    { value: 'outline', labelKey: 'providers.options.artifactOutline' },
    { value: 'git', labelKey: 'providers.options.artifactGit' },
    { value: 'svn', labelKey: 'providers.options.artifactSvn' },
  ],
  process: [{ value: 'redmine', labelKey: 'providers.options.redmine' }],
  code: [
    { value: 'git', labelKey: 'providers.options.git' },
    { value: 'svn', labelKey: 'providers.options.svn' },
  ],
}

/** 认证方式（与后端 workitem.ProviderAuthType 对齐）。 */
export const AUTH_TYPE_OPTIONS: { value: string; labelKey: string }[] = [
  { value: 'token', labelKey: 'providers.auth.tokenOption' },
  { value: 'basic', labelKey: 'providers.auth.basicOption' },
]

/** 表单值形状（迭代创建与迭代详情配置页共用）。 */
export interface ProviderFormValues {
  artifactProvider?: string
  artifactBaseUrl?: string
  artifactTarget?: string
  artifactDirTemplate?: string
  artifactAuthType?: string
  artifactAuthUsername?: string
  artifactAuthSecret?: string
  processProvider?: string
  processBaseUrl?: string
  processTarget?: string
  processAuthType?: string
  processAuthUsername?: string
  processAuthSecret?: string
  codeProviders?: {
    provider?: string
    baseUrl?: string
    target?: string
    dirTemplate?: string
    branch?: string
    authType?: string
    authUsername?: string
    authSecret?: string
  }[]
}

function httpUrlRule(t: TFunction) {
  return {
    validator: (_: unknown, v?: string) => {
      const s = (v ?? '').trim()
      if (!s) return Promise.resolve()
      try {
        const u = new URL(s)
        if (u.protocol !== 'http:' && u.protocol !== 'https:') {
          return Promise.reject(new Error(t('providers.errors.mustBeHttp')))
        }
        if (u.username || u.password) {
          return Promise.reject(new Error(t('providers.errors.noCredentials')))
        }
        return Promise.resolve()
      } catch {
        return Promise.reject(new Error(t('providers.errors.invalidUrl')))
      }
    },
  }
}

/** 绑定 → 表单值（配置弹窗打开时预填）。 */
export function providersToForm(items?: IterationProviderView[]): ProviderFormValues {
  const artifact = (items ?? []).find((i) => i.category === 'artifact')
  const processBinding = (items ?? []).find((i) => i.category === 'process')
  const code = (items ?? []).filter((i) => i.category === 'code')
  return {
    artifactProvider: artifact?.provider ?? 'inline',
    artifactBaseUrl: artifact?.baseUrl,
    artifactTarget: artifact?.target,
    artifactDirTemplate: artifact?.dirTemplate,
    artifactAuthType: artifact?.authType || undefined,
    artifactAuthUsername: artifact?.authUsername,
    processProvider: processBinding?.provider,
    processBaseUrl: processBinding?.baseUrl,
    processTarget: processBinding?.target,
    processAuthType: processBinding?.authType || undefined,
    processAuthUsername: processBinding?.authUsername,
    codeProviders: code.map((c) => ({
      provider: c.provider,
      baseUrl: c.baseUrl,
      target: c.target,
      dirTemplate: c.dirTemplate,
      branch: c.branch,
      authType: c.authType || undefined,
      authUsername: c.authUsername,
    })),
  }
}

/** 表单值 → 绑定入参（成果物必选，流程/代码按填写情况生成）。
 *  凭据字段只在选择认证方式后提交；secret 留空表示保持库内已有凭据。 */
export function formToProviders(v: ProviderFormValues): IterationProviderInput[] {
  const out: IterationProviderInput[] = []
  const artifactProvider = v.artifactProvider ?? 'inline'
  const artifactExternal = artifactProvider !== 'inline'
  out.push({
    category: 'artifact',
    provider: artifactProvider,
    baseUrl: artifactExternal ? (v.artifactBaseUrl ?? '').trim() : '',
    target: artifactExternal ? (v.artifactTarget ?? '').trim() : '',
    dirTemplate: artifactExternal ? (v.artifactDirTemplate ?? '').trim() : '',
    authType: artifactExternal ? (v.artifactAuthType ?? '') : '',
    authUsername: artifactExternal && v.artifactAuthType === 'basic' ? (v.artifactAuthUsername ?? '').trim() : '',
    authSecret: artifactExternal ? (v.artifactAuthSecret ?? '').trim() : '',
  })
  if (v.processProvider) {
    out.push({
      category: 'process',
      provider: v.processProvider,
      baseUrl: (v.processBaseUrl ?? '').trim(),
      target: (v.processTarget ?? '').trim(),
      authType: v.processAuthType ?? '',
      authUsername: v.processAuthType === 'basic' ? (v.processAuthUsername ?? '').trim() : '',
      authSecret: (v.processAuthSecret ?? '').trim(),
    })
  }
  for (const c of v.codeProviders ?? []) {
    if (!c?.provider) continue
    out.push({
      category: 'code',
      provider: c.provider,
      baseUrl: (c.baseUrl ?? '').trim(),
      target: (c.target ?? '').trim(),
      dirTemplate: (c.dirTemplate ?? '').trim(),
      branch: (c.branch ?? '').trim(),
      authType: c.authType ?? '',
      authUsername: c.authType === 'basic' ? (c.authUsername ?? '').trim() : '',
      authSecret: (c.authSecret ?? '').trim(),
    })
  }
  return out
}

/** 下拉提示箭头（不引入额外图标依赖）。 */
const caretIcon = <span style={{ opacity: 0.45 }}>▾</span>

/** 认证字段：三种 provider 共用（留空即沿用服务端环境变量）。 */
function AuthFields({
  typeField,
  usernameField,
  secretField,
}: {
  typeField: string | (string | number)[]
  usernameField: string | (string | number)[]
  secretField: string | (string | number)[]
}) {
  const { t } = useTranslation('iterations')
  return (
    <>
      <Form.Item
        name={typeField}
        label={t('providers.auth.typeLabel')}
        extra={t('providers.auth.typeExtra')}
      >
        <Select
          allowClear
          placeholder={t('providers.auth.typePlaceholder')}
          options={AUTH_TYPE_OPTIONS.map((o) => ({ value: o.value, label: t(o.labelKey) }))}
        />
      </Form.Item>
      <Form.Item noStyle shouldUpdate>
        {({ getFieldValue }) => {
          const authType: string | undefined = getFieldValue(typeField)
          if (!authType) return null
          return (
            <>
              {authType === 'basic' ? (
                <Form.Item
                  name={usernameField}
                  label={t('providers.auth.usernameLabel')}
                  rules={[{ required: true, message: t('providers.auth.usernameRequired') }]}
                >
                  <Input autoComplete="off" />
                </Form.Item>
              ) : null}
              <Form.Item
                name={secretField}
                label={authType === 'basic' ? t('providers.auth.passwordLabel') : t('providers.auth.tokenLabel')}
                rules={[{ required: authType === 'basic', message: t('providers.auth.secretRequired') }]}
                extra={t('providers.auth.secretExtra')}
              >
                <Input.Password placeholder="••••••" autoComplete="new-password" />
              </Form.Item>
            </>
          )
        }}
      </Form.Item>
    </>
  )
}

/** 配置表单字段：迭代创建弹窗与迭代详情配置弹窗共用。 */
export function ProviderBindingFields() {
  const { t } = useTranslation('iterations')
  // 全局服务器列表（成员可读已启用项）：迭代绑定的下拉建议来源，也可手填任意地址。
  const { data: endpoints } = useQuery({
    queryKey: ['provider-endpoints'],
    queryFn: () => apiGet<ListEnvelope<ProviderEndpointView>>('/integration/endpoints'),
  })
  /** 列表中该类型的已启用服务器 → 下拉建议（带展示名）。 */
  const suggestions = (...kinds: string[]) => {
    const seen = new Set<string>()
    const out: { value: string; label: string }[] = []
    for (const k of kinds) {
      for (const e of endpoints?.items ?? []) {
        if (e.kind !== k || seen.has(e.baseUrl)) continue
        seen.add(e.baseUrl)
        out.push({ value: e.baseUrl, label: `${e.label}${e.note ? ` · ${e.note}` : ''}` })
      }
    }
    return out
  }

  return (
    <Space direction="vertical" size={4} style={{ width: '100%' }}>
      <Typography.Text strong>{t('providers.fields.artifactHeading')}</Typography.Text>
      <Form.Item
        name="artifactProvider"
        label={t('providers.fields.artifactProviderLabel')}
        initialValue="inline"
        rules={[{ required: true, message: t('providers.fields.artifactProviderRequired') }]}
      >
        <Select options={CATEGORY_PROVIDER_OPTIONS.artifact.map((o) => ({ value: o.value, label: t(o.labelKey) }))} />
      </Form.Item>
      <Form.Item noStyle shouldUpdate={(a, b) => a.artifactProvider !== b.artifactProvider}>
        {({ getFieldValue }) => {
          const p: string = getFieldValue('artifactProvider') ?? 'inline'
          if (p === 'inline') return null
          return (
            <>
              <Form.Item
                name="artifactBaseUrl"
                label={t('providers.fields.baseUrlLabel')}
                rules={[{ required: true, message: t('providers.fields.baseUrlRequired') }, httpUrlRule(t)]}
                extra={t('providers.fields.artifactBaseUrlExtra')}
              >
                <AutoComplete options={suggestions(p)}>
                  <Input suffix={caretIcon} placeholder="https://…" />
                </AutoComplete>
              </Form.Item>
              <Form.Item
                name="artifactTarget"
                label={p === 'outline' ? t('providers.fields.artifactTargetOutline') : t('providers.fields.artifactTargetRepo')}
                rules={[{ required: true, message: t('providers.fields.artifactTargetRequired') }]}
                extra={p === 'outline' ? t('providers.fields.artifactTargetOutlineExtra') : t('providers.fields.artifactTargetRepoExtra')}
              >
                <Input />
              </Form.Item>
              {p === 'git' || p === 'svn' ? (
                <Form.Item
                  name="artifactDirTemplate"
                  label={t('providers.fields.dirTemplateLabel')}
                  extra={t('providers.fields.dirTemplateExtra')}
                >
                  <Input placeholder="chalkline/{iteration}/{node}" />
                </Form.Item>
              ) : null}
              <AuthFields
                typeField="artifactAuthType"
                usernameField="artifactAuthUsername"
                secretField="artifactAuthSecret"
              />
            </>
          )
        }}
      </Form.Item>

      <Typography.Text strong style={{ marginTop: 8 }}>
        {t('providers.fields.processHeading')}
      </Typography.Text>
      <Form.Item name="processProvider" label={t('providers.fields.processProviderLabel')}>
        <Select
          allowClear
          placeholder={t('providers.fields.processProviderPlaceholder')}
          options={CATEGORY_PROVIDER_OPTIONS.process.map((o) => ({ value: o.value, label: t(o.labelKey) }))}
        />
      </Form.Item>
      <Form.Item noStyle shouldUpdate={(a, b) => a.processProvider !== b.processProvider}>
        {({ getFieldValue }) =>
          getFieldValue('processProvider') ? (
            <>
              <Form.Item
                name="processBaseUrl"
                label={t('providers.fields.redmineUrlLabel')}
                rules={[{ required: true, message: t('providers.fields.redmineUrlRequired') }, httpUrlRule(t)]}
                extra={t('providers.fields.endpointExtra')}
              >
                <AutoComplete options={suggestions('redmine')}>
                  <Input suffix={caretIcon} placeholder="https://redmine.example.com" />
                </AutoComplete>
              </Form.Item>
              <Form.Item
                name="processTarget"
                label={t('providers.fields.redmineProjectLabel')}
                rules={[{ required: true, message: t('providers.fields.redmineProjectRequired') }]}
              >
                <Input placeholder={t('providers.fields.redmineProjectPlaceholder')} />
              </Form.Item>
              <AuthFields
                typeField="processAuthType"
                usernameField="processAuthUsername"
                secretField="processAuthSecret"
              />
            </>
          ) : null
        }
      </Form.Item>

      <Typography.Text strong style={{ marginTop: 8 }}>
        {t('providers.fields.codeHeading')}
      </Typography.Text>
      <Form.List name="codeProviders">
        {(fields, { add, remove }) => (
          <>
            {fields.map((field) => (
              <Card
                key={field.key}
                size="small"
                title={t('providers.fields.codeCardTitle', { index: field.name + 1 })}
                extra={
                  <Button size="small" type="text" danger onClick={() => remove(field.name)}>
                    {t('common:action.remove')}
                  </Button>
                }
                style={{ marginBottom: 8 }}
              >
                <Form.Item
                  name={[field.name, 'provider']}
                  label={t('providers.fields.codeTypeLabel')}
                  initialValue="git"
                  rules={[{ required: true }]}
                >
                  <Select options={CATEGORY_PROVIDER_OPTIONS.code.map((o) => ({ value: o.value, label: t(o.labelKey) }))} />
                </Form.Item>
                <Form.Item
                  name={[field.name, 'baseUrl']}
                  label={t('providers.fields.baseUrlLabel')}
                  rules={[{ required: true, message: t('providers.fields.baseUrlRequired') }, httpUrlRule(t)]}
                  extra={t('providers.fields.endpointExtra')}
                >
                  <AutoComplete options={suggestions('git', 'svn')}>
                    <Input suffix={caretIcon} placeholder="https://git.example.com" />
                  </AutoComplete>
                </Form.Item>
                <Form.Item
                  name={[field.name, 'target']}
                  label={t('providers.fields.codeTargetLabel')}
                  rules={[{ required: true, message: t('providers.fields.codeTargetRequired') }]}
                >
                  <Input placeholder={t('providers.fields.codeTargetPlaceholder')} />
                </Form.Item>
                <Form.Item name={[field.name, 'branch']} label={t('providers.fields.branchLabel')}>
                  <Input placeholder="main" />
                </Form.Item>
                <AuthFields
                  typeField={[field.name, 'authType']}
                  usernameField={[field.name, 'authUsername']}
                  secretField={[field.name, 'authSecret']}
                />
              </Card>
            ))}
            <Button type="dashed" block onClick={() => add({ provider: 'git' })}>
              {t('providers.fields.addCode')}
            </Button>
          </>
        )}
      </Form.List>
    </Space>
  )
}

/** 展示用连接地址：baseURL 与仓库/集合路径直接拼接，避免空格被误认为地址的一部分。 */
function bindingAddress(baseUrl?: string, target?: string): string {
  const base = (baseUrl ?? '').trim().replace(/\/+$/, '')
  const t = (target ?? '').trim()
  if (!t) return base
  if (/^https?:\/\//.test(t)) return t
  return `${base}/${t.replace(/^\/+/, '')}`
}

/** 单条绑定展示（provider + 连接地址 + 跳转 + 凭据状态）。 */
export function ProviderBindingLine({ item }: { item: IterationProviderView }) {
  const { t } = useTranslation('iterations')
  const meta = PROVIDER_CATEGORY_META[item.category]
  const label = item.provider === 'inline' ? t('providers.binding.inline') : bindingAddress(item.baseUrl, item.target)
  const auth = (() => {
    if (item.provider === 'inline') return null
    if (item.personalSecretConfigured) {
      return <Tag color="green">{t('providers.binding.personalKey')}</Tag>
    }
    if (item.secretConfigured) {
      return <Tag color="orange">{t('providers.binding.fallbackIterationKey')}</Tag>
    }
    if (item.envSecretConfigured) {
      return <Tag color="orange">{t('providers.binding.fallbackPublicKey')}</Tag>
    }
    return <Tag color="red">{t('providers.binding.noKey')}</Tag>
  })()
  return (
    <Space wrap size={[8, 4]}>
      <Tag color={meta?.color ?? 'default'}>{item.provider}</Tag>
      <Typography.Text code>{label}</Typography.Text>
      {item.branch ? <Typography.Text type="secondary">{t('providers.binding.branch', { branch: item.branch })}</Typography.Text> : null}
      {auth}
      {item.linkUrl ? (
        <a href={item.linkUrl} target="_blank" rel="noreferrer">
          {t('providers.binding.open')}
        </a>
      ) : null}
    </Space>
  )
}

/** 三类绑定概览：节点详情页与迭代详情页共用。 */
export function ProviderBindingSummary({ providers }: { providers?: IterationProvidersView }) {
  const navigate = useNavigate()
  const { t } = useTranslation('iterations')
  const items = providers?.items ?? []
  const external = items.filter((i) => i.provider !== 'inline')
  const missingPersonal = external.filter((i) => !i.personalSecretConfigured)
  return (
    <Space direction="vertical" size={8} style={{ width: '100%' }}>
      {external.length > 0 && missingPersonal.length > 0 ? (
        <Alert
          type="warning"
          showIcon
          message={t('providers.summary.missingKeyTitle')}
          description={t('providers.summary.missingKeyDesc', {
            providers: [...new Set(missingPersonal.map((i) => i.provider))].join(' / '),
          })}
          action={
            <Button size="small" type="link" onClick={() => navigate('/credentials')}>
              {t('providers.summary.configureKey')}
            </Button>
          }
          style={{ marginBottom: 4 }}
        />
      ) : null}
      {Object.keys(PROVIDER_CATEGORY_META).map((cat) => {
        const group = items.filter((i) => i.category === cat)
        const meta = PROVIDER_CATEGORY_META[cat]
        return (
          <div key={cat}>
            <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block' }}>
              {t(meta.labelKey)}{t(meta.hintKey)}
            </Typography.Text>
            {group.length === 0 ? (
              <Typography.Text type="secondary">{t('providers.summary.notConfigured')}</Typography.Text>
            ) : (
              <Space direction="vertical" size={2}>
                {group.map((i, idx) => (
                  <ProviderBindingLine key={`${i.category}-${i.provider}-${idx}`} item={i} />
                ))}
              </Space>
            )}
          </div>
        )
      })}
    </Space>
  )
}

/** 迭代详情页的 Provider 卡片：展示 + 初始化阶段配置。 */
export function IterationProvidersCard({
  providers,
  onChanged,
}: {
  providers: IterationProvidersView
  onChanged?: () => void
}) {
  const { message } = App.useApp()
  const navigate = useNavigate()
  const { t } = useTranslation('iterations')
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm<ProviderFormValues>()

  // 凭据轮换：独立入口，绑定冻结后仍可用（公司会定期更换 Key）。
  const [credOpen, setCredOpen] = useState(false)
  const [credID, setCredID] = useState('')
  const [credForm] = Form.useForm<{ authType?: string; authUsername?: string; authSecret?: string }>()
  const externalItems = providers.items.filter((i) => i.provider !== 'inline')

  const credMut = useMutation({
    mutationFn: (v: { authType?: string; authUsername?: string; authSecret?: string }) =>
      apiPut<IterationProvidersView>(
        `/iterations/${providers.iterationId}/providers/${credID}/credential`,
        {
          authType: v.authType ?? '',
          authUsername: v.authType === 'basic' ? (v.authUsername ?? '') : '',
          authSecret: (v.authSecret ?? '').trim(),
        },
      ),
    onSuccess: () => {
      message.success(t('providers.messages.credentialUpdated'))
      setCredOpen(false)
      onChanged?.()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const openCredential = () => {
    const first = externalItems[0]
    if (!first) return
    setCredID(first.id)
    credForm.setFieldsValue({
      authType: first.authType || undefined,
      authUsername: first.authUsername,
      authSecret: '',
    })
    setCredOpen(true)
  }

  const pickCredentialTarget = (id: string) => {
    setCredID(id)
    const item = externalItems.find((i) => i.id === id)
    credForm.setFieldsValue({
      authType: item?.authType || undefined,
      authUsername: item?.authUsername,
      authSecret: '',
    })
  }

  const saveMut = useMutation({
    mutationFn: (v: ProviderFormValues) =>
      apiPut<IterationProvidersView>(`/iterations/${providers.iterationId}/providers`, {
        items: formToProviders(v),
      }),
    onSuccess: () => {
      message.success(t('providers.messages.bindingSaved'))
      setOpen(false)
      onChanged?.()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const openEdit = () => {
    form.setFieldsValue(providersToForm(providers.items))
    setOpen(true)
  }

  return (
    <Card
      title={t('providers.card.title')}
      extra={
        <Space>
          {externalItems.length > 0 && providers.canManageCredential ? (
            <Button
              size="small"
              onClick={openCredential}
              title={t('providers.card.credentialButtonTitle')}
            >
              {t('providers.card.updateCredential')}
            </Button>
          ) : null}
          {providers.canManageBinding ? (
            <Button size="small" type="primary" onClick={openEdit}>
              {t('providers.card.configure')}
            </Button>
          ) : (
            <Tag>{providers.lockedReason ?? t('providers.card.readOnly')}</Tag>
          )}
        </Space>
      }
    >
      <ProviderBindingSummary providers={providers} />
      <Modal
        title={t('providers.modal.title')}
        open={open}
        onCancel={() => setOpen(false)}
        confirmLoading={saveMut.isPending}
        onOk={() => form.submit()}
        width={680}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary" style={{ marginTop: 8 }}>
          {t('providers.modal.intro')}
        </Typography.Paragraph>
        <Form<ProviderFormValues> form={form} layout="vertical" onFinish={(v) => saveMut.mutate(v)}>
          <ProviderBindingFields />
        </Form>
      </Modal>

      <Modal
        title={t('providers.credentialModal.title')}
        open={credOpen}
        onCancel={() => setCredOpen(false)}
        confirmLoading={credMut.isPending}
        onOk={() => credForm.submit()}
        destroyOnHidden
      >
        <Alert
          type="info"
          showIcon
          message={t('providers.credentialModal.alertTitle')}
          description={t('providers.credentialModal.alertDesc')}
          action={
            <Button size="small" type="link" onClick={() => navigate('/credentials')}>
              {t('providers.credentialModal.myCredentials')}
            </Button>
          }
          style={{ marginTop: 8, marginBottom: 12 }}
        />
        <Typography.Paragraph type="secondary" style={{ marginTop: 8 }}>
          {t('providers.credentialModal.intro')}
        </Typography.Paragraph>
        <Form
          form={credForm}
          layout="vertical"
          onFinish={(v) => credMut.mutate(v)}
        >
          <Form.Item label={t('providers.credentialModal.targetLabel')}>
            <Select
              value={credID}
              onChange={pickCredentialTarget}
              options={externalItems.map((i) => ({
                value: i.id,
                label: t('providers.credentialModal.targetOption', {
                  category: i.categoryLabel,
                  provider: i.provider,
                  address: bindingAddress(i.baseUrl, i.target),
                }),
              }))}
            />
          </Form.Item>
          <Form.Item
            name="authType"
            label={t('providers.auth.typeLabel')}
            rules={[{ required: true, message: t('providers.auth.typeRequired') }]}
          >
            <Select options={AUTH_TYPE_OPTIONS.map((o) => ({ value: o.value, label: t(o.labelKey) }))} />
          </Form.Item>
          <Form.Item noStyle shouldUpdate>
            {({ getFieldValue }) =>
              getFieldValue('authType') === 'basic' ? (
                <Form.Item
                  name="authUsername"
                  label={t('providers.auth.usernameLabel')}
                  rules={[{ required: true, message: t('providers.auth.usernameRequired') }]}
                >
                  <Input autoComplete="off" />
                </Form.Item>
              ) : null
            }
          </Form.Item>
          <Form.Item name="authSecret" label={t('providers.credentialModal.secretLabel')} extra={t('providers.credentialModal.secretExtra')}>
            <Input.Password placeholder="••••••" autoComplete="new-password" />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}
