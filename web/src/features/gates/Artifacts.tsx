// 门禁材料：按步骤组织的成果物浏览器 + 提交表单。被任务详情、迭代详情
// 与审批队列复用。材料是「引用」不是内容：inline 显示文本，其余渲染为可
// 点击链接，外部系统不可达时不阻断评审（console.md 降级要求）。
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  App,
  Button,
  Card,
  Descriptions,
  Empty,
  Form,
  Input,
  Modal,
  Select,
  Space,
  Tag,
  Timeline,
  Typography,
} from 'antd'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { apiDelete, apiGet, apiPost, apiPut } from '../../shared/api'
import { DocumentPreview } from '../../shared/DocumentField'
import {
  artifactDraftEditorPath,
  documentViewerPath,
  navigateEditorWindow,
  openBlankEditorWindow,
  type DocumentViewContext,
} from '../../shared/documents'
import { useEditorEvents } from '../../shared/editorChannel'
import { Markdown, MarkdownInlineSummary } from '../../shared/markdown'
import {
  ARTIFACT_KINDS,
  ARTIFACT_PROVIDERS,
  MULTI_ARTIFACT_KINDS,
  artifactKindLabel,
  fmtTime,
  memberNameMap,
  memberNameOf,
  metaLabel,
  nodeStatusMeta,
} from '../../shared/status'
import { ApiErrorBanner, PageLoading } from '../../shared/ui'
import type {
  ApprovalRecord,
  ArtifactDraft,
  ArtifactKindView,
  ArtifactRef,
  InstanceView,
  IterationDetail,
  IterationProvidersView,
  ListEnvelope,
  MemberView,
  NodeOpResult,
  NodeStateView,
  TaskDetail,
} from '../../shared/types'

/** 当前用户在目标产品内的身份，用于判定材料修改入口（后端同样强制校验）。 */
export interface ArtifactEditorIdentity {
  userId: string
  isAdmin: boolean
  productRole: string
}

/** 材料修改权限：作者本人、产品 owner、admin（与后端 canModifyArtifact 对齐）。 */
export function canEditArtifactAs(a: ArtifactRef, me: ArtifactEditorIdentity): boolean {
  return (!!me.userId && a.submittedBy === me.userId) || me.isAdmin || me.productRole === 'owner'
}

/** 节点是否允许修改既有材料：未通过审批且尚无审批记录（与后端一致）。 */
export function canEditNodeArtifacts(
  nodeStatus: string,
  approvals: ApprovalRecord[] | undefined,
  nodeId: string,
): boolean {
  if (nodeStatus === 'passed') return false
  return !(approvals ?? []).some((a) => a.nodeId === nodeId)
}

/** 从注册表加载材料类型（含自定义类型）；失败时退回内置常量，保证表单可用。 */
export function useArtifactKindOptions(): {
  options: { value: string; label: string }[]
  multi: Set<string>
  labelOf: (key: string) => string
} {
  const { t } = useTranslation('gates')
  const { data } = useQuery({
    queryKey: ['artifact-kinds'],
    queryFn: () => apiGet<ListEnvelope<ArtifactKindView>>('/artifact-kinds'),
    staleTime: 5 * 60 * 1000,
  })
  return useMemo(() => {
    const items = data?.items ?? []
    if (items.length === 0) {
      return {
        options: ARTIFACT_KINDS.map((k) => ({
          value: k.value,
          label: artifactKindLabel(t, k.value),
        })),
        multi: MULTI_ARTIFACT_KINDS,
        labelOf: (key: string) => artifactKindLabel(t, key),
      }
    }
    return {
      options: items.map((k) => {
        const base = artifactKindLabel(t, k.key, k.label)
        return {
          value: k.key,
          label: k.multi ? base + ' ' + k.key + t('artifacts.multiSuffix') : base + ' ' + k.key,
        }
      }),
      multi: new Set(items.filter((k) => k.multi).map((k) => k.key)),
      labelOf: (key: string) => artifactKindLabel(t, key, items.find((k) => k.key === key)?.label),
    }
  }, [data, t])
}

// ---- 成果物浏览器（按步骤组织）----

interface ArtifactDetail {
  artifact: ArtifactRef
  nodeName?: string
}

