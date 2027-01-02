// 「当前节点」摘要与详情（两个组件）：
// - CurrentNodeSummary：迭代页「当前节点摘要」卡中的可点行——阶段名、状态、
//   成果物/评审计数、最新成果物标题、阻塞计数；点击进入节点详情页。
// - CurrentNodeDetail：节点详情页主体——阻塞提示、节点内成果物清单与评审意见；
//   台账列表 / 文件附件 / 历史轮次拆成独立卡片。按节点状态给出的操作按钮
//   （开始 / 录入并提交成果物 / 通过·驳回）：堆叠布局下放在「节点详情」卡片标题右侧；
//   传入 `tabs`（迭代节点详情页）时提到顶部概要卡、全局可见，主体拆成
//   「当前文档 / 任务 / 历史轮次」题签，弹窗挂在题签之外。
//   详情页只展示文档标题与元数据（含外部 provider 文档的直达链接）与三行摘要，
//   正文与编辑表单都在弹窗里，不就地渲染。
//
// 数据来源：实例视图（父组件已持有 wfQuery）与 next-action 阻塞项，均为服务端事实。
import { App, Button, Card, Modal, Popconfirm, Space, Tabs, Tag, Timeline, Typography } from 'antd'
import { useMemo, useState, type CSSProperties, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useQueryClient } from '@tanstack/react-query'
import { apiPost } from '../../shared/api'
import { artifactEditorPath, documentViewerPath, openEditorWindow, type DocumentViewContext } from '../../shared/documents'
import { Markdown } from '../../shared/markdown'
import { ACTIONABLE_STATUSES, fmtTime, memberNameOf, metaLabel, nodeStatusMeta } from '../../shared/status'
import { BlockerList } from '../../shared/ui'
import type {
  ApprovalHistoryView,
  ApprovalRecord,
  ArtifactRef,
  ArtifactVersionView,
  Blocker,
  NodeFileView,
  NodeOpResult,
  NodeStateView,
} from '../../shared/types'
import { ArtifactSubmitForm, canEditNodeArtifacts, useArtifactKindOptions } from './Artifacts'
import { NodeFilesPanel } from './NodeFiles'
import { ReviewActions } from './ReviewAction'

/** 按提交时间倒序（缺 createdAt 的视为最旧，保持稳定）。 */
function sortByTimeDesc(list: ArtifactRef[]): ArtifactRef[] {
  return [...list].sort((a, b) => {
    const ta = a.createdAt ? Date.parse(a.createdAt) : 0
    const tb = b.createdAt ? Date.parse(b.createdAt) : 0
    return tb - ta
  })
}

/** 外部 provider 的展示名（标题旁直链文案用）。 */
function providerLabel(provider: string): string {
  switch (provider) {
    case 'outline':
      return 'Outline'
    case 'git':
      return 'Git'
    case 'svn':
      return 'SVN'
    default:
      return provider
  }
}

/**
 * 文档标题与元数据：类型 / 来源 / 标题 / 外部 provider 文档直链 / 提交时间与提交人。
 * 链接就放在标题旁——「这篇文档在 Outline 的哪里」一眼可见，不必先进详情再找。
 */
function ArtifactMeta({ artifact, memberNames }: { artifact: ArtifactRef; memberNames?: Record<string, string> }) {
  const { labelOf } = useArtifactKindOptions()
  const { t } = useTranslation('gates')
  return (
    <Space wrap size={[8, 4]}>
      <Tag color="orange">{labelOf(artifact.kind)}</Tag>
      <Tag>{artifact.provider}</Tag>
      <Typography.Text strong>{artifact.title || artifact.externalPath || t('node.untitled')}</Typography.Text>
      {artifact.provider !== 'inline' && artifact.url && (
        <a href={artifact.url} target="_blank" rel="noreferrer">
          {t('node.openIn', { provider: providerLabel(artifact.provider) })}
        </a>
      )}
      {artifact.createdAt && (
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {fmtTime(artifact.createdAt)}
        </Typography.Text>
      )}
      {artifact.submittedBy && (
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {t('node.submittedBy', { name: memberNameOf(memberNames ?? {}, artifact.submittedBy) })}
        </Typography.Text>
      )}
    </Space>
  )
}

/** 文档正文（只在弹窗里渲染）：外部落点路径 + Markdown 正文 + 提交时点快照。 */
function ArtifactDocumentBody({ artifact }: { artifact: ArtifactRef }) {
  const { t } = useTranslation('gates')
  return (
    <Space direction="vertical" size={10} style={{ width: '100%' }}>
      {artifact.externalPath && <ExternalPathBar path={artifact.externalPath} url={artifact.url} />}
      {artifact.content ? (
        <div style={{ border: '1px solid #f0f0f0', borderRadius: 6, padding: '10px 14px' }}>
          <Markdown text={artifact.content} />
        </div>
      ) : (
        <Typography.Text type="secondary">
          {artifact.url ? t('node.externalBody') : t('node.noBody')}
        </Typography.Text>
      )}
      {artifact.snapshot && Object.keys(artifact.snapshot).length > 0 && (
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {t('node.snapshotInline', { snapshot: JSON.stringify(artifact.snapshot) })}
        </Typography.Text>
      )}
    </Space>
  )
}

