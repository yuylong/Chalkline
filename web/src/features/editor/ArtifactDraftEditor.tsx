// 新建成果物（inline）材料的草稿编辑窗口：
// 编辑对象是本人私有、暂存在服务端的材料草稿（按 节点 + 材料类型 定位，沿用 artifact-drafts 接口）。
// 保存 = 保存草稿并通知来源表单回填；最终的提交节点 / 补挂材料仍在原表单完成。
// 首次保存前的输入会写一份本地备份，窗口刷新不丢。
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Input, Result, Space, Tag, Typography } from 'antd'
import { useEffect, useState, type CSSProperties } from 'react'
import { useParams } from 'react-router'
import { apiGet, apiPost, apiPut } from '../../shared/api'
import { emitEditorEvent } from '../../shared/editorChannel'
import { DocumentEditor } from '../../shared/DocumentEditor'
import { DetailError, PageLoading } from '../../shared/ui'
import type { DocumentScope } from '../../shared/documents'
import type {
  ArtifactDraft,
  InstanceView,
  IterationDetail,
  ListEnvelope,
  TaskDetail,
} from '../../shared/types'
import { useArtifactKindOptions } from '../gates/Artifacts'
import { EditorShell } from './EditorShell'

const fullPageCenter: CSSProperties = {
  height: '100vh',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  background: '#fff',
}

interface DraftBackup {
  content: string
  title: string
  summary: string
  updatedAt: number
}

