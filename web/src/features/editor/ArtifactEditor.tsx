// 已有 inline 成果物材料的独立编辑窗口：
// 按材料 id 定位当前轮次材料（或历史归档只读回看），所见即所得编辑正文，
// 保存直接调用既有「修改材料」接口（PUT .../artifacts/{artifactId}），并广播事件让来源页刷新。
// 权限与锁定语义仍由服务端判定；前端按同一规则提前展示只读原因。
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Input, Result, Space, Tag, Typography } from 'antd'
import { useEffect, useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { apiGet, apiPost, apiPut } from '../../shared/api'
import { emitEditorEvent } from '../../shared/editorChannel'
import { DocumentEditor } from '../../shared/DocumentEditor'
import { DetailError, PageLoading } from '../../shared/ui'
import type { DocumentScope } from '../../shared/documents'
import type {
  InstanceView,
  IterationDetail,
  ListEnvelope,
  MemberView,
  NodeOpResult,
  TaskDetail,
  WhoamiView,
} from '../../shared/types'
import {
  canEditArtifactAs,
  canEditNodeArtifacts,
  useArtifactKindOptions,
} from '../gates/Artifacts'
import { EditorShell } from './EditorShell'

const fullPageCenter: CSSProperties = {
  height: '100vh',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  background: '#fff',
}

export default function ArtifactEditorPage() {
  const { scope: rawScope, workItemId = '', artifactId = '' } = useParams()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const { t } = useTranslation('editor')
  const validScope = rawScope === 'task' || rawScope === 'iteration'
  const scope: DocumentScope = rawScope === 'task' ? 'task' : 'iteration'
  const enabled = validScope && workItemId !== '' && artifactId !== ''
  const { labelOf, multi } = useArtifactKindOptions()

  const wfQuery = useQuery({
    queryKey: [scope === 'task' ? 'task-workflow' : 'iteration-workflow', workItemId],
    queryFn: () => apiGet<InstanceView>(`/${scope}s/${workItemId}/workflow`),
    enabled,
  })
  const itemQuery = useQuery({
    queryKey: [scope === 'task' ? 'task' : 'iteration', workItemId],
    queryFn: (): Promise<TaskDetail | IterationDetail> =>
      apiGet<TaskDetail | IterationDetail>(`/${scope}s/${workItemId}`),
    enabled,
  })
  const productId = itemQuery.data?.productId ?? ''
  const membersQuery = useQuery({
    queryKey: ['members', productId],
    queryFn: () => apiGet<ListEnvelope<MemberView>>(`/products/${productId}/members`),
    enabled: enabled && productId !== '',
  })
  const whoamiQuery = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
    enabled,
  })

  const current = wfQuery.data?.artifacts?.find((a) => a.id === artifactId)
  const archived = current
    ? undefined
    : wfQuery.data?.artifactHistory?.find((a) => a.id === artifactId)
  const artifact = current ?? archived
  const isArchived = current === undefined && archived !== undefined

  const myId = whoamiQuery.data?.user.id ?? ''
  const isAdmin = whoamiQuery.data?.user.roles.includes('admin') ?? false
  const myProductRole =
    (membersQuery.data?.items ?? []).find((m) => m.userId === myId)?.role ?? ''
  const me = { userId: myId, isAdmin, productRole: myProductRole }
  const node = wfQuery.data?.nodes.find((n) => n.id === artifact?.nodeId)
  const approvals = wfQuery.data?.approvals
  const multiKind = artifact ? multi.has(artifact.kind) : false
  const canModifyByRole = artifact ? canEditArtifactAs(artifact, me) : false
  const nodeEditable = artifact
    ? canEditNodeArtifacts(node?.status ?? '', approvals, artifact.nodeId)
    : false
  const cancelled = wfQuery.data?.terminal === 'cancelled'
  const editable =
    !!artifact && !isArchived && myId !== '' && !cancelled && canModifyByRole &&
    (multiKind || nodeEditable)

  let readonlyReason: string | undefined
  if (artifact && !editable) {
    if (isArchived) readonlyReason = t('artifact.readonly.archived')
    else if (cancelled) readonlyReason = t('artifact.readonly.cancelled')
    else if (!canModifyByRole) readonlyReason = t('artifact.readonly.role')
    else if (!multiKind && node?.status === 'passed') readonlyReason = t('artifact.readonly.passed')
    else if (!multiKind && (approvals ?? []).some((ap) => ap.nodeId === artifact.nodeId)) {
      readonlyReason = t('artifact.readonly.approved')
    } else readonlyReason = t('artifact.readonly.default')
  }

  const [content, setContent] = useState('')
  const [title, setTitle] = useState('')
  const [summary, setSummary] = useState('')
  const [baseline, setBaseline] = useState({ content: '', title: '', summary: '' })
  const [initializedId, setInitializedId] = useState<string | null>(null)
  const [sourceMode, setSourceMode] = useState(false)
  const [saving, setSaving] = useState(false)
  const [generating, setGenerating] = useState(false)

  useEffect(() => {
    if (!artifact || !artifact.id || initializedId === artifact.id) return
    const next = {
      content: artifact.content ?? '',
      title: artifact.title ?? '',
      summary: artifact.summary ?? '',
    }
    setContent(next.content)
    setTitle(next.title)
    setSummary(next.summary)
    setBaseline(next)
    setInitializedId(artifact.id)
    setSourceMode(false)
  }, [artifact, initializedId])

  if (!validScope) {
    return (
      <div style={fullPageCenter}>
        <Result
          status="404"
          title={t('documentNotFound')}
          extra={<a href="/">{t('backToConsole')}</a>}
        />
      </div>
    )
  }
  if (wfQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={wfQuery.error} />
      </div>
    )
  }
  if (itemQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={itemQuery.error} />
      </div>
    )
  }
  if (membersQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={membersQuery.error} />
      </div>
    )
  }
  if (whoamiQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={whoamiQuery.error} />
      </div>
    )
  }
  if (wfQuery.isPending || itemQuery.isPending || membersQuery.isPending || whoamiQuery.isPending) {
    return (
      <div style={fullPageCenter}>
        <PageLoading tip={t('artifact.loading')} />
      </div>
    )
  }
  if (!artifact || !artifact.id) {
    return (
      <div style={fullPageCenter}>
        <Result
          status="404"
          title={t('documentNotFound')}
          subTitle={t('artifact.notFoundSubtitle')}
          extra={<a href="/">{t('backToConsole')}</a>}
        />
      </div>
    )
  }
  if (initializedId !== artifact.id) {
    return (
      <div style={fullPageCenter}>
        <PageLoading tip={t('artifact.loading')} />
      </div>
    )
  }

  const item = itemQuery.data
  const itemLabel = item
    ? 'title' in item
      ? `${item.number} ${item.title}`
      : `${item.number} ${item.name}`
    : ''
  const nodeName = node?.name ?? artifact.nodeId
  const backPath =
    scope === 'task'
      ? `/tasks/${workItemId}`
      : node
        ? `/iterations/${workItemId}/node/${artifact.nodeId}`
        : `/iterations/${workItemId}`
  const supportsBody = artifact.provider === 'inline'
  const dirty =
    content !== baseline.content || title !== baseline.title || summary !== baseline.summary

  const save = async () => {
    if (!artifact.id || !editable || saving) return
    if (supportsBody && content.trim() === '') {
      message.warning(t('artifact.bodyRequired'))
      return
    }
    setSaving(true)
    try {
      const nextTitle = title.trim()
      const nextSummary = summary.trim()
      await apiPut<NodeOpResult>(`/${scope}s/${workItemId}/artifacts/${artifact.id}`, {
        kind: artifact.kind,
        provider: artifact.provider,
        title: nextTitle,
        summary: nextSummary,
        url: artifact.url ?? '',
        content: supportsBody ? content : '',
      })
      setTitle(nextTitle)
      setSummary(nextSummary)
      setBaseline({ content, title: nextTitle, summary: nextSummary })
      emitEditorEvent({
        type: 'artifact-saved',
        scope,
        workItemId,
        artifactId: artifact.id,
      })
      message.success(t('saved'))
      void queryClient.invalidateQueries({
        queryKey: [scope === 'task' ? 'task-workflow' : 'iteration-workflow', workItemId],
      })
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setSaving(false)
    }
  }

  const generateSummary = async () => {
    if (generating || !editable) return
    if (content.trim() === '') {
      message.warning(t('ai.contentRequired'))
      return
    }
    setGenerating(true)
    try {
      const res = await apiPost<{ summary: string }>(`/${scope}s/${workItemId}/ai/summary`, {
        nodeId: artifact.nodeId,
        kind: artifact.kind,
        title,
        content,
      })
      setSummary(res.summary)
      message.success(t('ai.summaryGenerated'))
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setGenerating(false)
    }
  }

  const scopeLabel = scope === 'task' ? t('scope.task') : t('scope.iteration')
  const context = itemLabel
    ? t('context.artifactWithItem', { scope: scopeLabel, item: itemLabel, node: nodeName })
    : t('context.artifactWithoutItem', { scope: scopeLabel, node: nodeName })

  return (
    <EditorShell
      title={
        artifact.title || artifact.externalPath || labelOf(artifact.kind) || t('artifact.fallbackTitle')
      }
      tags={
        <>
          <Tag color="orange">{labelOf(artifact.kind)}</Tag>
          <Tag>{artifact.provider}</Tag>
          {isArchived && <Tag>{t('artifact.archivedTag')}</Tag>}
        </>
      }
      context={context}
      readonlyReason={readonlyReason}
      dirty={dirty}
      saving={saving}
      onSave={save}
      sourceMode={sourceMode}
      onToggleSource={() => setSourceMode((v) => !v)}
      backPath={backPath}
      top={
        <Space direction="vertical" size={12} style={{ width: '100%', marginBottom: 16 }}>
          <div>
            <Typography.Text
              type="secondary"
              style={{ fontSize: 12, display: 'block', marginBottom: 4 }}
            >
              {t('field.titleOptional')}
            </Typography.Text>
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              disabled={!editable}
              placeholder={t('field.titlePlaceholder')}
            />
          </div>
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 4 }}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {t('field.summaryOptional')}
              </Typography.Text>
              {supportsBody && (
                <Button
                  size="small"
                  type="link"
                  loading={generating}
                  disabled={!editable}
                  onClick={() => void generateSummary()}
                >
                  {t('ai.generate')}
                </Button>
              )}
            </div>
            <Input.TextArea
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
              disabled={!editable}
              rows={2}
              maxLength={300}
              showCount
              placeholder={t('field.summaryPlaceholder')}
            />
          </div>
        </Space>
      }
    >
      {supportsBody ? (
        <DocumentEditor
          key={artifact.id}
          value={content}
          onChange={setContent}
          readOnly={!editable}
          sourceMode={sourceMode}
        />
      ) : (
        <Alert
          type="info"
          showIcon
          message={t('artifact.externalBody', { provider: artifact.provider })}
        />
      )}
    </EditorShell>
  )
}
