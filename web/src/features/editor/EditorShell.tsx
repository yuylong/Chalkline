// 独立编辑窗口的外壳：脱离控制台布局（无侧栏、无顶栏），与文档全屏展示同一套路。
// 顶部工具栏提供关闭、文档信息与状态、源码模式切换、保存（支持 Ctrl/Cmd+S）；
// 未保存修改时关闭页面会提示。
import { Alert, Button, Space, Tag, Typography } from 'antd'
import { useEffect, useRef, type CSSProperties, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

export interface EditorShellProps {
  title: ReactNode
  /** 文档所属上下文（任务 / 迭代 / 阶段 / 材料类型等）。 */
  context?: ReactNode
  /** 额外标签（如材料类型、草稿）。 */
  tags?: ReactNode
  /** 只读原因：传入后编辑区只读、保存不可用。 */
  readonlyReason?: string
  dirty: boolean
  saving: boolean
  onSave: () => void
  saveDisabled?: boolean
  sourceMode: boolean
  onToggleSource: () => void
  /** 没有 opener 时「关闭」跳回的来源页路径。 */
  backPath?: string
  /** 正文上方的附加字段（如标题、摘要）。 */
  top?: ReactNode
  children: ReactNode
}

const pageStyle: CSSProperties = {
  height: '100vh',
  display: 'flex',
  flexDirection: 'column',
  background: '#fff',
}

export function EditorShell({
  title,
  context,
  tags,
  readonlyReason,
  dirty,
  saving,
  onSave,
  saveDisabled,
  sourceMode,
  onToggleSource,
  backPath,
  top,
  children,
}: EditorShellProps) {
  const { t } = useTranslation('editor')
  const navigate = useNavigate()
  const saveActionRef = useRef<() => void>(() => undefined)
  saveActionRef.current = () => {
    if (!saveDisabled && !readonlyReason) onSave()
  }

  useEffect(() => {
    if (typeof title === 'string') {
      const previous = document.title
      document.title = title
      return () => {
        document.title = previous
      }
    }
    return undefined
  }, [title])

  useEffect(() => {
    if (!dirty) return undefined
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault()
      e.returnValue = ''
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [dirty])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault()
        saveActionRef.current()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const close = () => {
    if (dirty && !window.confirm(t('shell.confirmClose'))) return
    if (window.opener) {
      window.close()
      return
    }
    navigate(backPath ?? '/')
  }

  let status: ReactNode
  if (readonlyReason) {
    status = <Tag>{t('shell.readonly')}</Tag>
  } else if (saving) {
    status = <Tag color="processing">{t('shell.saving')}</Tag>
  } else if (dirty) {
    status = <Tag color="warning">{t('shell.unsaved')}</Tag>
  } else {
    status = <Tag color="success">{t('shell.saved')}</Tag>
  }

  return (
    <div style={pageStyle}>
      <header
        style={{
          flex: '0 0 auto',
          display: 'flex',
          alignItems: 'center',
          flexWrap: 'wrap',
          gap: 8,
          padding: '8px 16px',
          borderBottom: '1px solid #f0f0f0',
          background: '#fff',
        }}
      >
        <Button size="small" type="text" onClick={close}>
          {t('shell.close')}
        </Button>
        <div style={{ flex: 1, minWidth: 160 }}>
          <Space size={[8, 4]} wrap>
            <Typography.Text strong style={{ fontSize: 15 }}>
              {title}
            </Typography.Text>
            {tags}
            {context && (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {context}
              </Typography.Text>
            )}
          </Space>
        </div>
        <Space size={8} wrap>
          {status}
          <Button size="small" onClick={onToggleSource}>
            {sourceMode ? t('shell.backToWysiwyg') : t('shell.sourceMode')}
          </Button>
          <Button
            size="small"
            type="primary"
            loading={saving}
            disabled={saveDisabled || !!readonlyReason}
            onClick={() => saveActionRef.current()}
          >
            {t('common:action.save')}
          </Button>
        </Space>
      </header>

      <main style={{ flex: 1, overflow: 'auto', background: '#fff' }}>
        <div style={{ maxWidth: 1040, margin: '0 auto', padding: '24px 24px 96px' }}>
          {readonlyReason && (
            <Alert type="info" showIcon message={readonlyReason} style={{ marginBottom: 16 }} />
          )}
          {top}
          {children}
        </div>
      </main>
    </div>
  )
}