/** 文档查看弹窗：标题与元数据在顶部（含 provider 直链），正文在下方。 */
export function ArtifactDocumentModal({
  artifact,
  memberNames,
  documentContext,
  onClose,
}: {
  artifact: ArtifactRef | null
  memberNames?: Record<string, string>
  /** 来源工作项：传入后提供「全屏展示」入口（新标签打开独立页面）。 */
  documentContext?: DocumentViewContext
  onClose: () => void
}) {
  const { labelOf } = useArtifactKindOptions()
  const { t } = useTranslation('gates')
  const fullscreenHref =
    artifact?.id && documentContext
      ? documentViewerPath(documentContext.scope, documentContext.workItemId, artifact.id)
      : undefined
  return (
    <Modal
      open={artifact !== null}
      title={artifact ? t('node.documentTitle', { title: artifact.title || labelOf(artifact.kind) }) : ''}
      onCancel={onClose}
      footer={null}
      width={760}
    >
      {artifact && (
        <Space direction="vertical" size={12} style={{ width: '100%' }}>
          <div
            style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8 }}
          >
            <ArtifactMeta artifact={artifact} memberNames={memberNames} />
            {fullscreenHref && (
              <Button
                size="small"
                href={fullscreenHref}
                target="_blank"
                rel="noreferrer"
                title={t('artifacts.openInNewTab')}
              >
                {t('artifacts.fullscreen')}
              </Button>
            )}
          </div>
          <ArtifactDocumentBody artifact={artifact} />
        </Space>
      )}
    </Modal>
  )
}

/**
 * 摘要预览：优先用摘要，留空则回退到正文。
 * 去掉空行并把换行折叠成空格——预览只有三行，硬回车会白占行高，
 * 交给宽度自动换行才能把三行填满。
 */
function artifactPreview(artifact: ArtifactRef): string {
  const raw = (artifact.summary?.trim() || artifact.content?.trim() || '').trim()
  if (!raw) return ''
  return raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== '')
    .join(' ')
    .replace(/[ \t]+/g, ' ')
}

const summaryStyle: CSSProperties = {
  marginTop: 4,
  fontSize: 12,
  color: '#8c8c8c',
  overflow: 'hidden',
  display: '-webkit-box',
  WebkitLineClamp: 3,
  WebkitBoxOrient: 'vertical',
}

/** 成果物清单行：标题与元数据，正文点「查看文档」在弹窗中看；可选三行摘要。 */
export function ArtifactRow({
  artifact,
  memberNames,
  extra,
  actions,
  showSummary = false,
  onView,
}: {
  artifact: ArtifactRef
  memberNames?: Record<string, string>
  extra?: ReactNode
  /** 展示在「查看文档」旁的附加操作（编辑等）。 */
  actions?: ReactNode
  showSummary?: boolean
  onView: () => void
}) {
  const { t } = useTranslation('gates')
  const preview = showSummary ? artifactPreview(artifact) : ''
  return (
    <div
      style={{
        display: 'flex',
        justifyContent: 'space-between',
        alignItems: 'flex-start',
        gap: 8,
        padding: '8px 12px',
        border: '1px solid #f0f0f0',
        borderRadius: 6,
      }}
    >
      <div style={{ flex: 1, minWidth: 0 }}>
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}>
          <ArtifactMeta artifact={artifact} memberNames={memberNames} />
          {extra}
        </div>
        {preview && <div style={summaryStyle}>{preview}</div>}
      </div>
      <Space size={0}>
        {actions}
        <Button size="small" type="link" onClick={onView}>
          {t('node.viewDocument')}
        </Button>
      </Space>
    </div>
  )
}

/**
 * 外部落点路径条：以面包屑形式展示材料在外部系统里的位置。
 * outline 是「迭代 / 节点 / 文档标题」，git/svn 是仓库内文件路径。
 */
function ExternalPathBar({ path, url }: { path: string; url?: string }) {
  const { t } = useTranslation('gates')
  const segments = path.split(' / ').filter((s) => s.trim() !== '')
  return (
    <div
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 6,
        flexWrap: 'wrap',
        background: '#fafafa',
        border: '1px solid #f0f0f0',
        borderRadius: 4,
        padding: '4px 8px',
        fontSize: 12,
      }}
    >
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        {t('node.externalPath')}
      </Typography.Text>
      {segments.map((seg, i) => (
        <span key={`${seg}-${i}`} style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
          {i > 0 && <Typography.Text type="secondary">/</Typography.Text>}
          <Typography.Text style={{ fontSize: 12 }}>{seg}</Typography.Text>
        </span>
      ))}
      {url && (
        <a href={url} target="_blank" rel="noreferrer" style={{ fontSize: 12 }}>
          {t('node.open')}
        </a>
      )}
    </div>
  )
}

