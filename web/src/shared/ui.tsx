// 通用错误展示：后端 message 直接可展示；404 语义统一为「不存在或不可见」。
import { Alert, Result, Spin, Tag, Tooltip } from 'antd'
import { useLayoutEffect, useRef, useState } from 'react'
import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { i18n } from '../i18n'
import { ApiError } from './api'
import type { Blocker, ModuleView, TaskModuleView } from './types'

function asApiError(err: unknown): ApiError {
  return err instanceof ApiError
    ? err
    : new ApiError(0, 'UNKNOWN', err instanceof Error ? err.message : i18n.t('common:error.unknown'))
}

/** 列表/页面级错误横幅。 */
export function ApiErrorBanner({ error }: { error: unknown }) {
  const e = asApiError(error)
  return <Alert type="error" showIcon message={e.message} style={{ margin: 16 }} />
}

/** 详情页错误：按响应呈现（404/403/503），不泄露存在性。 */
export function DetailError({ error }: { error: unknown }) {
  const { t } = useTranslation('common')
  const e = asApiError(error)
  if (e.status === 404 || e.code === 'NOT_FOUND') {
    return <Result status="404" title={t('error.notFound')} subTitle={e.message} />
  }
  return <Result status="warning" title={t('error.loadFailed')} subTitle={e.message} />
}

export function PageLoading({ tip }: { tip?: string }) {
  const { t } = useTranslation('common')
  return (
    <div style={{ padding: 48, textAlign: 'center' }}>
      <Spin tip={tip ?? t('action.loading')} size="large" />
    </div>
  )
}

/** TreeSelect treeData 形状（模块树多选：建任务、编辑任务关联模块用）。 */
export function moduleTreeData(
  mods: ModuleView[],
): { title: string; value: string; children?: ReturnType<typeof moduleTreeData> }[] {
  return mods.map((m) => ({
    title: m.name,
    value: m.id,
    children: m.children?.length ? moduleTreeData(m.children) : undefined,
  }))
}

interface ModuleTagsProps {
  modules?: TaskModuleView[]
  /** 布局最大宽度（px）：容器宽度随内容变化时传固定上限，避免折叠后反复重算。 */
  maxWidth?: number
  style?: CSSProperties
  tagStyle?: CSSProperties
}

/** 任务关联模块：逐个标签单行展示，放不下时折叠为 +N，悬停可看其余模块。 */
export function ModuleTags({ modules, maxWidth, style, tagStyle }: ModuleTagsProps) {
  const mods = modules ?? []
  const wrapRef = useRef<HTMLDivElement>(null)
  const measureRef = useRef<HTMLDivElement>(null)
  const [visibleCount, setVisibleCount] = useState(mods.length)
  const modsKey = mods.map((m) => `${m.id}:${m.name}`).join('|')

  useLayoutEffect(() => {
    const wrap = wrapRef.current
    const measure = measureRef.current
    if (!wrap || !measure) return
    const recompute = () => {
      const width = maxWidth ?? wrap.clientWidth
      if (width <= 0) return
      const children = Array.from(measure.children) as HTMLElement[]
      if (children.length < 2) return
      const tagWidths = children.slice(0, -1).map((el) => el.getBoundingClientRect().width)
      const overflowWidth = children[children.length - 1].getBoundingClientRect().width
      const gap = 4
      const total = tagWidths.reduce((a, b) => a + b, 0) + gap * (tagWidths.length - 1)
      if (total <= width) {
        setVisibleCount(tagWidths.length)
        return
      }
      let used = 0
      let count = 0
      for (let i = 0; i < tagWidths.length; i++) {
        const next = used + (i > 0 ? gap : 0) + tagWidths[i]
        const remaining = tagWidths.length - (i + 1)
        if (remaining > 0 ? next + gap + overflowWidth <= width : next <= width) {
          used = next
          count = i + 1
        } else {
          break
        }
      }
      setVisibleCount(Math.max(1, Math.min(count, tagWidths.length - 1)))
    }
    recompute()
    const ro = new ResizeObserver(recompute)
    ro.observe(wrap)
    return () => ro.disconnect()
  }, [modsKey, maxWidth])

  if (mods.length === 0) return null
  const shown = mods.slice(0, Math.min(visibleCount, mods.length))
  const hidden = mods.slice(shown.length)
  const baseTagStyle: CSSProperties = {
    margin: 0,
    minWidth: 0,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    ...tagStyle,
  }
  return (
    <div
      ref={wrapRef}
      style={{
        position: 'relative',
        display: 'flex',
        alignItems: 'center',
        gap: 4,
        minWidth: 0,
        overflow: 'hidden',
        whiteSpace: 'nowrap',
        ...style,
      }}
    >
      {shown.map((m) => (
        <Tag key={m.id} title={m.path || m.name} style={{ ...baseTagStyle, flex: '0 1 auto' }}>
          {m.name}
        </Tag>
      ))}
      {hidden.length > 0 && (
        <Tooltip
          title={hidden.map((m) => (
            <div key={m.id}>{m.path || m.name}</div>
          ))}
        >
          <span style={{ display: 'inline-flex', flex: '0 0 auto' }}>
            <Tag style={{ ...baseTagStyle, flex: '0 0 auto' }}>+{hidden.length}</Tag>
          </span>
        </Tooltip>
      )}
      <div
        ref={measureRef}
        aria-hidden
        style={{
          position: 'absolute',
          top: 0,
          left: 0,
          display: 'flex',
          gap: 4,
          width: 'max-content',
          visibility: 'hidden',
          pointerEvents: 'none',
        }}
      >
        {mods.map((m) => (
          <Tag key={m.id} style={{ ...baseTagStyle, flex: '0 0 auto' }}>
            {m.name}
          </Tag>
        ))}
        <Tag style={{ ...baseTagStyle, flex: '0 0 auto' }}>+{mods.length}</Tag>
      </div>
    </div>
  )
}

/** next-action 返回的阻塞项明细（服务端事实，逐条处理）。 */
export function BlockerList({ blockers }: { blockers?: Blocker[] }) {
  if (!blockers || blockers.length === 0) return null
  return (
    <ul style={{ margin: '4px 0 8px', paddingLeft: 18, color: '#874d00' }}>
      {blockers.map((b, i) => (
        <li key={`${b.type}-${i}`}>{b.message}</li>
      ))}
    </ul>
  )
}
