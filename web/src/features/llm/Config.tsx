// 大语言模型配置（admin）：BYOK 方式接入 OpenAI 兼容的模型服务，供将来的
// 自动化能力（规格草稿、材料摘要、评审预检）使用。本页只保存配置，不触发任何调用。
// API Key 经后端 AES-GCM 加密落库（密钥 CHALKLINE_SECRET_KEY），本页只显示
// 「已配置 / 未配置」，永不回显明文；字段留空 = 沿用环境变量默认值（只读展示）。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  App,
  Alert,
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Popconfirm,
  Select,
  Slider,
  Space,
  Switch,
  Tag,
  Typography,
} from 'antd'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { apiGet, apiPatch, apiPost } from '../../shared/api'
import { fmtTime } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { LLMConfigUpdate, LLMConfigView } from '../../shared/types'

interface HeaderPair {
  name: string
  value: string
}

interface LlmForm {
  enabled: boolean
  provider: string
  baseUrl: string
  model: string
  temperature: number
  maxTokens: number
  timeoutSeconds: number
  tlsSkipVerify: boolean
  apiKey?: string
  /** 自定义请求头（键值对编辑，保存时序列化为 JSON 对象文本）。 */
  headers?: HeaderPair[]
}

/** JSON 对象文本 → 键值对（非法 JSON 返回空，交由后端校验报错）。 */
function parseHeaders(json: string): HeaderPair[] {
  try {
    const obj: unknown = JSON.parse(json)
    if (!obj || typeof obj !== 'object' || Array.isArray(obj)) return []
    return Object.entries(obj as Record<string, unknown>).map(([name, value]) => ({
      name,
      value: String(value ?? ''),
    }))
  } catch {
    return []
  }
}

/** 键值对 → JSON 对象文本（忽略空名称行）。 */
function stringifyHeaders(pairs: HeaderPair[]): string {
  const obj: Record<string, string> = {}
  for (const p of pairs) {
    const name = (p.name ?? '').trim()
    if (name) obj[name] = p.value ?? ''
  }
  return JSON.stringify(obj)
}