/** 通用评审意见时间线（当前轮与历史归档轮共用）。 */
function ApprovalTimeline({
  approvals,
  memberNames,
}: {
  approvals: Array<Pick<ApprovalRecord, 'reviewerId' | 'decision' | 'comment' | 'createdAt'>>
  memberNames?: Record<string, string>
}) {
  const { t } = useTranslation('gates')
  return (
    <Timeline
      items={approvals.map((a, i) => ({
        key: `${a.reviewerId}-${i}`,
        color: a.decision === 'approve' ? 'green' : 'red',
        children: (
          <div>
            <Space size={6}>
              <Typography.Text strong>{memberNameOf(memberNames ?? {}, a.reviewerId)}</Typography.Text>
              <Tag color={a.decision === 'approve' ? 'green' : 'red'}>
                {a.decision === 'approve' ? t('approval.approve') : t('approval.reject')}
              </Tag>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {fmtTime(a.createdAt)}
              </Typography.Text>
            </Space>
            {a.comment && <div style={{ whiteSpace: 'pre-wrap' }}>{a.comment}</div>}
          </div>
        ),
      }))}
    />
  )
}

/** 某节点的评审意见时间线（历史成果物点选后一并展示）。 */
function NodeApprovals({
  approvals,
  nodeId,
  memberNames,
}: {
  approvals?: ApprovalRecord[]
  nodeId: string
  memberNames?: Record<string, string>
}) {
  const { t } = useTranslation('gates')
  const list = (approvals ?? []).filter((a) => a.nodeId === nodeId)
  if (list.length === 0) {
    return (
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        {t('node.noApprovals')}
      </Typography.Text>
    )
  }
  return <ApprovalTimeline approvals={list} memberNames={memberNames} />
}

export interface CurrentNodeSummaryProps {
  node: NodeStateView
  /** 本实例全部成果物（组件内按 nodeId 过滤）。 */
  artifacts?: ArtifactRef[]
  approvals?: ApprovalRecord[]
  blockers?: Blocker[]
  /** 点击进入节点详情页。 */
  onClick: () => void
}

/** 摘要行（迭代页「当前节点摘要」卡内）：整行可点，细节在节点详情页展示。 */
export function CurrentNodeSummary({
  node,
  artifacts,
  approvals,
  blockers,
  onClick,
}: CurrentNodeSummaryProps) {
  const mine = sortByTimeDesc((artifacts ?? []).filter((a) => a.nodeId === node.id))
  const { labelOf } = useArtifactKindOptions()
  const { t } = useTranslation('gates')
  const latest = mine[0]
  const approvalCount = (approvals ?? []).filter((a) => a.nodeId === node.id).length
  const meta = nodeStatusMeta[node.status]

  return (
    <div
      onClick={onClick}
      style={{
        cursor: 'pointer',
        padding: '8px 12px',
        borderRadius: 6,
        border: '1px solid #f0f0f0',
        display: 'flex',
        justifyContent: 'space-between',
        alignItems: 'center',
        gap: 8,
      }}
    >
      <Space wrap size={[8, 4]}>
        <Typography.Text strong>{node.name}</Typography.Text>
        <Tag color={meta?.color ?? 'default'}>{metaLabel(t, nodeStatusMeta, node.status)}</Tag>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {t('node.artifactsCount', { count: mine.length })}
          {approvalCount > 0 ? t('node.reviewCount', { count: approvalCount }) : ''}
          {node.enteredAt ? t('node.enteredInline', { time: fmtTime(node.enteredAt) }) : ''}
        </Typography.Text>
        {latest && (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {t('node.latest', { title: latest.title || labelOf(latest.kind) })}
          </Typography.Text>
        )}
        {blockers && blockers.length > 0 && (
          <Tag color="error">{t('node.blockedCount', { count: blockers.length })}</Tag>
        )}
      </Space>
      <Button
        size="small"
        type="link"
        onClick={(e) => {
          e.stopPropagation()
          onClick()
        }}
      >
        {t('node.viewDetail')}
      </Button>
    </div>
  )
}

// ---- 历史轮次：按提交轮次分组容器 ----

export interface ArtifactHistoryRound {
  key: string
  /** 轮次序号（从 1 起）；旧数据为 0。 */
  roundNo: number
  artifacts: ArtifactVersionView[]
  approvals: ApprovalHistoryView[]
  replacedAt?: string
  replacedBy?: string
  latestAt: number
}

/**
 * 把某节点的归档材料与归档审批按轮次分组：
 * - 新数据按 roundNo（缺失时回退 submissionId）稳定归组；
 * - 旧数据（roundNo=0 且无 submissionId）回退按 replaced_at / archived_at 粗分组
 *   （同一提交事务内 now() 一致）；
 * - 组按轮次倒序（最新轮次在前，第 N 轮、…、第 1 轮），组内文档按提交时间升序、审批按评审时间升序。
 */
