// 未保存内容的本地编辑窗口（新建任务 / 子任务说明等实体尚未创建的场景）。
// 内容来自浏览器本地会话，保存后写回会话并通知来源弹窗回填字段；不直接落库。
// 刷新窗口可从本地会话恢复；来源弹窗的「创建」才会真正保存实体。
import { Alert, App, Result } from 'antd'
import { useEffect, useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { emitEditorEvent } from '../../shared/editorChannel'
import {
  readLocalEditorSession,
  updateLocalEditorSession,
} from '../../shared/editorSessions'
import { DocumentEditor } from '../../shared/DocumentEditor'
import { EditorShell } from './EditorShell'

const fullPageCenter: CSSProperties = {
  height: '100vh',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  background: '#fff',
}

export default function LocalEditorPage() {
  const { sessionId = '' } = useParams()
  const { message } = App.useApp()
  const { t } = useTranslation('editor')
  const [session] = useState(() => readLocalEditorSession(sessionId))
  const [content, setContent] = useState(session?.content ?? '')
  const [baseline, setBaseline] = useState(session?.content ?? '')
  const [sourceMode, setSourceMode] = useState(false)
  const [saving, setSaving] = useState(false)

  // 输入过程自动写回本地会话：窗口刷新 / 误关不丢（真正回填原页面仍需「保存」）。
  useEffect(() => {
    if (!session) return undefined
    const timer = setTimeout(() => {
      updateLocalEditorSession(sessionId, { content })
    }, 400)
    return () => clearTimeout(timer)
  }, [session, sessionId, content])

  if (!session) {
    return (
      <div style={fullPageCenter}>
        <Result
          status="404"
          title={t('local.notFoundTitle')}
          subTitle={t('local.notFoundSubtitle')}
          extra={<a href="/">{t('backToConsole')}</a>}
        />
      </div>
    )
  }

  const dirty = content !== baseline

  const save = () => {
    if (saving) return
    setSaving(true)
    try {
      const next = updateLocalEditorSession(sessionId, { content })
      if (!next) {
        message.error(t('local.expired'))
        return
      }
      setBaseline(content)
      emitEditorEvent({ type: 'local-saved', sessionId, content })
      message.success(t('local.saved'))
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <EditorShell
      title={session.title || t('local.fallbackTitle')}
      tags={<span style={{ fontSize: 12, color: '#8c8c8c' }}>{t('local.unsubmittedTag')}</span>}
      context={session.context}
      dirty={dirty}
      saving={saving}
      onSave={save}
      sourceMode={sourceMode}
      onToggleSource={() => setSourceMode((v) => !v)}
      top={
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('local.notice')}
        />
      }
    >
      <DocumentEditor
        value={content}
        onChange={setContent}
        sourceMode={sourceMode}
        placeholder={t('startPlaceholder')}
      />
    </EditorShell>
  )
}
