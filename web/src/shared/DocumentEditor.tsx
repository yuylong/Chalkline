// 文档编辑器入口：默认使用 Milkdown 所见即所得，源码模式使用按需懒加载的 CodeMirror 源码编辑器。
import { Suspense, lazy } from 'react'
import { useTranslation } from 'react-i18next'
import { MarkdownEditor } from './MarkdownEditor'

const MarkdownSourceEditor = lazy(() => import('./MarkdownSourceEditor'))

export interface DocumentEditorProps {
  value: string
  onChange: (markdown: string) => void
  readOnly?: boolean
  sourceMode: boolean
  placeholder?: string
}

export function DocumentEditor({
  value,
  onChange,
  readOnly = false,
  sourceMode,
  placeholder,
}: DocumentEditorProps) {
  const { t } = useTranslation('editor')
  if (!sourceMode) {
    return (
      <MarkdownEditor
        value={value}
        onChange={onChange}
        readOnly={readOnly}
        placeholder={placeholder}
      />
    )
  }
  return (
    <Suspense
      fallback={
        <div style={{ minHeight: '60vh', paddingTop: 8, color: '#8c8c8c', fontSize: 13 }}>
          {t('sourceLoading')}
        </div>
      }
    >
      <MarkdownSourceEditor value={value} onChange={onChange} readOnly={readOnly} />
    </Suspense>
  )
}
