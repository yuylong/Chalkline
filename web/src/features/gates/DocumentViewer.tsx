// 文档全屏展示页（路由 /documents/:scope/:workItemId/:artifactId）：
// 脱离控制台布局（无侧栏、无顶栏），整屏只展示一份文档正文，供评审投屏。
// 深链可刷新：按工作项拉取实例视图，在生效材料与历史轮次归档中按材料 id 定位；
// 权限仍由后端判定（非成员 404）。工具栏提供字号缩放、浏览器全屏、复制原文、
// 外部系统直链与返回来源页。
import { useQuery } from '@tanstack/react-query'
import { Alert, App, Button, Result, Space, Tag, Typography } from 'antd'
import { useEffect, useMemo, useState, type CSSProperties } from 'react'
import { useNavigate, useParams } from 'react-router'
import { apiGet } from '../../shared/api'
import type { DocumentScope } from '../../shared/documents'
import { Markdown } from '../../shared/markdown'
import { fmtTime, memberNameMap, memberNameOf } from '../../shared/status'
import { useArtifactKindOptions } from './Artifacts'
import { DetailError, PageLoading } from '../../shared/ui'
import type {
  ArtifactRef,
  ArtifactVersionView,
  InstanceView,
  IterationDetail,
  ListEnvelope,
  MemberView,
  TaskDetail,
} from '../../shared/types'

const SCALE_MIN = 0.8
const SCALE_MAX = 2
const SCALE_STEP = 0.15
const SCALE_START = 1.15

function providerLabel(provider: string): string {
  switch (provider) {
    case 'outline':
      return 'Outline'
    case 'git':
      return 'Git'
    case 'svn':
      return 'SVN'
    case 'redmine':
      return 'Redmine'
    default:
      return provider
  }
}

function roundScale(v: number): number {
  return Math.round(v * 100) / 100
}

interface LocatedArtifact {
  artifact: ArtifactRef
  archived: boolean
  version?: ArtifactVersionView
}

const fullPageCenter: CSSProperties = {
  height: '100vh',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  background: '#fff',
}

