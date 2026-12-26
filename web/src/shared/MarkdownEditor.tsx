// 所见即所得 Markdown 编辑器封装（Milkdown Crepe）。
// 存储格式仍是 Markdown：加载时把 Markdown 交给编辑器，变更时取回序列化后的 Markdown。
// Crepe 内部自带 Vue 组件与主题样式，仅在这个独立编辑窗口里加载。
import { Crepe, type CrepeLocale } from '@milkdown/crepe'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame.css'
import { useEffect, useRef } from 'react'

const zhLocale: Partial<CrepeLocale> = {
  'common.confirm': '确定',
  'placeholder.text': '开始输入…',
  'format.bold': '加粗',
  'format.italic': '斜体',
  'format.strikethrough': '删除线',
  'format.inlineCode': '行内代码',
  'format.link': '链接',
  'block.paragraph': '正文',
  'block.heading1': '标题 1',
  'block.heading2': '标题 2',
  'block.heading3': '标题 3',
  'block.heading4': '标题 4',
  'block.quote': '引用',
  'block.divider': '分隔线',
  'block.bulletList': '无序列表',
  'block.orderedList': '有序列表',
  'block.taskList': '任务列表',
  'block.image': '图片',
  'block.table': '表格',
  'block.codeBlock': '代码块',
  'block.mathBlock': '数学公式',
  'slashMenu.textGroup': '文本',
  'slashMenu.listGroup': '列表',
  'slashMenu.advancedGroup': '高级',
  'slashMenu.text': '文本',
  'slashMenu.bulletList': '无序列表',
  'slashMenu.orderedList': '有序列表',
  'slashMenu.taskList': '任务列表',
  'slashMenu.codeBlock': '代码块',
  'slashMenu.math': '数学公式',
  'blockHandle.add': '添加块',
  'link.placeholder': '粘贴链接…',
  'link.copy': '复制链接',
  'link.edit': '编辑链接',
  'link.remove': '移除链接',
  'code.searchLanguage': '搜索语言',
  'code.noResult': '无结果',
  'code.noLanguage': '纯文本',
  'code.copy': '复制',
  'code.edit': '编辑',
  'code.hide': '收起',
  'code.preview': '预览',
  'code.previewLoading': '加载中…',
  'table.addRow': '添加行',
  'table.addColumn': '添加列',
  'table.deleteRow': '删除行',
  'table.deleteColumn': '删除列',
  'table.alignLeft': '左对齐',
  'table.alignCenter': '居中对齐',
  'table.alignRight': '右对齐',
}

export function MarkdownEditor({
  value,
  onChange,
  readOnly = false,
  placeholder = '开始输入…',
}: {
  value: string
  onChange: (markdown: string) => void
  readOnly?: boolean
  placeholder?: string
}) {
  const containerRef = useRef<HTMLDivElement>(null)
  const crepeRef = useRef<Crepe | null>(null)
  const onChangeRef = useRef(onChange)
  onChangeRef.current = onChange
  const readOnlyRef = useRef(readOnly)
  readOnlyRef.current = readOnly
  const initialValueRef = useRef(value)
  const placeholderRef = useRef(placeholder)

  useEffect(() => {
    const container = containerRef.current
    if (!container) return
    // 每次挂载使用一个独立的子节点：StrictMode 双挂载时旧实例不会污染新编辑器。
    const root = document.createElement('div')
    container.appendChild(root)
    let cancelled = false
    const crepe = new Crepe({
      root,
      defaultValue: initialValueRef.current,
      locale: zhLocale,
      featureConfigs: {
        [Crepe.Feature.Placeholder]: { text: placeholderRef.current, mode: 'block' },
      },
    })
    crepe.on((listener) => {
      listener.markdownUpdated((_ctx, markdown, prev) => {
        if (markdown !== prev) onChangeRef.current(markdown)
      })
    })
    crepe.setReadonly(readOnlyRef.current)
    const ready = crepe
      .create()
      .then(() => {
        if (cancelled) return
        crepeRef.current = crepe
        crepe.setReadonly(readOnlyRef.current)
      })
      .catch(() => undefined)
    return () => {
      cancelled = true
      if (crepeRef.current === crepe) crepeRef.current = null
      void ready.then(() => crepe.destroy())
      root.remove()
    }
  }, [])

  useEffect(() => {
    crepeRef.current?.setReadonly(readOnly)
  }, [readOnly])

  return <div ref={containerRef} className="chalkline-editor-surface" />
}