/** 单条成果物详情弹窗：元数据 + inline 全文 / 外链 + 提交时点快照。 */
function ArtifactDetailModal({
  detail,
  memberNames,
  documentContext,
  onClose,
}: {
  detail: ArtifactDetail | null
  memberNames?: Record<string, string>
  documentContext?: DocumentViewContext
  onClose: () => void
}) {
  const a = detail?.artifact
  const { labelOf } = useArtifactKindOptions()
  const { t } = useTranslation('gates')
  const fullscreenHref =
    a?.id && documentContext
      ? documentViewerPath(documentContext.scope, documentContext.workItemId, a.id)
      : undefined
  return (
    <Modal
      open={a !== undefined && a !== null}
      title={a ? t('artifacts.detailTitle', { node: detail?.nodeName ?? a.nodeId }) : ''}
      onCancel={onClose}
      footer={
        fullscreenHref ? (
          <Button
            href={fullscreenHref}
            target="_blank"
            rel="noreferrer"
            title={t('artifacts.openInNewTab')}
          >
            {t('artifacts.fullscreen')}
          </Button>
        ) : null
      }
      width={680}
    >
      {a && (
        <Space direction="vertical" size={12} style={{ width: '100%' }}>
          <Descriptions
            size="small"
            column={{ xs: 1, sm: 1, md: 2 }}
            items={[
              {
                key: 'kind',
                label: t('artifacts.fieldKind'),
                children: (
                  <Space size={4}>
                    <Tag color="orange">{labelOf(a.kind)}</Tag>
                  </Space>
                ),
              },
              { key: 'provider', label: t('artifacts.fieldProvider'), children: <Tag>{a.provider}</Tag> },
              ...(a.title ? [{ key: 'title', label: t('artifacts.fieldTitle'), children: a.title }] : []),
              ...(a.externalId
                ? [{ key: 'externalId', label: t('artifacts.fieldExternalId'), children: a.externalId }]
                : []),
              { key: 'node', label: t('artifacts.fieldNode'), children: detail?.nodeName ?? a.nodeId },
              {
                key: 'submittedBy',
                label: t('artifacts.fieldSubmittedBy'),
                children: a.submittedBy ? memberNameOf(memberNames ?? {}, a.submittedBy) : '—',
              },
            ]}
          />
          {a.summary && (
            <div>
              <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                {t('artifacts.summary')}
              </Typography.Text>
              <Typography.Paragraph style={{ marginBottom: 0, whiteSpace: 'pre-wrap' }}>
                {a.summary}
              </Typography.Paragraph>
            </div>
          )}
          {a.url && (
            <a href={a.url} target="_blank" rel="noreferrer">
              {a.url}
            </a>
          )}
          {a.content && (
            <div>
              <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                {t('artifacts.content')}
              </Typography.Text>
              <div style={{ border: '1px solid #f0f0f0', borderRadius: 6, padding: '8px 12px' }}>
                <Markdown text={a.content} />
              </div>
              <Button
                size="small"
                type="text"
                style={{ marginTop: 4 }}
                onClick={() => navigator.clipboard?.writeText(a.content ?? '')}
              >
                {t('artifacts.copyContent')}
              </Button>
            </div>
          )}
          {a.snapshot && (
            <div>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {t('artifacts.snapshot')}
              </Typography.Text>
              <pre
                style={{
                  margin: '4px 0 0',
                  padding: 8,
                  background: '#fafafa',
                  borderRadius: 4,
                  fontSize: 12,
                  maxHeight: 240,
                  overflow: 'auto',
                }}
              >
                {JSON.stringify(a.snapshot, null, 2)}
              </pre>
            </div>
          )}
        </Space>
      )}
    </Modal>
  )
}

export interface ArtifactBrowserProps {
  artifacts?: ArtifactRef[]
  /** 实例节点（提供步骤名称与模板顺序）。 */
  nodes?: NodeStateView[]
  /** 审批场景：待审步骤排最前并高亮。 */
  focusNodeId?: string
  /** userId → 显示名（可选）。 */
  memberNames?: Record<string, string>
  /** 当前轮次的评审记录：传入后在各阶段分组内展示本阶段评审记录；无记录（含无门禁）的阶段不显示。 */
  approvals?: ApprovalRecord[]
  /** 来源工作项：传入后每条成果物提供「全屏」入口（新标签独立页面）。 */
  documentContext?: DocumentViewContext
  /** 当前材料是否可编辑（节点未审批且操作者是作者/产品 owner/admin）。 */
  canEdit?: (artifact: ArtifactRef) => boolean
  /** 传入后对可编辑材料显示「编辑」入口。 */
  onEdit?: (artifact: ArtifactRef) => void
}