export function buildArtifactHistoryRounds(
  nodeId: string,
  artifactHistory?: ArtifactVersionView[],
  approvalHistory?: ApprovalHistoryView[],
): ArtifactHistoryRound[] {
  const map = new Map<string, ArtifactHistoryRound>()
  const ensure = (key: string) => {
    let g = map.get(key)
    if (!g) {
      g = { key, roundNo: 0, artifacts: [], approvals: [], latestAt: 0 }
      map.set(key, g)
    }
    return g
  }
  const timeOf = (s?: string) => (s ? Date.parse(s) || 0 : 0)
  for (const h of artifactHistory ?? []) {
    if (h.nodeId !== nodeId) continue
    const key =
      h.roundNo && h.roundNo > 0
        ? `round:${h.roundNo}`
        : h.submissionId
          ? `sub:${h.submissionId}`
          : `legacy:${h.replacedAt ?? h.createdAt ?? ''}`
    const g = ensure(key)
    if (h.roundNo && h.roundNo > 0) g.roundNo = Math.max(g.roundNo, h.roundNo)
    g.artifacts.push(h)
    const t = timeOf(h.replacedAt ?? h.createdAt)
    if (t >= g.latestAt) {
      g.latestAt = t
      g.replacedAt = h.replacedAt
      g.replacedBy = h.replacedBy
    }
  }
  for (const a of approvalHistory ?? []) {
    if (a.nodeId !== nodeId) continue
    const key =
      a.roundNo && a.roundNo > 0
        ? `round:${a.roundNo}`
        : a.submissionId
          ? `sub:${a.submissionId}`
          : `legacy:${a.archivedAt ?? a.createdAt ?? ''}`
    const g = ensure(key)
    if (a.roundNo && a.roundNo > 0) g.roundNo = Math.max(g.roundNo, a.roundNo)
    g.approvals.push(a)
    const t = timeOf(a.archivedAt ?? a.createdAt)
    if (t > g.latestAt) g.latestAt = t
  }
  for (const g of map.values()) {
    g.artifacts.sort(
      (a, b) =>
        timeOf(a.createdAt ?? a.replacedAt) - timeOf(b.createdAt ?? b.replacedAt) ||
        a.kind.localeCompare(b.kind),
    )
    g.approvals.sort((a, b) => timeOf(a.createdAt) - timeOf(b.createdAt))
  }
  return [...map.values()].sort((a, b) => {
    if (a.roundNo > 0 && b.roundNo > 0 && a.roundNo !== b.roundNo) return b.roundNo - a.roundNo
    if (a.roundNo > 0 && b.roundNo === 0) return -1
    if (a.roundNo === 0 && b.roundNo > 0) return 1
    if (a.latestAt !== b.latestAt) return b.latestAt - a.latestAt
    return a.key.localeCompare(b.key)
  })
}

/** 历史轮次容器列表（迭代节点详情页与任务详情页共用）。 */
export function ArtifactHistoryRounds({
  nodeId,
  artifactHistory,
  approvalHistory,
  memberNames,
  onView,
  onCopy,
  copyingId,
}: {
  nodeId: string
  artifactHistory?: ArtifactVersionView[]
  approvalHistory?: ApprovalHistoryView[]
  memberNames?: Record<string, string>
  onView: (artifact: ArtifactRef) => void
  /** 传入后为每条历史文档显示「拷贝文档」（仅驳回节点由父组件传入）。 */
  onCopy?: (artifact: ArtifactRef) => void
  copyingId?: string | null
}) {
  const { t } = useTranslation('gates')
  const rounds = useMemo(
    () => buildArtifactHistoryRounds(nodeId, artifactHistory, approvalHistory),
    [nodeId, artifactHistory, approvalHistory],
  )
  if (rounds.length === 0) return null
  return (
    <Space direction="vertical" size={10} style={{ width: '100%' }}>
      {rounds.map((round) => (
        <div
          key={round.key}
          style={{ border: '1px solid #f0f0f0', borderRadius: 8, padding: '10px 12px' }}
        >
          <Space wrap size={[8, 4]} style={{ marginBottom: round.artifacts.length > 0 ? 8 : 0 }}>
            <Typography.Text strong>
              {round.roundNo > 0
                ? t('node.roundNo', { round: round.roundNo })
                : t('node.earlierRounds')}
            </Typography.Text>
            {round.approvals.length > 0 ? (
              <>
                {round.replacedAt && (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {t('node.archivedAt', { time: fmtTime(round.replacedAt) })}
                  </Typography.Text>
                )}
                <Tag color="blue">{t('node.reviewCountTag', { count: round.approvals.length })}</Tag>
              </>
            ) : (
              <>
                {round.replacedAt && (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {t('node.replacedAt', { time: fmtTime(round.replacedAt) })}
                  </Typography.Text>
                )}
                {round.replacedBy && (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {t('node.replacedBy', { name: memberNameOf(memberNames ?? {}, round.replacedBy) })}
                  </Typography.Text>
                )}
              </>
            )}
          </Space>
          {round.artifacts.length > 0 && (
            <Space direction="vertical" size={8} style={{ width: '100%' }}>
              {round.artifacts.map((h, i) => (
                <ArtifactRow
                  key={`${h.artifactId}-${i}`}
                  artifact={h}
                  memberNames={memberNames}
                  actions={
                    onCopy ? (
                      <Button
                        size="small"
                        type="link"
                        loading={!!h.id && copyingId === h.id}
                        onClick={() => onCopy(h)}
                      >
                        {t('node.copyDocument')}
                      </Button>
                    ) : undefined
                  }
                  onView={() => onView(h)}
                />
              ))}
            </Space>
          )}
          {round.approvals.length > 0 && (
            <div style={{ marginTop: round.artifacts.length > 0 ? 10 : 0 }}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {t('node.roundReviews')}
              </Typography.Text>
              <div style={{ marginTop: 6 }}>
                <ApprovalTimeline approvals={round.approvals} memberNames={memberNames} />
              </div>
            </div>
          )}
        </div>
      ))}
    </Space>
  )
}

