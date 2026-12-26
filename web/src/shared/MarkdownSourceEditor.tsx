// Markdown 源码编辑器（CodeMirror 6），仅在窗口切到「源码模式」时按需懒加载。
// 语法高亮覆盖 Markdown 本身，以及代码块中的 C/C++、JavaScript/TypeScript（GFM 解析），
// 以及 JSON、Python、Go、Bash/Shell 等常见语言。
// 语言包只引入显式列表，不引入 @codemirror/language-data（150+ 语言包会拖垮低配构建）。
import { cppLanguage } from '@codemirror/lang-cpp'
import { goLanguage } from '@codemirror/lang-go'
import { jsonLanguage } from '@codemirror/lang-json'
import { pythonLanguage } from '@codemirror/lang-python'
import { shell } from '@codemirror/legacy-modes/mode/shell'
import {
  javascriptLanguage,
  jsxLanguage,
  tsxLanguage,
  typescriptLanguage,
} from '@codemirror/lang-javascript'
import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
import {
  bracketMatching,
  defaultHighlightStyle,
  indentOnInput,
  StreamLanguage,
  syntaxHighlighting,
  type Language,
} from '@codemirror/language'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { Compartment, EditorState } from '@codemirror/state'
import {
  drawSelection,
  dropCursor,
  EditorView,
  highlightActiveLine,
  highlightSpecialChars,
  keymap,
  lineNumbers,
} from '@codemirror/view'
import { useEffect, useRef } from 'react'

const shellLanguage = StreamLanguage.define(shell)

function codeLanguageFor(info: string): Language | null {
  const name = info.trim().toLowerCase().split(/\s+/)[0] ?? ''
  switch (name) {
    case 'c':
    case 'h':
    case 'cpp':
    case 'c++':
    case 'cc':
    case 'cxx':
    case 'hpp':
    case 'hh':
    case 'hxx':
      return cppLanguage
    case 'js':
    case 'javascript':
    case 'mjs':
    case 'cjs':
      return javascriptLanguage
    case 'jsx':
      return jsxLanguage
    case 'ts':
    case 'typescript':
      return typescriptLanguage
    case 'tsx':
      return tsxLanguage
    case 'json':
    case 'jsonc':
      return jsonLanguage
    case 'py':
    case 'python':
    case 'python3':
      return pythonLanguage
    case 'go':
    case 'golang':
      return goLanguage
    case 'bash':
    case 'sh':
    case 'shell':
    case 'zsh':
      return shellLanguage
    default:
      return null
  }
}

export default function MarkdownSourceEditor({
  value,
  onChange,
  readOnly = false,
}: {
  value: string
  onChange: (markdown: string) => void
  readOnly?: boolean
}) {
  const containerRef = useRef<HTMLDivElement>(null)
  const viewRef = useRef<EditorView | null>(null)
  const onChangeRef = useRef(onChange)
  onChangeRef.current = onChange
  const readOnlyRef = useRef(readOnly)
  readOnlyRef.current = readOnly
  const lastValueRef = useRef(value)
  const initialValueRef = useRef(value)
  const readonlyCompartment = useRef(new Compartment())

  useEffect(() => {
    const container = containerRef.current
    if (!container) return undefined
    const initialReadOnly = readOnlyRef.current
    const state = EditorState.create({
      doc: initialValueRef.current,
      extensions: [
        lineNumbers(),
        highlightActiveLine(),
        highlightSpecialChars(),
        history(),
        drawSelection(),
        dropCursor(),
        indentOnInput(),
        bracketMatching(),
        syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
        keymap.of([...defaultKeymap, ...historyKeymap, indentWithTab]),
        EditorView.lineWrapping,
        EditorView.updateListener.of((update) => {
          if (!update.docChanged) return
          const next = update.state.doc.toString()
          lastValueRef.current = next
          onChangeRef.current(next)
        }),
        readonlyCompartment.current.of([
          EditorState.readOnly.of(initialReadOnly),
          EditorView.editable.of(!initialReadOnly),
        ]),
        markdown({ base: markdownLanguage, codeLanguages: codeLanguageFor }),
      ],
    })
    const view = new EditorView({ state, parent: container })
    viewRef.current = view
    return () => {
      viewRef.current = null
      view.destroy()
    }
  }, [])

  useEffect(() => {
    if (value === lastValueRef.current) return
    lastValueRef.current = value
    const view = viewRef.current
    if (!view) return
    view.dispatch({
      changes: { from: 0, to: view.state.doc.length, insert: value },
    })
  }, [value])

  useEffect(() => {
    const view = viewRef.current
    if (!view) return
    view.dispatch({
      effects: readonlyCompartment.current.reconfigure([
        EditorState.readOnly.of(readOnly),
        EditorView.editable.of(!readOnly),
      ]),
    })
  }, [readOnly])

  return <div ref={containerRef} className="chalkline-source-editor" />
}
