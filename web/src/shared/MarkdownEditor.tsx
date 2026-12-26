// 所见即所得 Markdown 编辑器封装（Milkdown 核心 + CommonMark/GFM 预设）。
// 不使用 Crepe 全家桶（Vue / CodeMirror / KaTeX 等），把构建内存与编辑器产物体积压到可控范围；
// 存储格式仍是 Markdown：加载时把 Markdown 交给编辑器，变更时取回序列化后的 Markdown。
import {
  defaultValueCtx,
  Editor,
  editorViewCtx,
  editorViewOptionsCtx,
  rootCtx,
} from '@milkdown/kit/core'
import { history, redoCommand, undoCommand } from '@milkdown/kit/plugin/history'
import { indent } from '@milkdown/kit/plugin/indent'
import { listener, listenerCtx } from '@milkdown/kit/plugin/listener'
import { trailing } from '@milkdown/kit/plugin/trailing'
import {
  commonmark,
  createCodeBlockCommand,
  insertHrCommand,
  toggleBlockquoteCommand,
  toggleBulletListCommand,
  toggleEmphasisCommand,
  toggleInlineCodeCommand,
  toggleOrderedListCommand,
  toggleStrongCommand,
  wrapInHeadingCommand,
} from '@milkdown/kit/preset/commonmark'
import { gfm, toggleStrikethroughCommand, toggleTaskListCommand } from '@milkdown/kit/preset/gfm'
import { callCommand, setMarkdown } from '@milkdown/kit/utils'
import '@milkdown/kit/prose/view/style/prosemirror.css'
import '@milkdown/kit/prose/tables/style/tables.css'
import { useEffect, useRef, useState, type MouseEvent } from 'react'

const keepSelection = (e: MouseEvent) => e.preventDefault()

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
  const editorRef = useRef<Editor | null>(null)
  const onChangeRef = useRef(onChange)
  onChangeRef.current = onChange
  const readOnlyRef = useRef(readOnly)
  readOnlyRef.current = readOnly
  const initialValueRef = useRef(value)
  const lastMarkdownRef = useRef(value)
  const placeholderRef = useRef(placeholder)
  const [empty, setEmpty] = useState(() => value.trim() === '')
  const [focused, setFocused] = useState(false)

  useEffect(() => {
    const container = containerRef.current
    if (!container) return undefined
    // 每次挂载使用独立的子节点：StrictMode 双挂载时旧实例不会污染新编辑器。
    const root = document.createElement('div')
    container.appendChild(root)
    let cancelled = false
    const editor = Editor.make()
      .config((ctx) => {
        ctx.set(rootCtx, root)
        ctx.set(defaultValueCtx, initialValueRef.current)
        ctx.set(editorViewOptionsCtx, {
          editable: () => !readOnlyRef.current,
          attributes: { spellcheck: 'false' },
        })
        const manager = ctx.get(listenerCtx)
        manager.markdownUpdated((_ctx, markdown, prev) => {
          if (markdown === prev) return
          lastMarkdownRef.current = markdown
          setEmpty(markdown.trim() === '')
          onChangeRef.current(markdown)
        })
        manager.focus(() => setFocused(true))
        manager.blur(() => setFocused(false))
      })
      .use(commonmark)
      .use(gfm)
      .use(listener)
      .use(history)
      .use(indent)
      .use(trailing)
    const ready = editor
      .create()
      .then(() => {
        if (cancelled) return
        editorRef.current = editor
        // 外部 value 在编辑器创建完成前更新（如数据加载回填）时补一次同步。
        if (lastMarkdownRef.current !== initialValueRef.current) {
          editor.action(setMarkdown(lastMarkdownRef.current))
        }
      })
      .catch(() => undefined)
    return () => {
      cancelled = true
      if (editorRef.current === editor) editorRef.current = null
      void ready.then(() => editor.destroy())
      root.remove()
    }
  }, [])

  useEffect(() => {
    if (value === lastMarkdownRef.current) return
    lastMarkdownRef.current = value
    setEmpty(value.trim() === '')
    const editor = editorRef.current
    if (!editor) return
    try {
      editor.action(setMarkdown(value))
    } catch {
      // 编辑器尚未就绪时忽略（创建完成后的同步逻辑会兜底）
    }
  }, [value])

  useEffect(() => {
    const editor = editorRef.current
    if (!editor) return
    try {
      editor.action((ctx) => {
        const view = ctx.get(editorViewCtx)
        view.setProps({ editable: () => !readOnly })
        view.dispatch(view.state.tr)
      })
    } catch {
      // 编辑器尚未创建完成时忽略（创建时已按 readOnlyRef 初始化）
    }
  }, [readOnly])

  /** 在当前编辑器上下文执行命令（保留工具栏点击前的选区）。 */
  const run = (exec: (editor: Editor) => unknown) => {
    const editor = editorRef.current
    if (!editor || readOnly) return
    try {
      exec(editor)
    } catch {
      // 命令在无选区等边界条件下可能抛错，忽略即可
    }
  }

  const tool = (label: string, title: string, exec: (editor: Editor) => unknown) => (
    <button
      type="button"
      className="chalkline-editor-tool"
      title={title}
      aria-label={title}
      disabled={readOnly}
      onMouseDown={keepSelection}
      onClick={() => run(exec)}
    >
      {label}
    </button>
  )

  return (
    <div>
      <div className="chalkline-editor-toolbar" role="toolbar" aria-label="格式">
        {tool('H1', '一级标题', (ed) => ed.action(callCommand(wrapInHeadingCommand.key, 1)))}
        {tool('H2', '二级标题', (ed) => ed.action(callCommand(wrapInHeadingCommand.key, 2)))}
        {tool('H3', '三级标题', (ed) => ed.action(callCommand(wrapInHeadingCommand.key, 3)))}
        {tool('B', '加粗', (ed) => ed.action(callCommand(toggleStrongCommand.key)))}
        {tool('I', '斜体', (ed) => ed.action(callCommand(toggleEmphasisCommand.key)))}
        {tool('S', '删除线', (ed) => ed.action(callCommand(toggleStrikethroughCommand.key)))}
        {tool('< >', '行内代码', (ed) => ed.action(callCommand(toggleInlineCodeCommand.key)))}
        {tool('• 列表', '无序列表', (ed) => ed.action(callCommand(toggleBulletListCommand.key)))}
        {tool('1. 列表', '有序列表', (ed) => ed.action(callCommand(toggleOrderedListCommand.key)))}
        {tool('☑ 任务', '任务列表', (ed) => ed.action(callCommand(toggleTaskListCommand.key)))}
        {tool('❝ 引用', '引用', (ed) => ed.action(callCommand(toggleBlockquoteCommand.key)))}
        {tool('代码块', '代码块', (ed) => ed.action(callCommand(createCodeBlockCommand.key)))}
        {tool('分割线', '分割线', (ed) => ed.action(callCommand(insertHrCommand.key)))}
        {tool('↶', '撤销', (ed) => ed.action(callCommand(undoCommand.key)))}
        {tool('↷', '重做', (ed) => ed.action(callCommand(redoCommand.key)))}
      </div>
      <div className="chalkline-editor-surface">
        <div ref={containerRef} />
        {empty && !focused && (
          <div className="chalkline-editor-placeholder" aria-hidden="true">
            {placeholderRef.current}
          </div>
        )}
      </div>
    </div>
  )
}