export interface CurrentNodeDetailProps {
  scope: 'task' | 'iteration'
  workItemId: string
  node: NodeStateView
  /** 本实例全部成果物（组件内按 nodeId 过滤）。 */
  artifacts?: ArtifactRef[]
  approvals?: ApprovalRecord[]
  /** 本实例被替换下来的历史材料（组件内按 nodeId 过滤）。 */
  artifactHistory?: ArtifactVersionView[]
  /** 本实例被换版作废归档的评审意见（与 artifactHistory 同轮配对）。 */
  approvalHistory?: ApprovalHistoryView[]
  /** 本实例全部节点文件附件（组件内按 nodeId 过滤）。 */
  files?: NodeFileView[]
  blockers?: Blocker[]
  /** userId → 展示名（评审人与提交人显示用）。 */
  memberNames?: Record<string, string>
  /** 当前用户是否可修改该材料（作者 / 产品 owner / admin；后端同样强制校验）。 */
  canEditArtifact?: (artifact: ArtifactRef) => boolean
  /** 当前用户是否可推进节点 / 提交材料（服务端 permissions 下发；false 隐藏全部操作）。 */
  canEditWorkItem?: boolean
  /** 当前用户是否可执行门禁审批（false 隐藏通过 / 驳回按钮）。 */
  canApprove?: boolean
  /** 历史轮次前的自定义区块（如迭代节点详情页的「归属任务」）。 */
  beforeHistory?: ReactNode
  /** 开始节点动作（ready 状态时展示「开始阶段」按钮）。 */
  onStart?: () => void
  starting?: boolean
  /**
   * 传入后按题签布局（迭代节点详情页）：顶部概要（`header`）与节点操作固定展示，
   * 主体拆分「当前文档 / 任务 / 历史轮次」三个题签；不传时保持原有的堆叠区块布局。
   */
  tabs?: CurrentNodeDetailTabs
  onDone: () => void
}

/** 迭代节点详情页题签名（与路由下级路径一致：/doc、/tasks、/history）。 */
export type NodeDetailTab = 'doc' | 'tasks' | 'history'

export interface CurrentNodeDetailTabs {
  active: NodeDetailTab
  onChange: (tab: NodeDetailTab) => void
  /** 顶部概要（返回迭代页、节点名、状态、所属迭代与时间），始终展示在题签之外。 */
  header: ReactNode
  /** 「任务」题签内容（归属任务区块）。 */
  tasks: ReactNode
  /** 「当前文档」题签顶部的提醒（如归属任务未终结，附跳转到「任务」题签的文字链接）。 */
  docNotice?: ReactNode
}

/**
 * 节点详情（节点详情页主体）：
 * 自上而下：阻塞提示 → 节点操作（开始/提交/评审）→ 节点内成果物清单
 * （标题、元数据与三行摘要）+ 评审意见 → 历史轮次（按提交轮次分组的容器，
 * 组内列出该轮材料与当轮评审意见）。
 * 文档正文与编辑表单都在弹窗里，详情页不就地渲染正文。
 */
