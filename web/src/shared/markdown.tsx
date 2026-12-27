// Markdown 渲染：成果物 inline 内容按 Markdown 展示（console.md「材料是
// 引用不是内容」——inline 材料即 Markdown 文本）。项目无全局 CSS，样式
// 以 antd Typography token 为基准内联实现，保持与控制台视觉一致。
//
// 注意：react-markdown 默认只解析 CommonMark，GFM 表格 / 删除线 / 任务列表
// 需要 remark-gfm 插件，否则 `| a | b |` 会原样输出成竖线文本。
//
// ` ```mermaid ` 代码块由 mermaid 懒加载渲染为 SVG（流程图 / 时序图 / 状态图等），
// 渲染失败或加载中回退为源码文本。mermaid 使用包内预构建 ESM 作为静态资源按需加载，
// 不进入 Vite/Rollup 打包图，避免低配构建机上模块过多导致构建内存溢出与超时。
import { Typography } from 'antd'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import mermaidUrl from 'mermaid/dist/mermaid.min.js?url'
import { useEffect, useId, useState } from 'react'
import type { CSSProperties, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { i18n } from '../i18n'

const HEADING_SIZES: Record<number, number> = { 1: 20, 2: 17, 3: 15, 4: 14, 5: 13, 6: 13 }

const styles: Record<string, CSSProperties> = {
  p: { margin: '0 0 8px', lineHeight: 1.75 },
  h1: { margin: '16px 0 8px', fontWeight: 600 },
  h2: { margin: '16px 0 8px', fontWeight: 600 },
  h3: { margin: '12px 0 6px', fontWeight: 600 },
  h4: { margin: '12px 0 6px', fontWeight: 600 },
  h5: { margin: '12px 0 6px', fontWeight: 600 },
  h6: { margin: '12px 0 6px', fontWeight: 600 },
  ul: { margin: '0 0 8px', paddingLeft: 22 },
  ol: { margin: '0 0 8px', paddingLeft: 26 },
  li: { margin: '2px 0' },
  blockquote: {
    margin: '8px 0',
    padding: '4px 12px',
    borderLeft: '3px solid #d46b08',
    background: '#fff7e6',
    borderRadius: 2,
    color: '#595959',
  },
  code: {
    background: 'rgba(0, 0, 0, 0.06)',
    padding: '2px 5px',
    borderRadius: 4,
    fontSize: '0.9em',
    fontFamily:
      "ui-monospace, SFMono-Regular, 'SF Mono', Menlo, Consolas, 'Liberation Mono', monospace",
  },
  pre: {
    margin: '8px 0',
    padding: 12,
    background: '#f6f8fa',
    border: '1px solid #eaeef2',
    borderRadius: 6,
    overflowX: 'auto',
  },
  // 表格不能用 display:block —— 那会破坏列宽计算与 border-collapse；
  // 横向滚动交给外层包装 div（见 Markdown 的 table 渲染）。
  table: { borderCollapse: 'collapse', width: '100%', fontSize: 13 },
  tableWrap: { margin: '8px 0', overflowX: 'auto' },
  th: { border: '1px solid #e8e8e8', padding: '6px 12px', background: '#fafafa', fontWeight: 600 },
  td: { border: '1px solid #e8e8e8', padding: '6px 12px' },
  hr: { border: 0, borderTop: '1px solid #e8e8e8', margin: '12px 0' },
  a: { color: '#1677ff' },
  img: { maxWidth: '100%' },
  mermaid: { margin: '8px 0', overflowX: 'auto', textAlign: 'center' },
}

/** 从 React 节点树中提取纯文本（code 块的子节点通常是字符串或字符串数组）。 */
function toText(node: ReactNode): string {
  if (typeof node === 'string' || typeof node === 'number') return String(node)
  if (Array.isArray(node)) return node.map(toText).join('')
  return ''
}

/** 若 `pre` 的子节点是 ```mermaid 代码块，返回其源码；否则返回 null。 */
function mermaidSourceOf(children: ReactNode): string | null {
  const child = Array.isArray(children) ? children[0] : children
  const props = (child as { props?: { className?: string; children?: ReactNode } } | null)?.props
  if (!props || typeof props.className !== 'string') return null
  if (!props.className.split(/\s+/).includes('language-mermaid')) return null
  return toText(props.children)
}

interface MermaidApi {
  initialize: (config: Record<string, unknown>) => void
  render: (id: string, text: string) => Promise<{ svg: string }>
}

let mermaidLoader: Promise<MermaidApi> | null = null

function loadMermaid(): Promise<MermaidApi> {
  if (!mermaidLoader) {
    mermaidLoader = new Promise<MermaidApi>((resolve, reject) => {
      const api = (window as unknown as { mermaid?: MermaidApi }).mermaid
      const ready = (m: MermaidApi) => {
        m.initialize({ startOnLoad: false, securityLevel: 'strict', theme: 'default' })
        resolve(m)
      }
      if (api) {
        ready(api)
        return
      }
      const script = document.createElement('script')
      script.src = mermaidUrl
      script.async = true
      script.onload = () => {
        const loaded = (window as unknown as { mermaid?: MermaidApi }).mermaid
        if (loaded) ready(loaded)
        else reject(new Error(i18n.t('common:markdown.mermaidLoadFailed')))
      }
      script.onerror = () => reject(new Error(i18n.t('common:markdown.mermaidLoadFailed')))
      document.head.appendChild(script)
    })
  }
  return mermaidLoader
}

/** Mermaid 代码块渲染：懒加载 mermaid 生成 SVG；加载中或解析失败时展示源码。 */
function MermaidChart({ code, fallback }: { code: string; fallback: ReactNode }) {
  const [svg, setSvg] = useState<string | null>(null)
  const [failed, setFailed] = useState(false)
  // useId 可能含冒号等字符，mermaid 会把它用作 DOM id，需清洗。
  const id = `mermaid-${useId().replace(/[^a-zA-Z0-9_-]/g, '')}`

  useEffect(() => {
    let cancelled = false
    setFailed(false)
    setSvg(null)
    loadMermaid()
      .then((mermaid) => mermaid.render(id, code))
      .then((result) => {
        if (!cancelled) setSvg(result.svg)
      })
      .catch(() => {
        if (!cancelled) setFailed(true)
      })
    return () => {
      cancelled = true
    }
  }, [code, id])

  if (failed || !svg) return <>{fallback}</>
  return <div style={styles.mermaid} dangerouslySetInnerHTML={{ __html: svg }} />
}

/** GFM 列对齐（HTML 的 align 含 char，CSS 无此值，需收窄）。 */
function alignToCss(align?: string): 'left' | 'center' | 'right' | undefined {
  return align === 'center' || align === 'right' || align === 'left' ? align : undefined
}

/** Markdown 块级渲染（成果物详情、长文内容）。 */
export function Markdown({ text }: { text: string }) {
  return (
    <div className="chalkline-md">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          h1: ({ children }) => <h1 style={{ ...styles.h1, fontSize: HEADING_SIZES[1] }}>{children}</h1>,
          h2: ({ children }) => <h2 style={{ ...styles.h2, fontSize: HEADING_SIZES[2] }}>{children}</h2>,
          h3: ({ children }) => <h3 style={{ ...styles.h3, fontSize: HEADING_SIZES[3] }}>{children}</h3>,
          h4: ({ children }) => <h4 style={{ ...styles.h4, fontSize: HEADING_SIZES[4] }}>{children}</h4>,
          h5: ({ children }) => <h5 style={{ ...styles.h5, fontSize: HEADING_SIZES[5] }}>{children}</h5>,
          h6: ({ children }) => <h6 style={{ ...styles.h6, fontSize: HEADING_SIZES[6] }}>{children}</h6>,
          p: ({ children }) => <p style={styles.p}>{children}</p>,
          ul: ({ children }) => <ul style={styles.ul}>{children}</ul>,
          ol: ({ children }) => <ol style={styles.ol}>{children}</ol>,
          li: ({ children }) => <li style={styles.li}>{children}</li>,
          blockquote: ({ children }) => <blockquote style={styles.blockquote}>{children}</blockquote>,
          code: ({ className, children }) => {
            // 带 language- 类名的是代码块内层 code；无类名为行内 code。
            if (className) {
              return <code className={className}>{children}</code>
            }
            return <code style={styles.code}>{children}</code>
          },
          pre: ({ children }) => {
            const mermaidSource = mermaidSourceOf(children)
            if (mermaidSource !== null) {
              return (
                <MermaidChart
                  code={mermaidSource}
                  fallback={<pre style={styles.pre}>{children}</pre>}
                />
              )
            }
            return <pre style={styles.pre}>{children}</pre>
          },
          table: ({ children }) => (
            <div style={styles.tableWrap}>
              <table style={styles.table}>{children}</table>
            </div>
          ),
          th: ({ children, align }) => (
            <th style={{ ...styles.th, textAlign: alignToCss(align) ?? 'left' }}>{children}</th>
          ),
          td: ({ children, align }) => (
            <td style={{ ...styles.td, textAlign: alignToCss(align) }}>{children}</td>
          ),
          tr: ({ children }) => <tr>{children}</tr>,
          hr: () => <hr style={styles.hr} />,
          a: ({ href, children }) => (
            <a href={href} target="_blank" rel="noreferrer" style={styles.a}>
              {children}
            </a>
          ),
          img: ({ src, alt }) => <img src={src} alt={alt ?? ''} style={styles.img} />,
        }}
      >
        {text}
      </ReactMarkdown>
    </div>
  )
}

/** Markdown 单行摘要（列表行内展示，纯文本截断，不渲染块级元素）。 */
export function MarkdownInlineSummary({ text, max = 80 }: { text: string; max?: number }) {
  const { t } = useTranslation('common')
  const plain = text
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`([^`]*)`/g, '$1')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[#>*_~|-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
  return (
    <Typography.Text ellipsis style={{ maxWidth: 360 }}>
      {plain.length > max ? `${plain.slice(0, max)}…` : plain || t('markdown.empty')}
    </Typography.Text>
  )
}