export default function LlmConfig() {
  const { t } = useTranslation('config')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [form] = Form.useForm<LlmForm>()

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['llm-config'],
    queryFn: () => apiGet<LLMConfigView>('/integration/llm'),
  })

  useEffect(() => {
    if (data) {
      form.setFieldsValue({
        enabled: data.enabled,
        provider: data.provider || 'openai',
        baseUrl: data.baseUrl,
        model: data.model,
        temperature: data.temperature,
        maxTokens: data.maxTokens,
        timeoutSeconds: data.timeoutSeconds,
        tlsSkipVerify: data.tlsSkipVerify,
        apiKey: '',
        headers: parseHeaders(data.headersJson),
      })
    }
  }, [data, form])

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['llm-config'] })

  const saveMut = useMutation({
    mutationFn: (v: LlmForm) => {
      const body: LLMConfigUpdate = {
        enabled: v.enabled,
        provider: v.provider,
        baseUrl: v.baseUrl.trim(),
        model: v.model.trim(),
        temperature: v.temperature,
        maxTokens: v.maxTokens ?? 0,
        timeoutSeconds: v.timeoutSeconds,
        tlsSkipVerify: v.tlsSkipVerify,
      }
      if (v.apiKey && v.apiKey.trim() !== '') body.apiKey = v.apiKey
      // 空数组 = 显式清空（'{}'）；有内容 = 序列化为 JSON 对象文本。
      body.headersJson = stringifyHeaders(v.headers ?? [])
      return apiPatch<LLMConfigView>('/integration/llm', body)
    },
    onSuccess: () => {
      message.success(t('llm.saved'))
      form.setFieldValue('apiKey', '')
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const clearKeyMut = useMutation({
    mutationFn: () => apiPatch<LLMConfigView>('/integration/llm', { apiKey: '' }),
    onSuccess: () => {
      message.success(t('llm.clearedKey'))
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const testMut = useMutation({
    mutationFn: () => apiPost<{ ok: boolean }>('/integration/llm/test', {}),
    onSuccess: () => message.success(t('llm.testOk')),
    onError: (err: Error) => message.error(err.message),
  })

  const providerOptions = [
    { value: 'openai', label: 'OpenAI' },
    { value: 'azure', label: 'Azure OpenAI' },
    { value: 'ollama', label: t('llm.provider.ollama') },
    { value: 'custom', label: t('llm.provider.custom') },
  ]

  return (
    <Card title={t('llm.title')} extra={<Typography.Text type="secondary">{t('llm.subtitle')}</Typography.Text>}>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16, maxWidth: 560 }}
        message={t('llm.alertMessage')}
        description={t('llm.alertDescription')}
      />
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Form<LlmForm>
          form={form}
          layout="vertical"
          onFinish={(v) => saveMut.mutate(v)}
          disabled={isPending || saveMut.isPending}
          style={{ maxWidth: 560 }}
        >
          <Form.Item
            name="enabled"
            label={t('llm.form.enabled')}
            valuePropName="checked"
            extra={t('llm.form.enabledExtra')}
          >
            <Switch />
          </Form.Item>
          <Form.Item
            name="provider"
            label={t('llm.form.provider')}
            extra={data?.envProvider ? t('llm.form.providerEnv', { value: data.envProvider }) : undefined}
          >
            <Select options={providerOptions} style={{ width: 260 }} />
          </Form.Item>
          <Form.Item
            name="baseUrl"
            label={t('llm.form.baseUrl')}
            extra={
              data?.envBaseUrl
                ? t('llm.form.envDefault', { value: data.envBaseUrl })
                : t('llm.form.baseUrlExtra')
            }
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  if (!/^https?:\/\//i.test(s)) {
                    return Promise.reject(new Error(t('llm.form.baseUrlProtocolInvalid')))
                  }
                  if (s.includes('@')) {
                    return Promise.reject(new Error(t('llm.form.baseUrlCredsInvalid')))
                  }
                  return Promise.resolve()
                },
              },
            ]}
          >
            <Input placeholder="https://api.openai.com/v1" />
          </Form.Item>
          <Form.Item
            name="model"
            label={t('llm.form.model')}
            extra={data?.envModel ? t('llm.form.envDefault', { value: data.envModel }) : t('llm.form.modelExtra')}
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (s && /\s/.test(s)) {
                    return Promise.reject(new Error(t('llm.form.modelWhitespaceInvalid')))
                  }
                  return Promise.resolve()
                },
              },
            ]}
          >
            <Input placeholder="gpt-4o-mini" />
          </Form.Item>
          <Form.Item
            name="apiKey"
            label={t('llm.form.apiKey')}
            extra={
              <Space size={8} wrap>
                {data?.apiKeyConfigured ? (
                  <Tag color="green">{t('configured')}</Tag>
                ) : (
                  <Tag color="orange">{t('notConfigured')}</Tag>
                )}
                <Popconfirm
                  title={t('llm.clearKeyConfirm')}
                  description={t('llm.clearKeyDesc')}
                  onConfirm={() => clearKeyMut.mutate()}
                >
                  <Button size="small" danger loading={clearKeyMut.isPending}>
                    {t('llm.clearKeyButton')}
                  </Button>
                </Popconfirm>
              </Space>
            }
          >
            <Input.Password placeholder={t('llm.form.apiKeyPlaceholder')} autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            label={t('llm.form.headers')}
            extra={
              <Space direction="vertical" size={2}>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {t('llm.form.headersExtra')}
                </Typography.Text>
                {data?.envHeadersJson && (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {t('llm.form.headersEnv', { value: data.envHeadersJson })}
                  </Typography.Text>
                )}
              </Space>
            }
          >
            <Form.List name="headers">
              {(fields, { add, remove }) => (
                <Space direction="vertical" size={6} style={{ width: '100%' }}>
                  {fields.map((field) => (
                    <Space key={field.key} size={6} align="baseline" wrap>
                      <Form.Item {...field} name={[field.name, 'name']} style={{ marginBottom: 0 }}>
                        <Input placeholder="X-Org-Id" style={{ width: 180 }} />
                      </Form.Item>
                      <Form.Item {...field} name={[field.name, 'value']} style={{ marginBottom: 0 }}>
                        <Input placeholder="acme" style={{ width: 220 }} />
                      </Form.Item>
                      <Button type="text" danger size="small" onClick={() => remove(field.name)}>
                        {t('common:action.remove')}
                      </Button>
                    </Space>
                  ))}
                  <Button type="dashed" size="small" onClick={() => add({ name: '', value: '' })}>
                    {t('llm.form.addHeader')}
                  </Button>
                </Space>
              )}
            </Form.List>
          </Form.Item>
          <Form.Item name="temperature" label={t('llm.form.temperature')} extra={t('llm.form.temperatureExtra')}>
            <Slider min={0} max={2} step={0.1} style={{ maxWidth: 320 }} />
          </Form.Item>
          <Form.Item name="maxTokens" label={t('llm.form.maxTokens')} extra={t('llm.form.maxTokensExtra')}>
            <InputNumber min={0} max={200000} style={{ width: 200 }} />
          </Form.Item>
          <Form.Item
            name="timeoutSeconds"
            label={t('llm.form.timeoutSeconds')}
            extra={t('llm.form.timeoutSecondsExtra')}
          >
            <InputNumber min={0} max={600} style={{ width: 200 }} />
          </Form.Item>
          <Form.Item
            name="tlsSkipVerify"
            label={t('llm.form.tlsSkipVerify')}
            valuePropName="checked"
            extra={
              data?.envTlsSkipVerify ? t('llm.form.tlsSkipVerifyExtraEnv') : t('llm.form.tlsSkipVerifyExtra')
            }
          >
            <Switch />
          </Form.Item>

          <Form.Item style={{ marginBottom: 0 }}>
            <Space>
              <Button type="primary" htmlType="submit" loading={saveMut.isPending}>
                {t('action.saveConfig')}
              </Button>
              <Popconfirm
                title={t('llm.testConfirm')}
                description={t('llm.testConfirmDesc')}
                onConfirm={() => testMut.mutate()}
                disabled={!data?.enabled}
              >
                <Button loading={testMut.isPending} disabled={!data?.enabled}>
                  {t('llm.testButton')}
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