export function CurrentNodeDetail({
  scope,
  workItemId,
  node,
  artifacts,
  approvals,
  artifactHistory,
  approvalHistory,
  files,
  blockers,
  memberNames,
  canEditArtifact,
  canEditWorkItem = true,
  canApprove = true,
  beforeHistory,
  onStart,
  starting,
  tabs,
  onDone,
}: CurrentNodeDetailProps) {
  const { message } = App.useApp()
  const { t } = useTranslation('gates')
  const [viewing, setViewing] = useState<ArtifactRef | null>(null)
  const [editingArtifact, setEditingArtifact] = useState<ArtifactRef | null>(null)
  const [copyingId, setCopyingId] = useState<string | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  // AI 预评审：调平台 BYOK 模型生成 pre_review 材料（未配置时后端返回 503，消息直接展示）。
  const [aiBusy, setAiBusy] = useState(false)
  const [aiPreview, setAiPreview] = useState<string | null>(null)
  const queryClient = useQueryClient()

  // 只取本节点的成果物，按时间倒序（最新在前）。
  const mine = useMemo(
    () => sortByTimeDesc((artifacts ?? []).filter((a) => a.nodeId === node.id)),
    [artifacts, node.id],
  )
  const { multi: multiKinds } = useArtifactKindOptions()
  // 台账型（会议纪要等）不参与轮次，单独台账列表展示；其余为当前轮次单份文档。
  const roundDocs = useMemo(
    () => mine.filter((a) => !multiKinds.has(a.kind)),
    [mine, multiKinds],
  )
  const ledgerDocs = useMemo(
    () => mine.filter((a) => multiKinds.has(a.kind)),
    [mine, multiKinds],
  )

  // 历史轮次：按提交轮次分组（材料 + 该轮评审意见）是否为空。
  const hasHistory = useMemo(
    () =>
      (artifactHistory ?? []).some((a) => a.nodeId === node.id) ||
      (approvalHistory ?? []).some((a) => a.nodeId === node.id),
    [artifactHistory, approvalHistory, node.id],
  )

  const formMode = node.status === 'awaiting_review' ? 'attach' : 'submit'
  const editable = canEditNodeArtifacts(node.status, approvals, node.id)
  const closeForm = () => {
    setFormOpen(false)
    onDone()
  }
  /** 修改材料：inline 正文打开独立编辑窗口（保存即生效）；外部引用仍走弹窗改标题/摘要/外链。 */
  const editArtifact = (a: ArtifactRef) => {
    if (a.provider === 'inline' && a.id) {
      openEditorWindow(artifactEditorPath(scope, workItemId, a.id))
      return
    }
    setEditingArtifact(a)
  }

  /** 拷贝驳回轮次的归档文档为当前轮次的新材料（拷贝后可继续编辑）。 */
  const copyArtifact = async (a: ArtifactRef) => {
    if (!a.id) return
    setCopyingId(a.id)
    try {
      await apiPost<NodeOpResult>(`/${scope}s/${workItemId}/artifacts/${a.id}/copy`, {})
      message.success(t('node.copied'))
      await queryClient.invalidateQueries({
        queryKey: [scope === 'task' ? 'task-workflow' : 'iteration-workflow', workItemId],
      })
      onDone()
    } catch (err) {
      if (err instanceof Error) message.error(err.message)
    } finally {
      setCopyingId(null)
    }
  }

  /** AI 预评审：生成并挂接 pre_review 材料，随后刷新实例视图并预览报告正文。 */
  const runPreReview = async () => {
    setAiBusy(true)
    try {
      const res = await apiPost<{ content: string }>(
        `/${scope}s/${workItemId}/ai/pre-review`,
        { nodeId: node.id },
      )
      setAiPreview(res.content || t('node.aiEmptyReport'))
      await queryClient.invalidateQueries({
        queryKey: [scope === 'task' ? 'task-workflow' : 'iteration-workflow', workItemId],
      })
      onDone()
    } catch (err) {
      if (err instanceof Error) {
        // 未配置大模型时后端返回 503 LLM_NOT_CONFIGURED，消息已含管理员配置引导。
        Modal.error({ title: t('node.aiUnavailable'), content: err.message })
      }
    } finally {
      setAiBusy(false)
    }
  }

  const readOnly = !canEditWorkItem && !canApprove
  const canStart = node.status === 'ready' && canEditWorkItem && !!onStart
  const canSubmit =
    (node.status === 'in_progress' || node.status === 'rejected') && canEditWorkItem
  const canReview = node.status === 'awaiting_review' && (canApprove || canEditWorkItem)
  let actionHint: string | null = null
  if (readOnly) {
    actionHint = t('node.readOnlyHint')
  } else if (node.status === 'ready' && !canStart) {
    actionHint = t('node.notStartedHint')
  } else if (node.status === 'passed') {
    actionHint = t('node.passedHint')
  } else if (!ACTIONABLE_STATUSES.has(node.status) && node.status !== 'passed') {
    actionHint = t('node.notActionableHint')
  }

  const nodeActions = (
    <Space size={8} wrap>
      {canStart && onStart && (
        <Button type="primary" size="small" loading={starting} onClick={onStart}>
          {t('node.startStage')}
        </Button>
      )}
      {canSubmit && (
        <Button type="primary" size="small" onClick={() => setFormOpen(true)}>
          {t('node.submitArtifacts')}
        </Button>
      )}
      {node.status === 'awaiting_review' && (
        <>
          {canApprove && (
            <ReviewActions scope={scope} workItemId={workItemId} nodeId={node.id} onDone={onDone} />
          )}
          {canEditWorkItem && (
            <>
              <Button size="small" onClick={() => setFormOpen(true)}>
                {t('node.attachArtifacts')}
              </Button>
              <Popconfirm
                title={t('node.aiPreReviewConfirmTitle')}
                description={t('node.aiPreReviewConfirmDescription')}
                onConfirm={runPreReview}
              >
                <Button size="small" loading={aiBusy}>
                  {t('node.aiPreReview')}
                </Button>
              </Popconfirm>
            </>
          )}
        </>
      )}
    </Space>
  )

  const hasActions = canStart || canSubmit || canReview

  const docCard = (
    <Card title={t('node.detailTitle')} extra={!tabs && hasActions ? nodeActions : undefined}>
      <Space direction="vertical" size={14} style={{ width: '100%' }}>
        <BlockerList blockers={blockers} />
        {!tabs && actionHint && <Typography.Text type="secondary">{actionHint}</Typography.Text>}

        {/* 评审意见：与成果物列表同级的小节标题 */}
        <div>
          <Typography.Text strong>{t('node.reviewsTitle')}</Typography.Text>
          <div style={{ marginTop: 8 }}>
            <NodeApprovals approvals={approvals} nodeId={node.id} memberNames={memberNames} />
          </div>
        </div>

        {/* 节点成果物（单份类型，标题 + 三行摘要预览） */}
        <div>
          <Typography.Text strong>{t('node.artifactsTitle')}</Typography.Text>
          <div style={{ marginTop: 8 }}>
            {roundDocs.length === 0 ? (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {node.status === 'passed' ? t('node.noDocsPassed') : t('node.noDocsCurrent')}
              </Typography.Text>
            ) : (
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                {roundDocs.map((a, i) => (
                  <ArtifactRow
                    key={`${a.kind}-${i}`}
                    artifact={a}
                    memberNames={memberNames}
                    showSummary
                    actions={
                      editable && canEditArtifact?.(a) && a.id ? (
                        <Button size="small" type="link" onClick={() => editArtifact(a)}>
                          {t('common:action.edit')}
                        </Button>
                      ) : undefined
                    }
                    onView={() => setViewing(a)}
                  />
                ))}
              </Space>
            )}
          </div>
        </div>
      </Space>
    </Card>
  )

  // 台账列表：台账型（会议纪要等）不参与轮次，可随时修改
  const ledgerCard = (
    <Card title={t('node.ledgerTitle')}>
      <div style={{ marginTop: 8 }}>
        {ledgerDocs.length === 0 ? (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {t('node.noLedgerStage')}
          </Typography.Text>
        ) : (
          <Space direction="vertical" size={8} style={{ width: '100%' }}>
            {ledgerDocs.map((a, i) => (
              <ArtifactRow
                key={`${a.id ?? a.kind}-${i}`}
                artifact={a}
                memberNames={memberNames}
                showSummary
                actions={
                  canEditArtifact?.(a) && a.id ? (
                    <Button size="small" type="link" onClick={() => editArtifact(a)}>
                      {t('common:action.edit')}
                    </Button>
                  ) : undefined
                }
                onView={() => setViewing(a)}
              />
            ))}
          </Space>
        )}
      </div>
    </Card>
  )

  // 文件附件：台账型，不参与评审与门禁
  const filesCard = (
    <NodeFilesPanel
      scope={scope}
      workItemId={workItemId}
      nodeId={node.id}
      files={files}
      canUpload={canEditWorkItem}
      memberNames={memberNames}
      onChanged={onDone}
    />
  )

  // 历史轮次：按提交轮次分组容器，每轮同时列出该轮材料与评审意见。
  const historyCard = (
    <Card title={t('node.historyTitle')}>
      <div style={{ marginTop: 8 }}>
        {!hasHistory ? (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {t('node.noHistory')}
          </Typography.Text>
        ) : (
          <ArtifactHistoryRounds
            nodeId={node.id}
            artifactHistory={artifactHistory}
            approvalHistory={approvalHistory}
            memberNames={memberNames}
            onView={setViewing}
            onCopy={node.status === 'rejected' ? copyArtifact : undefined}
            copyingId={copyingId}
          />
        )}
      </div>
    </Card>
  )

  // 弹窗统一挂在题签之外：切换题签不卸载弹窗状态。
  const modals = (
    <>
      <ArtifactDocumentModal
        artifact={viewing}
        memberNames={memberNames}
        documentContext={{ scope, workItemId }}
        onClose={() => setViewing(null)}
      />

      {/* AI 预评审报告预览：已同时作为 pre_review 材料挂到节点，这里只做事后回看 */}
      <Modal
        open={aiPreview !== null}
        title={t('node.aiReportTitle', { node: node.name })}
        onCancel={() => setAiPreview(null)}
        footer={
          <Button onClick={() => setAiPreview(null)}>{t('common:action.close')}</Button>
        }
        width={760}
      >
        <div style={{ border: '1px solid #f0f0f0', borderRadius: 6, padding: '10px 14px' }}>
          <Markdown text={aiPreview ?? ''} />
        </div>
      </Modal>

      {/* 编辑文档：表单在弹窗里，节点详情页本身不展开编辑区 */}
      <Modal
        open={formOpen}
        title={
          formMode === 'attach'
            ? t('node.attachModalTitle', { node: node.name })
            : t('node.submitModalTitle', { node: node.name })
        }
        onCancel={() => setFormOpen(false)}
        footer={null}
        width={760}
        destroyOnHidden
      >
        <ArtifactSubmitForm
          scope={scope}
          workItemId={workItemId}
          nodeId={node.id}
          nodeTitle={node.name}
          mode={formMode}
          artifacts={artifacts}
          memberNames={memberNames}
          onDone={closeForm}
        />
      </Modal>

      {/* 修改已有材料：仅未通过审批且尚无审批记录，且操作者为作者 / 产品 owner / admin */}
      <Modal
        open={editingArtifact !== null}
        title={t('node.editModalTitle', { node: node.name })}
        onCancel={() => setEditingArtifact(null)}
        footer={null}
        width={760}
        destroyOnHidden
      >
        {editingArtifact && (
          <ArtifactSubmitForm
            scope={scope}
            workItemId={workItemId}
            nodeId={node.id}
            nodeTitle={node.name}
            mode="edit"
            editing={editingArtifact}
            artifacts={artifacts}
            memberNames={memberNames}
            onDone={() => {
              setEditingArtifact(null)
              onDone()
            }}
          />
        )}
      </Modal>
    </>
  )

  // 题签布局：顶部概要卡（含节点操作与只读 / 不可操作提示）固定，主体按题签拆分。
  if (tabs) {
    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
        <Card>
          <div
            style={{
              display: 'flex',
              flexWrap: 'wrap',
              alignItems: 'flex-start',
              justifyContent: 'space-between',
              gap: 12,
            }}
          >
            <Space direction="vertical" size={6} style={{ minWidth: 0 }}>
              {tabs.header}
            </Space>
            {hasActions && nodeActions}
          </div>
          {actionHint && (
            <Typography.Text type="secondary" style={{ display: 'block', marginTop: 8 }}>
              {actionHint}
            </Typography.Text>
          )}
        </Card>

        <Tabs
          activeKey={tabs.active}
          onChange={(key) => tabs.onChange(key as NodeDetailTab)}
          items={[
            {
              key: 'doc',
              label: t('node.tabs.doc'),
              children: (
                <Space direction="vertical" size={16} style={{ width: '100%' }}>
                  {tabs.docNotice}
                  {docCard}
                  {ledgerCard}
                  {filesCard}
                </Space>
              ),
            },
            { key: 'tasks', label: t('node.tabs.tasks'), children: tabs.tasks },
            { key: 'history', label: t('node.tabs.history'), children: historyCard },
          ]}
        />

        {modals}
      </div>
    )
  }

  return (
    <>
      {docCard}
      {ledgerCard}
      {filesCard}
      {beforeHistory}
      {historyCard}
      {modals}
    </>
  )
}
/** 判定节点是否处于「当前可操作」状态（与 ACTIONABLE_STATUSES 一致，供父组件筛选）。 */
export function isCurrentNode(node: NodeStateView): boolean {
  return ACTIONABLE_STATUSES.has(node.status)
}

