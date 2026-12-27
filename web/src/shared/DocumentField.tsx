// 表单里的文档字段：只读 Markdown 预览 + 「在独立窗口编辑」入口。
// 独立窗口的实际编辑由各编辑页承担（详见 features/editor）。
import { Button, Typography } from 'antd'
import { useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { localEditorPath, openEditorWindow } from './documents'
import { useEditorEvents } from './editorChannel'
import { createLocalEditorSession } from './editorSessions'
import { Markdown } from './markdown'

const previewBox: CSSProperties = {
  border: '1px solid #f0f0f0',
  borderRadius: 6,
  padding: '8px 12px',
  maxHeight: 240,
  overflow: 'auto',
  background: '#fff',
}

/** 文档正文的只读 Markdown 预览（空内容显示占位文案）。 */
export function DocumentPreview({
  value,
  placeholder,
}: {
  value?: string
  placeholder?: string
}) {
  const { t } = useTranslation('editor')
  if (!(value ?? '').trim()) {
    return <Typography.Text type="secondary">{placeholder ?? t('docField.empty')}</Typography.Text>
  }
  return (
    <div style={previewBox}>
      <Markdown text={value ?? ''} />
    </div>
  )
}

/**
 * 未保存文档的编辑入口：打开本地会话窗口，保存后把内容回填到绑定字段（Form.Item 的 value / onChange）。
 * 适用于实体尚未创建的表单字段（新建任务描述、拆解子任务描述等）。
 */
export function LocalDocumentField({
  value,
  onChange,
  title,
  context,
  placeholder,
}: {
  value?: string
  onChange?: (value: string) => void
  title?: string
  context?: string
  placeholder?: string
}) {
  const { t } = useTranslation('editor')
  const [sessionId, setSessionId] = useState<string | null>(null)
  useEditorEvents((ev) => {
    if (ev.type === 'local-saved' && sessionId !== null && ev.sessionId === sessionId) {
      onChange?.(ev.content)
    }
  })
  const open = () => {
    const session = createLocalEditorSession({ content: value ?? '', title, context })
    setSessionId(session.id)
    openEditorWindow(localEditorPath(session.id))
  }
  return (
    <div>
      <DocumentPreview value={value} placeholder={placeholder} />
      <Button size="small" style={{ marginTop: 6 }} onClick={open}>
        {(value ?? '').trim() ? t('docField.editInWindow') : t('docField.writeInWindow')}
      </Button>
    </div>
  )
}