export default function ArtifactDraftEditorPage() {
  const { scope: rawScope, workItemId = '', nodeId = '', kind = '' } = useParams()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const validScope = rawScope === 'task' || rawScope === 'iteration'
  const scope: DocumentScope = rawScope === 'task' ? 'task' : 'iteration'
  const valid = validScope && workItemId !== '' && nodeId !== '' && kind !== ''
  const { labelOf } = useArtifactKindOptions()

  const draftsQuery = useQuery({
    queryKey: ['artifact-drafts', scope, workItemId],
    queryFn: () => apiGet<ListEnvelope<ArtifactDraft>>(`/${scope}s/${workItemId}/artifact-drafts`),
    enabled: valid,
  })
  const wfQuery = useQuery({
    queryKey: [scope === 'task' ? 'task-workflow' : 'iteration-workflow', workItemId],
    queryFn: () => apiGet<InstanceView>(`/${scope}s/${workItemId}/workflow`),
    enabled: valid,
  })
  const itemQuery = useQuery({
    queryKey: [scope === 'task' ? 'task' : 'iteration', workItemId],
    queryFn: (): Promise<TaskDetail | IterationDetail> =>
      apiGet<TaskDetail | IterationDetail>(`/${scope}s/${workItemId}`),
    enabled: valid,
  })

  const backupKey = `chalkline.editor.draft.${scope}.${workItemId}.${nodeId}.${kind}`
  const [content, setContent] = useState('')
  const [title, setTitle] = useState('')
  const [summary, setSummary] = useState('')
  const [provider, setProvider] = useState('inline')
  const [baseline, setBaseline] = useState({ content: '', title: '', summary: '' })
  const [initialized, setInitialized] = useState(false)
  const [restored, setRestored] = useState(false)
  const [sourceMode, setSourceMode] = useState(false)
  const [saving, setSaving] = useState(false)
  const [generating, setGenerating] = useState(false)

  useEffect(() => {
    if (!valid || draftsQuery.isPending || initialized) return
    const draft = (draftsQuery.data?.items ?? []).find((d) => d.nodeId === nodeId && d.kind === kind)
    let backup: DraftBackup | null = null
    try {
      const raw = window.localStorage.getItem(backupKey)
      if (raw) backup = JSON.parse(raw) as DraftBackup
    } catch {
      backup = null
    }
    const server = {
      content: draft?.content ?? '',
      title: draft?.title ?? '',
      summary: draft?.summary ?? '',
    }
    const serverUpdated = draft?.updatedAt ? Date.parse(draft.updatedAt) : 0
    const backupDiffers =
      !!backup &&
      backup.updatedAt > serverUpdated &&
      (backup.content !== server.content ||
        backup.title !== server.title ||
        backup.summary !== server.summary) &&
      (backup.content !== '' || backup.title !== '' || backup.summary !== '')
    const next =
      backup && backupDiffers
        ? { content: backup.content, title: backup.title, summary: backup.summary }
        : {
            content: server.content || (backup?.content ?? ''),
            title: server.title || (backup?.title ?? ''),
            summary: server.summary || (backup?.summary ?? ''),
          }
    setContent(next.content)
    setTitle(next.title)
    setSummary(next.summary)
    setProvider(draft?.provider || 'inline')
    setBaseline(server)
    setRestored(backupDiffers)
    setInitialized(true)
  }, [valid, draftsQuery.isPending, draftsQuery.data, initialized, nodeId, kind, backupKey])

  // 首次保存前的本地备份（防刷新丢失）；保存成功后清除。
  useEffect(() => {
    if (!initialized) return undefined
    const timer = setTimeout(() => {
      try {
        const backup: DraftBackup = { content, title, summary, updatedAt: Date.now() }
        window.localStorage.setItem(backupKey, JSON.stringify(backup))
      } catch {
        // 忽略存储失败
      }
    }, 400)
    return () => clearTimeout(timer)
  }, [initialized, backupKey, content, title, summary])

  if (!validScope) {
    return (
      <div style={fullPageCenter}>
        <Result status="404" title="文档不存在或不可见" extra={<a href="/">返回控制台</a>} />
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
  if (draftsQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={draftsQuery.error} />
      </div>
    )
  }
  if (draftsQuery.isPending || wfQuery.isPending || itemQuery.isPending || !initialized) {
    return (
      <div style={fullPageCenter}>
        <PageLoading tip="加载草稿…" />
      </div>
    )
  }

  const node = wfQuery.data?.nodes.find((n) => n.id === nodeId)
  const nodeName = node?.name ?? nodeId
  const item = itemQuery.data
  const itemLabel = item
    ? 'title' in item
      ? `${item.number} ${item.title}`
      : `${item.number} ${item.name}`
    : ''
  const cancelled = wfQuery.data?.terminal === 'cancelled'
  const noPermission = item ? !item.permissions.canEditWorkItem : false
  const readonlyReason = cancelled
    ? '工作流已中止，不可保存材料草稿'
    : noPermission
      ? '你对该工作项只有查看权限，无法保存草稿'
      : undefined
  const backPath =
    scope === 'task'
      ? `/tasks/${workItemId}`
      : node
        ? `/iterations/${workItemId}/node/${nodeId}`
        : `/iterations/${workItemId}`
  const dirty =
    content !== baseline.content || title !== baseline.title || summary !== baseline.summary

  const save = async () => {
    if (saving || readonlyReason) return
    const nextTitle = title.trim()
    const nextSummary = summary.trim()
    if (content.trim() === '' && nextTitle === '' && nextSummary === '') {
      message.warning('先填写正文、标题或摘要再保存')
      return
    }
    setSaving(true)
    try {
      const res = await apiPut<ArtifactDraft>(`/${scope}s/${workItemId}/artifact-drafts`, {
        nodeId,
        artifact: { kind, provider, title: nextTitle, summary: nextSummary, content },
      })
      setTitle(nextTitle)
      setSummary(nextSummary)
      setBaseline({ content, title: nextTitle, summary: nextSummary })
      setRestored(false)
      try {
        window.localStorage.removeItem(backupKey)
      } catch {
        // 忽略
      }
      emitEditorEvent({
        type: 'artifact-draft-saved',
        scope,
        workItemId,
        nodeId,
        kind,
        draft: res,
      })
      message.success('草稿已保存，仅你可见')
      void queryClient.invalidateQueries({ queryKey: ['artifact-drafts', scope, workItemId] })
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setSaving(false)
    }
  }

  const generateSummary = async () => {
    if (generating || readonlyReason) return
    if (content.trim() === '') {
      message.warning('先填写材料内容，再生成摘要')
      return
    }
    setGenerating(true)
    try {
      const res = await apiPost<{ summary: string }>(`/${scope}s/${workItemId}/ai/summary`, {
        nodeId,
        kind,
        title,
        content,
      })
      setSummary(res.summary)
      message.success('摘要已生成，可继续修改后再保存')
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setGenerating(false)
    }
  }

  return (
    <EditorShell
      title={`草稿 · ${labelOf(kind)}`}
      tags={
        <>
          <Tag color="blue">草稿（仅你可见）</Tag>
          <Tag color="orange">{labelOf(kind)}</Tag>
          {restored && <Tag color="warning">已恢复本地未保存内容</Tag>}
        </>
      }
      context={`节点 ${nodeName}${itemLabel ? ` · ${scope === 'task' ? '任务' : '迭代'} ${itemLabel}` : ''}`}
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
              标题（可选）
            </Typography.Text>
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              disabled={!!readonlyReason}
              placeholder="文档标题"
            />
          </div>
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 4 }}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                摘要（可选）
              </Typography.Text>
              {provider === 'inline' && (
                <Button
                  size="small"
                  type="link"
                  loading={generating}
                  disabled={!!readonlyReason}
                  onClick={() => void generateSummary()}
                >
                  AI 生成
                </Button>
              )}
            </div>
            <Input.TextArea
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
              disabled={!!readonlyReason}
              rows={2}
              maxLength={300}
              showCount
              placeholder="列表预览用的短摘要"
            />
          </div>
        </Space>
      }
    >
      <DocumentEditor
        value={content}
        onChange={setContent}
        readOnly={!!readonlyReason}
        sourceMode={sourceMode}
        placeholder="开始编写文档…"
      />
    </EditorShell>
  )
}