/** 成果物浏览器：按工作流步骤分组，逐条点开查看；各阶段内附本阶段评审记录。 */
export function ArtifactBrowser({
  artifacts,
  nodes,
  focusNodeId,
  memberNames,
  approvals,
  documentContext,
  canEdit,
  onEdit,
}: ArtifactBrowserProps) {
  const [detail, setDetail] = useState<ArtifactDetail | null>(null)
  const { labelOf } = useArtifactKindOptions()
  const { t } = useTranslation('gates')

  if ((artifacts ?? []).length === 0 && (approvals ?? []).length === 0) {
    return (
      <Empty
        image={Empty.PRESENTED_IMAGE_SIMPLE}
        description={t('artifacts.empty')}
      />
    )
  }

  const names = new Map<string, string>()
  const order = new Map<string, number>()
  for (const [i, n] of (nodes ?? []).entries()) {
    names.set(n.id, n.name)
    order.set(n.id, i)
  }
  const groups = new Map<string, ArtifactRef[]>()
  for (const a of artifacts ?? []) {
    const list = groups.get(a.nodeId) ?? []
    list.push(a)
    groups.set(a.nodeId, list)
  }
  const approvalGroups = new Map<string, ApprovalRecord[]>()
  for (const a of approvals ?? []) {
    const list = approvalGroups.get(a.nodeId) ?? []
    list.push(a)
    approvalGroups.set(a.nodeId, list)
  }
  const nodeIds = [...new Set([...groups.keys(), ...approvalGroups.keys()])].sort((x, y) => {
    if (focusNodeId) {
      if (x === focusNodeId) return -1
      if (y === focusNodeId) return 1
    }
    return (order.get(x) ?? Number.MAX_SAFE_INTEGER) - (order.get(y) ?? Number.MAX_SAFE_INTEGER)
  })

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
      {nodeIds.map((nodeId) => {
        const node = (nodes ?? []).find((n) => n.id === nodeId)
        const meta = node ? nodeStatusMeta[node.status] : undefined
        const focused = nodeId === focusNodeId
        const nodeArtifacts = groups.get(nodeId) ?? []
        const nodeApprovals = approvalGroups.get(nodeId) ?? []
        return (
          <Card
            key={nodeId}
            size="small"
            title={
              <Space size={6}>
                <span>{names.get(nodeId) ?? nodeId}</span>
                {meta && <Tag color={meta.color}>{metaLabel(t, nodeStatusMeta, node?.status)}</Tag>}
                {focused && <Tag color="red">{t('artifacts.awaitingReview')}</Tag>}
              </Space>
            }
          >
            <Space direction="vertical" size={8} style={{ width: '100%' }}>
              {nodeArtifacts.length > 0 && (
                <Space direction="vertical" size={6} style={{ width: '100%' }}>
                  {nodeArtifacts.map((a, i) => (
                    <div
                      key={a.id ?? `${a.kind}-${i}`}
                      style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}
                    >
                      <Space wrap size={[8, 4]}>
                        <Tag color="orange">{labelOf(a.kind)}</Tag>
                        <Tag>{a.provider}</Tag>
                        {a.title || a.url || a.externalId ? (
                          <Typography.Text ellipsis style={{ maxWidth: 360 }}>
                            {a.title || a.url || a.externalId}
                          </Typography.Text>
                        ) : a.content ? (
                          <MarkdownInlineSummary text={a.content} />
                        ) : (
                          <Typography.Text type="secondary">—</Typography.Text>
                        )}
                        {a.submittedBy && (
                          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                            {memberNameOf(memberNames ?? {}, a.submittedBy)}
                          </Typography.Text>
                        )}
                      </Space>
                      <Space size={0}>
                        {onEdit && a.id && (!canEdit || canEdit(a)) && (
                          <Button size="small" type="link" onClick={() => onEdit(a)}>
                            {t('common:action.edit')}
                          </Button>
                        )}
                        <Button
                          size="small"
                          type="link"
                          onClick={() => setDetail({ artifact: a, nodeName: names.get(nodeId) })}
                        >
                          {t('artifacts.view')}
                        </Button>
                        {a.id && documentContext && (
                          <Button
                            size="small"
                            type="link"
                            href={documentViewerPath(documentContext.scope, documentContext.workItemId, a.id)}
                            target="_blank"
                            rel="noreferrer"
                            title={t('artifacts.fullscreenHint')}
                          >
                            {t('artifacts.fullscreenShort')}
                          </Button>
                        )}
                      </Space>
                    </div>
                  ))}
                </Space>
              )}
              {nodeApprovals.length > 0 && (
                <div
                  style={{
                    borderTop: nodeArtifacts.length > 0 ? '1px dashed #f0f0f0' : undefined,
                    paddingTop: nodeArtifacts.length > 0 ? 8 : 0,
                  }}
                >
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {t('artifacts.stageReviews')}
                  </Typography.Text>
                  <Timeline
                    style={{ marginTop: 8 }}
                    items={nodeApprovals.map((a, i) => ({
                      key: `${a.reviewerId}-${i}`,
                      color: a.decision === 'approve' ? 'green' : 'red',
                      children: (
                        <div>
                          <Space wrap size={6}>
                            <Typography.Text strong>{memberNameOf(memberNames ?? {}, a.reviewerId)}</Typography.Text>
                            <Tag color={a.decision === 'approve' ? 'green' : 'red'}>
                              {a.decision === 'approve' ? t('approval.approve') : t('approval.reject')}
                            </Tag>
                            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                              {fmtTime(a.createdAt)}
                            </Typography.Text>
                          </Space>
                          {a.comment && <div style={{ whiteSpace: 'pre-wrap' }}>{a.comment}</div>}
                        </div>
                      ),
                    }))}
                  />
                </div>
              )}
            </Space>
          </Card>
        )
      })}
      <ArtifactDetailModal
        detail={detail}
        memberNames={memberNames}
        documentContext={documentContext}
        onClose={() => setDetail(null)}
      />
    </div>
  )
}