export interface LedgerArtifactsListProps {
  artifacts?: ArtifactRef[]
  /** 用于展示台账条目所属步骤（任务详情跨节点汇总时传入）。 */
  nodes?: NodeStateView[]
  memberNames?: Record<string, string>
  canEdit?: (a: ArtifactRef) => boolean
  onEdit?: (a: ArtifactRef) => void
  onView: (a: ArtifactRef) => void
}

/** 台账列表：台账型文档不参与评审轮次，按条目展示，可随时修改。 */
export function LedgerArtifactsList({
  artifacts,
  nodes,
  memberNames,
  canEdit,
  onEdit,
  onView,
}: LedgerArtifactsListProps) {
  const { t } = useTranslation('gates')
  const { multi } = useArtifactKindOptions()
  const ledger = useMemo(
    () =>
      (artifacts ?? [])
        .filter((a) => multi.has(a.kind))
        .sort((a, b) => a.kind.localeCompare(b.kind) || (a.entryNo ?? 0) - (b.entryNo ?? 0)),
    [artifacts, multi],
  )
  if (ledger.length === 0) {
    return (
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        {t('node.noLedger')}
      </Typography.Text>
    )
  }
  const nodeName = (id: string) => (nodes ?? []).find((n) => n.id === id)?.name ?? id
  return (
    <Space direction="vertical" size={8} style={{ width: '100%' }}>
      {ledger.map((a, i) => (
        <ArtifactRow
          key={`${a.id ?? a.kind}-${i}`}
          artifact={a}
          memberNames={memberNames}
          showSummary
          extra={nodes && a.nodeId ? <Tag>{nodeName(a.nodeId)}</Tag> : undefined}
          actions={
            canEdit?.(a) && onEdit && a.id ? (
              <Button size="small" type="link" onClick={() => onEdit(a)}>
                {t('common:action.edit')}
              </Button>
            ) : undefined
          }
          onView={() => onView(a)}
        />
      ))}
    </Space>
  )
}
