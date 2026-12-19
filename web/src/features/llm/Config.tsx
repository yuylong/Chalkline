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

const providerOptions = [
  { value: 'openai', label: 'OpenAI' },
  { value: 'azure', label: 'Azure OpenAI' },
  { value: 'ollama', label: 'Ollama（本地，可无 Key）' },
  { value: 'custom', label: '自建 / 其他（OpenAI 兼容）' },
]

export default function LlmConfig() {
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
      message.success('大模型配置已保存（下次调用即生效）')
      form.setFieldValue('apiKey', '')
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const clearKeyMut = useMutation({
    mutationFn: () => apiPatch<LLMConfigView>('/integration/llm', { apiKey: '' }),
    onSuccess: () => {
      message.success('已清除保存的 API Key（回退环境变量 CHALKLINE_LLM_API_KEY）')
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const testMut = useMutation({
    mutationFn: () => apiPost<{ ok: boolean }>('/integration/llm/test', {}),
    onSuccess: () => message.success('连通性测试通过：地址、Key 与模型名均可用'),
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Card
      title="大语言模型配置（BYOK）"
      extra={
        <Typography.Text type="secondary">
          OpenAI 兼容协议；API Key 加密落库（CHALKLINE_SECRET_KEY），永不回显
        </Typography.Text>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16, maxWidth: 560 }}
        message="仅保存配置，暂不触发任何模型调用"
        description="此配置供将来的自动化能力（规格草稿、材料摘要、评审预检等）使用；当前可用「测试连接」验证连通性。"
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
            label="启用大模型能力"
            valuePropName="checked"
            extra="停用后自动化能力将跳过所有模型调用"
          >
            <Switch />
          </Form.Item>
          <Form.Item
            name="provider"
            label="服务类型"
            extra={data?.envProvider ? `环境变量默认值：${data.envProvider}` : undefined}
          >
            <Select options={providerOptions} style={{ width: 260 }} />
          </Form.Item>
          <Form.Item
            name="baseUrl"
            label="API 根地址"
            extra={
              data?.envBaseUrl
                ? `留空沿用环境变量默认值：${data.envBaseUrl}`
                : '需含协议与版本前缀，如 https://api.openai.com/v1'
            }
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (!s) return Promise.resolve()
                  if (!/^https?:\/\//i.test(s)) {
                    return Promise.reject(new Error('必须以 http:// 或 https:// 开头'))
                  }
                  if (s.includes('@')) {
                    return Promise.reject(new Error('地址不得内嵌凭据，Key 请填在下方'))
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
            label="模型名"
            extra={data?.envModel ? `留空沿用环境变量默认值：${data.envModel}` : '如 gpt-4o-mini / qwen2.5:7b'}
            rules={[
              {
                validator: (_, v: string) => {
                  const s = (v ?? '').trim()
                  if (s && /\s/.test(s)) {
                    return Promise.reject(new Error('模型名不应包含空白字符'))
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
            label="API Key"
            extra={
              <Space size={8} wrap>
                {data?.apiKeyConfigured ? (
                  <Tag color="green">已配置</Tag>
                ) : (
                  <Tag color="orange">未配置</Tag>
                )}
                <Popconfirm
                  title="确认清除已保存的 API Key？"
                  description="清除后回退环境变量 CHALKLINE_LLM_API_KEY"
                  onConfirm={() => clearKeyMut.mutate()}
                >
                  <Button size="small" danger loading={clearKeyMut.isPending}>
                    清除已存 Key
                  </Button>
                </Popconfirm>
              </Space>
            }
          >
            <Input.Password placeholder="留空 = 不修改已保存的 API Key" autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            label="自定义请求头"
            extra={
              <Space direction="vertical" size={2}>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  部分网关（如 OpenCode 类服务）需要额外头字段。按非机密值明文保存、可回显编辑；
                  机密请填在上方 API Key（Bearer）。不可覆盖 Authorization / Content-Type / User-Agent / Host。
                </Typography.Text>
                {data?.envHeadersJson && (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    环境变量默认值：{data.envHeadersJson}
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
                        移除
                      </Button>
                    </Space>
                  ))}
                  <Button type="dashed" size="small" onClick={() => add({ name: '', value: '' })}>
                    + 添加请求头
                  </Button>
                </Space>
              )}
            </Form.List>
          </Form.Item>
          <Form.Item
            name="temperature"
            label="采样温度"
            extra="越低越稳定；建议 0–0.5 用于规格与摘要类任务"
          >
            <Slider min={0} max={2} step={0.1} style={{ maxWidth: 320 }} />
          </Form.Item>
          <Form.Item name="maxTokens" label="单次回复上限（tokens）" extra="0 = 由服务端 / 模型默认">
            <InputNumber min={0} max={200000} style={{ width: 200 }} />
          </Form.Item>
          <Form.Item name="timeoutSeconds" label="单次调用超时（秒）" extra="0 = 默认 60s；上限 600s">
            <InputNumber min={0} max={600} style={{ width: 200 }} />
          </Form.Item>
          <Form.Item
            name="tlsSkipVerify"
            label="跳过证书校验"
            valuePropName="checked"
            extra={
              data?.envTlsSkipVerify
                ? '仅内网自签证书场景开启；公网模型服务必须关闭。环境变量默认值：已开启（CHALKLINE_LLM_TLS_SKIP_VERIFY）'
                : '仅内网自签证书场景开启；公网模型服务必须关闭（默认关闭）'
            }
          >
            <Switch />
          </Form.Item>

          <Form.Item style={{ marginBottom: 0 }}>
            <Space>
              <Button type="primary" htmlType="submit" loading={saveMut.isPending}>
                保存配置
              </Button>
              <Popconfirm
                title="测试连通性？"
                description="将用当前生效配置发起一次极短的模型调用"
                onConfirm={() => testMut.mutate()}
                disabled={!data?.enabled}
              >
                <Button loading={testMut.isPending} disabled={!data?.enabled}>
                  测试连接
                </Button>
              </Popconfirm>
              {data?.updatedAt && (
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  最近更新：{fmtTime(data.updatedAt)}
                </Typography.Text>
              )}
            </Space>
          </Form.Item>
        </Form>
      )}
    </Card>
  )
}