/** 审批队列入口：按工作项拉取实例视图，弹窗内按步骤浏览成果物。 */
export function WorkItemArtifactsModal({
  workItemType,
  workItemId,
  focusNodeId,
  open,
  onClose,
}: {
  workItemType: string // task | iteration
  workItemId: string
  focusNodeId?: string
  open: boolean
  onClose: () => void
}) {
  const isTask = workItemType === 'task'
  const { t } = useTranslation('gates')
  // 与详情页共用缓存键：SSE 事件失效与既有缓存直接复用。
  const { data, isPending, isError, error } = useQuery({
    queryKey: [isTask ? 'task-workflow' : 'iteration-workflow', workItemId],
    queryFn: () =>
      apiGet<InstanceView>(`${isTask ? '/tasks' : '/iterations'}/${workItemId}/workflow`),
    enabled: open,
  })
  // 提交人展示需要成员名：先取工作项拿 productId，再取产品成员（评审人必为产品成员）。
  const { data: item } = useQuery({
    queryKey: [isTask ? 'task' : 'iteration', workItemId],
    queryFn: (): Promise<TaskDetail | IterationDetail> =>
      isTask
        ? apiGet<TaskDetail>(`/tasks/${workItemId}`)
        : apiGet<IterationDetail>(`/iterations/${workItemId}`),
    enabled: open,
  })
  const productId = item?.productId ?? ''
  const { data: members } = useQuery({
    queryKey: ['members', productId],
    queryFn: () => apiGet<ListEnvelope<MemberView>>(`/products/${productId}/members`),
    enabled: open && productId !== '',
  })
  const memberNames = memberNameMap(members?.items ?? [])
  return (
    <Modal
      open={open}
      onCancel={onClose}
      footer={null}
      width={720}
      title={t('artifacts.modalTitle')}
    >
      {isPending ? (
        <PageLoading tip={t('artifacts.loading')} />
      ) : isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <ArtifactBrowser
          artifacts={data?.artifacts}
          nodes={data?.nodes}
          focusNodeId={focusNodeId}
          memberNames={memberNames}
          documentContext={{ scope: isTask ? 'task' : 'iteration', workItemId }}
        />
      )}
    </Modal>
  )
}

// ---- 提交 ----

/** 摘要字数上限（与后端 app.ArtifactSummaryMaxRunes 对齐）。 */
const ARTIFACT_SUMMARY_MAX = 300

interface ArtifactFormValues {
  kind: string
  provider: string
  title?: string
  summary?: string
  url?: string
  content?: string
}

interface SubmitValues {
  artifacts: ArtifactFormValues[]
  note?: string
}

interface SubmitFormProps {
  scope: 'task' | 'iteration'
  workItemId: string
  nodeId: string
  nodeTitle: string
  /** submit：随节点提交（含说明与材料）；attach：补挂材料；edit：修改一份已有材料。 */
  mode: 'submit' | 'attach' | 'edit'
  /** 该工作项当前生效的材料：用于提示「提交会替换谁的材料」（同类型仅一份）。 */
  artifacts?: ArtifactRef[]
  /** edit 模式：被修改的材料（原值回填，类型不可改）。 */
  editing?: ArtifactRef
  /** userId → 显示名（替换提示里指出原提交人）。 */
  memberNames?: Record<string, string>
  onDone?: () => void
}

/** AI 摘要所需的上下文（传给材料字段，用于调 /ai/summary 生成摘要）。 */
interface AiSummaryContext {
  scope: 'task' | 'iteration'
  workItemId: string
  nodeId: string
}

/** inline 材料正文的表单字段：只读 Markdown 预览 + 打开独立编辑窗口。 */
function InlineContentField({
  value,
  onEdit,
}: {
  value?: string
  onChange?: (value: string) => void
  onEdit: () => void
}) {
  const { t } = useTranslation('gates')
  return (
    <div>
      <DocumentPreview value={value} placeholder={t('artifacts.contentPlaceholder')} />
      <Button size="small" style={{ marginTop: 6 }} onClick={onEdit}>
        {(value ?? '').trim() ? t('artifacts.editContentInWindow') : t('artifacts.writeContentInWindow')}
      </Button>
    </div>
  )
}