export default function DocumentViewerPage() {
  const { scope: rawScope, workItemId = '', artifactId = '' } = useParams()
  const navigate = useNavigate()
  const { message } = App.useApp()
  const validScope = rawScope === 'task' || rawScope === 'iteration'
  const scope: DocumentScope = rawScope === 'task' ? 'task' : 'iteration'
  const enabled = validScope && workItemId !== '' && artifactId !== ''
  const { labelOf } = useArtifactKindOptions()

  const [scale, setScale] = useState(SCALE_START)
  const [fullscreen, setFullscreen] = useState(false)

  // 查询键与详情页/审批弹窗一致，从控制台跳转时可复用缓存。
  const wfQuery = useQuery({
    queryKey: [scope === 'task' ? 'task-workflow' : 'iteration-workflow', workItemId],
    queryFn: () => apiGet<InstanceView>(`/${scope}s/${workItemId}/workflow`),
    enabled,
  })
  const itemQuery = useQuery({
    queryKey: [scope === 'task' ? 'task' : 'iteration', workItemId],
    queryFn: (): Promise<TaskDetail | IterationDetail> =>
      apiGet<TaskDetail | IterationDetail>(`/${scope}s/${workItemId}`),
    enabled,
  })
  const productId = itemQuery.data?.productId ?? ''
  const membersQuery = useQuery({
    queryKey: ['members', productId],
    queryFn: () => apiGet<ListEnvelope<MemberView>>(`/products/${productId}/members`),
    enabled: enabled && productId !== '',
  })
  const memberNames = memberNameMap(membersQuery.data?.items ?? [])

  // 生效材料优先；否则在历史轮次归档里找（归档版本的 id 即原材料行 id）。
  const located = useMemo<LocatedArtifact | null>(() => {
    const wf = wfQuery.data
    if (!wf) return null
    const current = (wf.artifacts ?? []).find((a) => a.id === artifactId)
    if (current) return { artifact: current, archived: false }
    const old = (wf.artifactHistory ?? []).find((a) => a.id === artifactId)
    if (old) return { artifact: old, archived: true, version: old }
    return null
  }, [wfQuery.data, artifactId])

  useEffect(() => {
    const sync = () => setFullscreen(document.fullscreenElement !== null)
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])

  // 标签页标题用文档标题，投屏时浏览器标签也更易辨认。
  useEffect(() => {
    if (!located) return
    const previous = document.title
    document.title = located.artifact.title || labelOf(located.artifact.kind) || '文档'
    return () => {
      document.title = previous
    }
  }, [located, labelOf])

  const adjustScale = (delta: number) => {
    setScale((s) => Math.min(SCALE_MAX, Math.max(SCALE_MIN, roundScale(s + delta))))
  }

  const toggleFullscreen = () => {
    if (document.fullscreenElement) {
      void document.exitFullscreen().catch(() => undefined)
      return
    }
    const root = document.documentElement
    if (!root.requestFullscreen) {
      message.warning('当前浏览器不支持网页全屏，可按 F11')
      return
    }
    void root.requestFullscreen().catch(() => message.warning('浏览器未允许全屏，可按 F11'))
  }

  const copyContent = () => {
    const content = located?.artifact.content
    if (!content) return
    const clip = navigator.clipboard
    if (!clip) {
      message.error('当前浏览器不支持剪贴板，请手动选择正文复制')
      return
    }
    void clip
      .writeText(content)
      .then(() => message.success('已复制原文'))
      .catch(() => message.error('复制失败，请手动选择正文复制'))
  }

  if (!validScope) {
    return (
      <div style={fullPageCenter}>
        <Result
          status="404"
          title="文档不存在或不可见"
          extra={
            <Button type="primary" href="/">
              返回控制台
            </Button>
          }
        />
      </div>
    )
  }
  if (wfQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={wfQuery.error} />
      </div>
    )
  }
  if (itemQuery.isError) {
    return (
      <div style={fullPageCenter}>
        <DetailError error={itemQuery.error} />
      </div>
    )
  }
  if (wfQuery.isPending || itemQuery.isPending || membersQuery.isLoading) {
    return (
      <div style={fullPageCenter}>
        <PageLoading tip="加载文档…" />
      </div>
    )
  }
  if (!located) {
    return (
      <div style={fullPageCenter}>
        <Result
          status="404"
          title="文档不存在或不可见"
          subTitle="材料可能已被替换归档，或你没有该产品的访问权限。"
          extra={
            <Button type="primary" href="/">
              返回控制台
            </Button>
          }
        />
      </div>
    )
  }

  const a = located.artifact
  const version = located.version
  const nodeName = wfQuery.data?.nodes.find((n) => n.id === a.nodeId)?.name ?? a.nodeId
  const nodeExists = wfQuery.data?.nodes.some((n) => n.id === a.nodeId) ?? false
  const backPath =
    scope === 'task'
      ? `/tasks/${workItemId}`
      : nodeExists
        ? `/iterations/${workItemId}/node/${a.nodeId}`
        : `/iterations/${workItemId}`
  const backLabel = scope === 'task' ? '返回任务' : '返回阶段'
  const item = itemQuery.data
  const itemLabel = item
    ? 'title' in item
      ? `${item.number} ${item.title}`
      : `${item.number} ${item.name}`
    : ''

  return (
    <div style={{ height: '100vh', display: 'flex', flexDirection: 'column', background: '#fff' }}>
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
        <Button size="small" type="text" onClick={() => navigate(backPath)}>
          ← {backLabel}
        </Button>
        <div style={{ flex: 1, minWidth: 160 }}>
          <Space size={[8, 4]} wrap>
            <Typography.Text strong style={{ fontSize: 15 }}>
              {a.title || a.externalPath || '（无标题文档）'}
            </Typography.Text>
            <Tag color="orange">{labelOf(a.kind)}</Tag>
            <Tag>{a.provider}</Tag>
            {located.archived && <Tag>历史版本</Tag>}
          </Space>
        </div>
        <Space size={6} wrap>
          <Button
            size="small"
            aria-label="缩小字号"
            onClick={() => adjustScale(-SCALE_STEP)}
            disabled={scale <= SCALE_MIN}
          >
            A-
          </Button>
          <Typography.Text
            type="secondary"
            style={{ fontSize: 12, width: 40, textAlign: 'center' }}
          >
            {Math.round(scale * 100)}%
          </Typography.Text>
          <Button
            size="small"
            aria-label="放大字号"
            onClick={() => adjustScale(SCALE_STEP)}
            disabled={scale >= SCALE_MAX}
          >
            A+
          </Button>
          {a.content && (
            <Button size="small" onClick={copyContent}>
              复制原文
            </Button>
          )}
          {a.url && a.provider !== 'inline' && (
            <Button size="small" href={a.url} target="_blank" rel="noreferrer">
              在 {providerLabel(a.provider)} 打开
            </Button>
          )}
          <Button
            size="small"
            type={fullscreen ? 'primary' : 'default'}
            onClick={toggleFullscreen}
          >
            {fullscreen ? '退出全屏' : '进入全屏'}
          </Button>
        </Space>
      </header>

      <main style={{ flex: 1, overflow: 'auto', background: '#fff' }}>
        <div
          style={
            {
              maxWidth: 1040,
              margin: '0 auto',
              padding: '28px 24px 96px',
              zoom: scale,
              fontSize: 16,
              lineHeight: 1.8,
            } as CSSProperties
          }
        >
          <Space wrap size={[12, 4]} style={{ marginBottom: 16 }}>
            <Typography.Text type="secondary" style={{ fontSize: 13 }}>
              {scope === 'task' ? '任务' : '迭代'}
              {itemLabel ? ` ${itemLabel}` : ''} · 阶段 {nodeName}
            </Typography.Text>
            {a.createdAt && (
              <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                提交于 {fmtTime(a.createdAt)}
              </Typography.Text>
            )}
            {a.submittedBy && (
              <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                提交人 {memberNameOf(memberNames, a.submittedBy)}
              </Typography.Text>
            )}
            {(a.entryNo ?? 0) > 1 ? <Tag>第 {a.entryNo} 份</Tag> : null}
            {version?.replacedAt && (
              <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                于 {fmtTime(version.replacedAt)} 被替换归档
              </Typography.Text>
            )}
          </Space>

          {a.externalPath && (
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                flexWrap: 'wrap',
                gap: 6,
                marginBottom: 20,
                padding: '6px 10px',
                background: '#fafafa',
                border: '1px solid #f0f0f0',
                borderRadius: 6,
              }}
            >
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                外部路径
              </Typography.Text>
              <Typography.Text style={{ fontSize: 13 }}>{a.externalPath}</Typography.Text>
              {a.url && (
                <a href={a.url} target="_blank" rel="noreferrer" style={{ fontSize: 12 }}>
                  打开
                </a>
              )}
            </div>
          )}

          {a.content ? (
            <Markdown text={a.content} />
          ) : (
            <Alert
              type="info"
              showIcon
              message="该文档的正文在外部系统"
              description={
                a.url ? (
                  <>
                    请打开外部链接查看：
                    <a href={a.url} target="_blank" rel="noreferrer">
                      {a.url}
                    </a>
                  </>
                ) : (
                  '没有正文内容（外部引用）。'
                )
              }
            />
          )}

          {a.snapshot && Object.keys(a.snapshot).length > 0 && (
            <details style={{ marginTop: 32, borderTop: '1px solid #f0f0f0', paddingTop: 12 }}>
              <summary style={{ cursor: 'pointer', fontSize: 12, color: '#8c8c8c' }}>
                提交时点快照
              </summary>
              <pre
                style={{
                  margin: '8px 0 0',
                  padding: 12,
                  background: '#fafafa',
                  borderRadius: 6,
                  fontSize: 12,
                  overflow: 'auto',
                }}
              >
                {JSON.stringify(a.snapshot, null, 2)}
              </pre>
            </details>
          )}
        </div>
      </main>
    </div>
  )
}
