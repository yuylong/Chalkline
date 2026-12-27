// 任务描述的独立编辑窗口：直接写回任务字段（PATCH { description }，只改描述，不动其它字段）。
// 从「编辑任务」弹窗拆出：弹窗只保留标题、优先级等字段，描述编辑在独立窗口完成。
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Result, Tag } from 'antd'
import { useEffect, useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { apiGet, apiPatch } from '../../shared/api'
import { emitEditorEvent } from '../../shared/editorChannel'
import { DocumentEditor } from '../../shared/DocumentEditor'
import { DetailError, PageLoading } from '../../shared/ui'
import type { TaskDetail, TaskView } from '../../shared/types'
import { EditorShell } from './EditorShell'

const fullPageCenter: CSSProperties = {
  height: '100vh',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  background: '#fff',
}

export default function TaskDescriptionEditorPage() {
  const { taskId = '' } = useParams()
  const { message } = App.useApp()
  const queryClient = useQueryClient()
  const { t } = useTranslation('editor')
  const enabled = taskId !== ''

  const taskQuery = useQuery({
    queryKey: ['task', taskId],
    queryFn: () => apiGet<TaskDetail>(`/tasks/${taskId}`),
    enabled,
  })

  const [content, setContent] = useState('')
  const [baseline, setBaseline] = useState('')
  const [initialized, setInitialized] = useState(false)
  const [sourceMode, setSourceMode] = useState(false)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!taskQuery.data || initialized) return
    const next = taskQuery.data.description ?? ''
    setContent(next)
    setBaseline(next)
    setInitialized(true)
  }, [taskQuery.data, initialized])

  if (taskQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={taskQuery.error} />
      </div>
    )
  }
  if (!enabled) {
    return (
      <div style={fullPageCenter}>
        <Result
          status="404"
          title={t('taskDesc.notFoundTitle')}
          extra={<a href="/">{t('backToConsole')}</a>}
        />
      </div>
    )
  }
  if (taskQuery.isPending || !initialized) {
    return (
      <div style={fullPageCenter}>
        <PageLoading tip={t('taskDesc.loading')} />
      </div>
    )
  }

  const task = taskQuery.data
  const readonlyReason = task.permissions.canEditWorkItem ? undefined : t('taskDesc.noPermission')
  const dirty = content !== baseline

  const save = async () => {
    if (saving || readonlyReason) return
    setSaving(true)
    try {
      await apiPatch<TaskView>(`/tasks/${taskId}`, { description: content })
      setBaseline(content)
      emitEditorEvent({ type: 'task-description-saved', taskId })
      message.success(t('saved'))
      void queryClient.invalidateQueries({ queryKey: ['task', taskId] })
      void queryClient.invalidateQueries({ queryKey: ['tasks'] })
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <EditorShell
      title={t('taskDesc.title')}
      tags={<Tag>{task.draft ? t('common:status.task.draft') : task.number}</Tag>}
      context={t('taskDesc.context', { title: task.title })}
      readonlyReason={readonlyReason}
      dirty={dirty}
      saving={saving}
      onSave={save}
      sourceMode={sourceMode}
      onToggleSource={() => setSourceMode((v) => !v)}
      backPath={`/tasks/${taskId}`}
    >
      <DocumentEditor
        value={content}
        onChange={setContent}
        readOnly={!!readonlyReason}
        sourceMode={sourceMode}
        placeholder={t('taskDesc.placeholder')}
      />
    </EditorShell>
  )
}