function ArtifactFields({
  prefix,
  bindingHint,
  ai,
  lockKind,
}: {
  prefix?: number[]
  bindingHint?: string
  /** 传入后摘要字段旁显示「AI 生成」按钮（需平台已配置大模型）。 */
  ai?: AiSummaryContext
  /** 修改模式：材料类型不可改。 */
  lockKind?: boolean
}) {
  const form = Form.useFormInstance()
  const { message } = App.useApp()
  const { t } = useTranslation('gates')
  const [generating, setGenerating] = useState(false)
  const { options: kindOptions, multi: multiKinds } = useArtifactKindOptions()
  const kindName = prefix === undefined ? 'kind' : ['artifacts', ...prefix, 'kind']
  const providerName = prefix === undefined ? 'provider' : ['artifacts', ...prefix, 'provider']
  const kind = Form.useWatch(kindName, form) as string | undefined
  const providerValue = Form.useWatch(providerName, form) as string | undefined

  /** 打开新建 inline 材料的草稿编辑窗口：先选好类型与来源，当前表单内容先落草稿再编辑。 */
  const openDraftEditor = async () => {
    if (!ai) {
      message.warning(t('artifacts.noEditorWarning'))
      return
    }
    if (!kind || !providerValue) {
      message.warning(t('artifacts.selectKindProviderFirst'))
      return
    }
    const raw = (prefix === undefined
      ? form.getFieldsValue()
      : form.getFieldValue(['artifacts', ...prefix])) as ArtifactFormValues | undefined
    const body: DraftBody = {
      kind,
      provider: providerValue,
      title: raw?.title,
      summary: raw?.summary,
      url: raw?.url,
      content: raw?.content,
    }
    const hasAny = [body.title, body.summary, body.url, body.content].some(
      (v) => (v ?? '').trim() !== '',
    )
    // 先同步开空白窗口占位（保持用户手势，避免异步保存后被拦截），再暂存草稿并跳转。
    const win = openBlankEditorWindow()
    if (!win) {
      message.warning(t('artifacts.popupBlocked'))
      return
    }
    try {
      if (hasAny) {
        await apiPut<ArtifactDraft>(draftPath(ai.scope, ai.workItemId), {
          nodeId: ai.nodeId,
          artifact: body,
        })
      }
      if (!navigateEditorWindow(win, artifactDraftEditorPath(ai.scope, ai.workItemId, ai.nodeId, kind))) {
        message.warning(t('artifacts.cannotOpenEditor'))
      }
    } catch (err) {
      win.close()
      if (err instanceof Error) message.error(err.message)
    }
  }

  /** 用当前表单里的正文调平台大模型生成摘要（模型未配置时后端返回 503，消息直接展示）。 */
  const generate = async () => {
    if (!ai) return
    const values: ArtifactFormValues =
      (prefix === undefined ? form.getFieldsValue() : form.getFieldValue(['artifacts', ...prefix])) ?? {}
    if (!(values.content ?? '').trim()) {
      message.warning(t('artifacts.contentRequiredForSummary'))
      return
    }
    setGenerating(true)
    try {
      const res = await apiPost<{ summary: string }>(`/${ai.scope}s/${ai.workItemId}/ai/summary`, {
        nodeId: ai.nodeId,
        kind: values.kind,
        title: values.title,
        content: values.content,
      })
      form.setFieldValue([...(prefix ?? []), 'summary'], res.summary)
      message.success(t('artifacts.summaryGenerated'))
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setGenerating(false)
    }
  }

  return (
    <>
      <Form.Item
        name={[...(prefix ?? []), 'kind']}
        label={t('artifacts.kindLabel')}
        rules={[{ required: true, message: t('artifacts.kindRequired') }]}
        extra={
          kind && multiKinds.has(kind)
            ? t('artifacts.ledgerHint')
            : undefined
        }
      >
        <Select options={kindOptions} placeholder={t('artifacts.kindPlaceholder')} disabled={lockKind} />
      </Form.Item>
      <Form.Item
        name={[...(prefix ?? []), 'provider']}
        label={t('artifacts.providerLabel')}
        initialValue="inline"
        rules={[{ required: true, message: t('artifacts.providerRequired') }]}
        extra={bindingHint}
      >
        <Select options={ARTIFACT_PROVIDERS} />
      </Form.Item>
      <Form.Item name={[...(prefix ?? []), 'title']} label={t('artifacts.titleOptional')}>
        <Input />
      </Form.Item>
      <Form.Item
        name={[...(prefix ?? []), 'summary']}
        label={
          <Space size={8}>
            <span>{t('artifacts.summaryOptional')}</span>
            {ai && (
              <Button size="small" type="link" loading={generating} onClick={generate}>
                {t('artifacts.aiGenerate')}
              </Button>
            )}
          </Space>
        }
        extra={t('artifacts.summaryMax', { max: ARTIFACT_SUMMARY_MAX })}
      >
        <Input.TextArea rows={2} maxLength={ARTIFACT_SUMMARY_MAX} showCount />
      </Form.Item>
      <Form.Item noStyle shouldUpdate={(prev, cur) => prev !== cur}>
        {({ getFieldValue }) => {
          const provider: string | undefined = prefix
            ? getFieldValue(['artifacts', ...(prefix ?? []), 'provider'])
            : getFieldValue('provider')
          if (provider === 'inline') {
            return (
              <Form.Item
                name={[...(prefix ?? []), 'content']}
                label={t('artifacts.contentLabel')}
                rules={[{ required: true, message: t('artifacts.contentRequired') }]}
              >
                <InlineContentField onEdit={() => void openDraftEditor()} />
              </Form.Item>
            )
          }
          return (
            <Form.Item
              name={[...(prefix ?? []), 'url']}
              label={t('artifacts.urlLabel')}
              rules={[
                { required: true, message: t('artifacts.urlRequired') },
                { pattern: /^https?:\/\//, message: t('artifacts.urlPattern') },
              ]}
            >
              <Input placeholder="https://…" />
            </Form.Item>
          )
        }}
      </Form.Item>
    </>
  )
}

// ---- 材料暂存（草稿）----
// 文档可能很长、一次写不完：先「暂存」到服务端，离开页面后回来能接着写。
// 草稿按人私有，只出现在提交表单里（不进成果物列表、不参与门禁判定）；
// 正式提交成功后本人同类型草稿自动清除。

type DraftBody = Omit<ArtifactDraft, 'nodeId' | 'updatedAt'>

/** 草稿端点（任务与迭代同构，仅路径前缀不同）。 */
function draftPath(scope: 'task' | 'iteration', workItemId: string): string {
  return `/${scope}s/${workItemId}/artifact-drafts`
}

function byUpdatedDesc(a: ArtifactDraft, b: ArtifactDraft): number {
  return Date.parse(b.updatedAt) - Date.parse(a.updatedAt)
}

/** 草稿提示条：已暂存的草稿 + 丢弃入口（草稿不进成果物列表，只在这里可见）。 */
function DraftNotice({
  drafts,
  onDiscard,
  discarding,
}: {
  drafts: ArtifactDraft[]
  onDiscard: (kind: string) => void
  discarding: string | null
}) {
  const { labelOf } = useArtifactKindOptions()
  const { t } = useTranslation('gates')
  if (drafts.length === 0) return null
  return (
    <Alert
      type="info"
      showIcon
      style={{ marginBottom: 12 }}
      message={t('artifacts.draftsNotice', { count: drafts.length })}
      description={
        <Space direction="vertical" size={2}>
          {drafts.map((d) => (
            <Space key={d.kind} size={6} wrap>
              <Tag color="blue">{labelOf(d.kind)}</Tag>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {d.title ? `${d.title} · ` : ''}
                {t('artifacts.draftUpdated', { time: fmtTime(d.updatedAt) })}
              </Typography.Text>
              <Button
                size="small"
                type="link"
                danger
                loading={discarding === d.kind}
                onClick={() => onDiscard(d.kind)}
              >
                {t('artifacts.discard')}
              </Button>
            </Space>
          ))}
        </Space>
      }
    />
  )
}

/** 节点已生效材料提示：单份类型会被替换并作废审批；台账型（会议纪要）按条追加。 */
function ExistingArtifactsNotice({
  artifacts,
  memberNames,
}: {
  artifacts: ArtifactRef[]
  memberNames?: Record<string, string>
}) {
  const { labelOf } = useArtifactKindOptions()
  const { t } = useTranslation('gates')
  if (artifacts.length === 0) return null
  return (
    <Alert
      type="warning"
      showIcon
      style={{ marginBottom: 12 }}
      message={t('artifacts.existingTitle')}
      description={
        <>
          <Space direction="vertical" size={2}>
            {artifacts.map((a, i) => (
              <Space key={a.id ?? `${a.kind}-${i}`} size={6} wrap>
                <Tag color="orange">{labelOf(a.kind)}</Tag>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {a.submittedBy
                    ? t('artifacts.submittedBy', { name: memberNameOf(memberNames ?? {}, a.submittedBy) })
                    : '—'}
                  {a.createdAt ? ` · ${fmtTime(a.createdAt)}` : ''}
                </Typography.Text>
              </Space>
            ))}
          </Space>
        </>
      }
    />
  )
}

export function ArtifactSubmitForm({
  scope,
  workItemId,
  nodeId,
  nodeTitle,
  mode,
  artifacts,
  editing,
  memberNames,
  onDone,
}: SubmitFormProps) {
  const { message } = App.useApp()
  const { t } = useTranslation('gates')
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [form] = Form.useForm<SubmitValues | ArtifactFormValues>()
  const [busy, setBusy] = useState(false)
  const [savingDraft, setSavingDraft] = useState<string | null>(null)
  const [discarding, setDiscarding] = useState<string | null>(null)
  // 补挂模式下所选类型：台账型（会议纪要）提交为追加，不是替换。
  const { multi: multiKinds, labelOf } = useArtifactKindOptions()
  const attachKind = Form.useWatch('kind', form) as string | undefined
  const attachMulti = attachKind !== undefined && multiKinds.has(attachKind)

  // 迭代级 provider 绑定：材料来源必须与绑定一致（后端不变量 22），此处只做提示。
  const taskQuery = useQuery({
    queryKey: ['task', workItemId],
    queryFn: () => apiGet<TaskDetail>(`/tasks/${workItemId}`),
    enabled: scope === 'task',
  })
  const iterationId = scope === 'iteration' ? workItemId : (taskQuery.data?.iterationId ?? '')
  const providersQuery = useQuery({
    queryKey: ['iteration-providers', iterationId],
    queryFn: () => apiGet<IterationProvidersView>(`/iterations/${iterationId}/providers`),
    enabled: iterationId !== '',
  })
  const bindingHint = (() => {
    const items = providersQuery.data?.items ?? []
    if (items.length === 0) return undefined
    const parts = items.map((i) => `${i.categoryLabel}=${i.provider}`)
    return t('artifacts.bindingHint', { bindings: parts.join(t('artifacts.listSeparator')) })
  })()

  // 本人草稿：按人私有，服务端只回当前登录人的记录。
  const draftsQuery = useQuery({
    queryKey: ['artifact-drafts', scope, workItemId],
    queryFn: () => apiGet<ListEnvelope<ArtifactDraft>>(draftPath(scope, workItemId)),
  })
  const nodeDrafts = useMemo(
    () => (draftsQuery.data?.items ?? []).filter((d) => d.nodeId === nodeId).sort(byUpdatedDesc),
    [draftsQuery.data, nodeId],
  )
  // 本节点已生效材料（同类型只一份）：多人协作时提示「你会替换谁的材料」。
  const nodeArtifacts = useMemo(
    () => (artifacts ?? []).filter((a) => a.nodeId === nodeId),
    [artifacts, nodeId],
  )

  // 独立编辑窗口保存草稿后回填当前材料表单（按材料类型匹配行）。
  useEditorEvents((ev) => {
    if (ev.type !== 'artifact-draft-saved') return
    if (ev.scope !== scope || ev.workItemId !== workItemId || ev.nodeId !== nodeId) return
    const d = ev.draft
    if (d) {
      if (mode === 'attach') {
        if (form.getFieldValue('kind') === ev.kind) {
          form.setFieldsValue({
            kind: d.kind || ev.kind,
            provider: d.provider || 'inline',
            title: d.title,
            summary: d.summary,
            url: d.url,
            content: d.content,
          } as ArtifactFormValues)
        }
      } else if (mode === 'submit') {
        const list =
          (form.getFieldValue('artifacts') as ArtifactFormValues[] | undefined) ?? []
        const idx = list.findIndex((v) => v?.kind === ev.kind)
        if (idx >= 0) {
          form.setFieldValue(['artifacts', idx, 'kind'], d.kind || ev.kind)
          form.setFieldValue(['artifacts', idx, 'provider'], d.provider || 'inline')
          form.setFieldValue(['artifacts', idx, 'title'], d.title)
          form.setFieldValue(['artifacts', idx, 'summary'], d.summary)
          form.setFieldValue(['artifacts', idx, 'url'], d.url)
          form.setFieldValue(['artifacts', idx, 'content'], d.content)
        }
      }
    }
    void queryClient.invalidateQueries({ queryKey: ['artifact-drafts', scope, workItemId] })
  })

  // 首次拿到草稿时回填表单（只做一次：之后用户的编辑不被覆盖）。
  const restored = useRef(false)
  useEffect(() => {
    if (mode === 'edit') return
    if (restored.current || draftsQuery.isPending) return
    restored.current = true
    if (nodeDrafts.length === 0) return
    if (mode === 'attach') {
      const d = nodeDrafts[0]
      form.setFieldsValue({
        kind: d.kind,
        provider: d.provider,
        title: d.title,
        summary: d.summary,
        url: d.url,
        content: d.content,
      } as ArtifactFormValues)
      return
    }
    form.setFieldsValue({
      artifacts: nodeDrafts.map((d) => ({
        kind: d.kind,
        provider: d.provider,
        title: d.title,
        summary: d.summary,
        url: d.url,
        content: d.content,
      })),
    } as SubmitValues)
    // nodeDrafts 随 draftsQuery 变化；首次回填只看第一份结果。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draftsQuery.isPending])

  // 修改模式：用被修改材料的当前值回填表单（只在切换材料时回填，避免刷新覆盖输入）。
  useEffect(() => {
    if (mode !== 'edit' || !editing) return
    form.setFieldsValue({
      kind: editing.kind,
      provider: editing.provider,
      title: editing.title,
      summary: editing.summary,
      url: editing.url,
      content: editing.content,
    } as ArtifactFormValues)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode, editing?.id])

  const refreshDrafts = () =>
    queryClient.invalidateQueries({ queryKey: ['artifact-drafts', scope, workItemId] })

  /** 暂存当前编辑中的材料（prefix 为空表示 attach 模式的单条材料）。 */
  const saveDraft = async (prefix?: number) => {
    const raw = (prefix === undefined
      ? form.getFieldsValue()
      : form.getFieldValue(['artifacts', prefix])) as ArtifactFormValues | undefined
    if (!raw || !raw.kind || !raw.provider) {
      message.warning(t('artifacts.selectBeforeDraft'))
      return
    }
    const body: DraftBody = {
      kind: raw.kind,
      provider: raw.provider,
      title: raw.title,
      summary: raw.summary,
      url: raw.url,
      content: raw.content,
    }
    const key = prefix === undefined ? 'single' : String(prefix)
    setSavingDraft(key)
    try {
      await apiPut<ArtifactDraft>(draftPath(scope, workItemId), { nodeId, artifact: body })
      message.success(t('artifacts.draftSaved'))
      refreshDrafts()
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setSavingDraft(null)
    }
  }

  const discardDraft = async (kind: string) => {
    setDiscarding(kind)
    try {
      await apiDelete(
        `${draftPath(scope, workItemId)}?nodeId=${encodeURIComponent(nodeId)}&kind=${encodeURIComponent(kind)}`,
      )
      message.success(t('artifacts.draftDiscarded'))
      refreshDrafts()
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setDiscarding(null)
    }
  }

  // 出站身份提示：外部 provider 会以谁的 Key 提交到外部系统（个人优先，回退公共）。
  const externalBindings = (providersQuery.data?.items ?? []).filter((i) => i.provider !== 'inline')
  const missingPersonal = externalBindings.filter((i) => !i.personalSecretConfigured)

  /** 出站身份提示：外部成果物/流程记录会写到哪个系统、以谁的 Key 提交。 */
  const identityHint =
    externalBindings.length === 0 ? null : (
      <Alert
        type={missingPersonal.length > 0 ? 'warning' : 'success'}
        showIcon
        message={
          missingPersonal.length > 0
            ? t('artifacts.outboundPublic')
            : t('artifacts.outboundPersonal')
        }
        description={
          missingPersonal.length > 0
            ? t('artifacts.outboundPublicDesc', {
                providers: [...new Set(missingPersonal.map((i) => i.provider))].join(' / '),
              })
            : t('artifacts.outboundPersonalDesc')
        }
        action={
          missingPersonal.length > 0 ? (
            <Button size="small" type="link" onClick={() => navigate('/credentials')}>
              {t('artifacts.configureKey')}
            </Button>
          ) : undefined
        }
        style={{ marginBottom: 12 }}
      />
    )

  const submit = async () => {
    const values = await form.validateFields()
    setBusy(true)
    try {
      if (mode === 'edit' && editing?.id) {
        await apiPut<NodeOpResult>(
          `/${scope}s/${workItemId}/artifacts/${editing.id}`,
          values as ArtifactFormValues,
        )
        message.success(t('artifacts.artifactUpdated'))
      } else if (mode === 'attach') {
        await apiPost<NodeOpResult>(`/${scope}s/${workItemId}/artifacts`, {
          nodeId,
          artifact: values as ArtifactFormValues,
        })
        message.success(attachMulti ? t('artifacts.artifactAppended') : t('artifacts.artifactAttached'))
      } else {
        const v = values as SubmitValues
        await apiPost<NodeOpResult>(`/${scope}s/${workItemId}/steps/submit`, {
          nodeId,
          expectedVersion: 0,
          artifacts: v.artifacts ?? [],
          note: v.note ?? '',
        })
        message.success(t('artifacts.nodeSubmitted', { node: nodeTitle }))
      }
      form.resetFields()
      // 提交成功后同类型草稿已在提交事务内删除，这里同步刷新草稿提示。
      restored.current = true
      refreshDrafts()
      onDone?.()
    } catch (err) {
      // validateFields 抛出的是表单错误对象，已由 Form.Item 展示。
      if (err instanceof Error) message.error(err.message)
    } finally {
      setBusy(false)
    }
  }

  if (mode === 'edit' && editing) {
    const editingMulti = multiKinds.has(editing.kind)
    const editingName = editing.title || labelOf(editing.kind)
    return (
      <Form form={form} layout="vertical" onFinish={submit}>
        <Typography.Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
          {editingMulti
            ? t('artifacts.editLedgerHint', { name: editingName })
            : t('artifacts.editArtifactHint', { name: editingName })}
        </Typography.Text>
        {identityHint}
        <ArtifactFields
          bindingHint={bindingHint}
          ai={{ scope, workItemId, nodeId: editing.nodeId }}
          lockKind
        />
        <Space>
          <Button type="primary" htmlType="submit" loading={busy}>
            {t('artifacts.saveChanges')}
          </Button>
          <Button onClick={onDone}>{t('common:action.cancel')}</Button>
        </Space>
      </Form>
    )
  }

  if (mode === 'attach') {
    return (
      <Form form={form} layout="vertical" onFinish={submit}>
        <Typography.Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
          {attachMulti
            ? t('artifacts.attachIntroMulti', { node: nodeTitle })
            : t('artifacts.attachIntro', { node: nodeTitle })}
        </Typography.Text>
        {identityHint}
        <ExistingArtifactsNotice artifacts={nodeArtifacts} memberNames={memberNames} />
        <DraftNotice drafts={nodeDrafts} onDiscard={discardDraft} discarding={discarding} />
        <ArtifactFields
          bindingHint={bindingHint}
          ai={{ scope, workItemId, nodeId }}
        />
        <Space>
          <Button type="primary" htmlType="submit" loading={busy}>
            {attachMulti ? t('artifacts.appendEntry') : t('artifacts.attachArtifacts')}
          </Button>
          <Button loading={savingDraft === 'single'} onClick={() => saveDraft()}>
            {t('artifacts.saveDraft')}
          </Button>
        </Space>
      </Form>
    )
  }

  return (
    <Form form={form} layout="vertical" onFinish={submit}>
      <Typography.Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
        {t('artifacts.submitIntro', { node: nodeTitle })}
      </Typography.Text>
      {identityHint}
      <ExistingArtifactsNotice artifacts={nodeArtifacts} memberNames={memberNames} />
      <DraftNotice drafts={nodeDrafts} onDiscard={discardDraft} discarding={discarding} />
      <Form.List name="artifacts" initialValue={nodeArtifacts.length > 0 ? [] : [{ provider: 'inline' }]}>
        {(fields, { add, remove }) => (
          <>
            {fields.map((field) => (
              <Card
                key={field.key}
                size="small"
                title={t('artifacts.itemTitle', { index: field.name + 1 })}
                extra={
                  <Space size={0}>
                    <Button
                      size="small"
                      type="text"
                      loading={savingDraft === String(field.name)}
                      onClick={() => saveDraft(field.name)}
                    >
                      {t('artifacts.saveDraftShort')}
                    </Button>
                    <Button size="small" type="text" danger onClick={() => remove(field.name)}>
                      {t('common:action.remove')}
                    </Button>
                  </Space>
                }
                style={{ marginBottom: 8 }}
              >
                <ArtifactFields
                  prefix={[field.name]}
                  bindingHint={bindingHint}
                  ai={{ scope, workItemId, nodeId }}
                />
              </Card>
            ))}
            {fields.length === 0 && (
              <Typography.Text
                type="secondary"
                style={{ display: 'block', marginBottom: 8, fontSize: 12 }}
              >
                {nodeArtifacts.length > 0
                  ? t('artifacts.submitNoAddExisting')
                  : t('artifacts.submitNoAdd')}
              </Typography.Text>
            )}
            <Button type="dashed" onClick={() => add({ provider: 'inline' })} block>
              {t('artifacts.addArtifact')}
            </Button>
          </>
        )}
      </Form.List>
      <Form.Item name="note" label={t('artifacts.noteLabel')} style={{ marginTop: 12 }}>
        <Input.TextArea rows={2} />
      </Form.Item>
      <Button type="primary" htmlType="submit" loading={busy}>
        {t('artifacts.submitNode')}
      </Button>
    </Form>
  )
}
