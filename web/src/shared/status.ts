// 展示元数据：状态 / 类型 → 稳定 code、语义色与词条 key。不做权限判定，仅渲染。
// 服务端只返回稳定 code，前端按 code 取当前语言的文案（docs/tech.md「国际化（i18n）」）。
import dayjs from 'dayjs'
import utc from 'dayjs/plugin/utc'
import timezone from 'dayjs/plugin/timezone'
import type { TFunction } from 'i18next'
import { i18n } from '../i18n'

dayjs.extend(utc)
dayjs.extend(timezone)

/** 当前用户的个人 IANA 时区；空串 = 跟随浏览器本地时区（未设置 / 未登录）。 */
let displayTimezone = ''

/** 设置全站绝对时间的展示时区（由 useDisplayTimezone 在登录后同步）。 */
export function setDisplayTimezone(tz: string): void {
  displayTimezone = tz || ''
  // 同步 dayjs 默认时区：antd / rc-picker 的 getNow() 用 dayjs().tz() 取当前时间，
  // 让带时刻的日期时间选择器初始面板与「此刻」也落在用户时区；空串时重置为浏览器本地时区。
  if (displayTimezone) dayjs.tz.setDefault(displayTimezone)
  else dayjs.tz.setDefault()
}

/** 供带时刻的日期时间选择器使用：把选中的壁钟时间按当前用户时区解释为对应时刻。 */
export function toUserTimezoneSelection(d: dayjs.Dayjs): dayjs.Dayjs {
  if (!displayTimezone) return d
  return dayjs.tz(d.format('YYYY-MM-DD HH:mm:ss'), displayTimezone)
}

/** 把 RFC3339（UTC 存储）时间转到当前用户展示时区；未设置时沿用浏览器本地时区。 */
export function toUserTimezone(iso: string) {
  const d = dayjs(iso)
  return displayTimezone && d.isValid() ? d.tz(displayTimezone) : d
}

/** 当前时刻在当前用户展示时区的 dayjs 实例（未设置时区时沿用浏览器本地时区）。 */
export function nowInUserTimezone() {
  const d = dayjs()
  return displayTimezone && d.isValid() ? d.tz(displayTimezone) : d
}

/** 是否为纯日期串（YYYY-MM-DD，如计划起止日期）：日历日期不参与时区换算。 */
function isDateOnly(iso: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(iso)
}

export interface StatusMeta {
  labelKey: string
  color: string
}

export const nodeStatusMeta: Record<string, StatusMeta> = {
  pending: { labelKey: 'common:status.node.pending', color: 'default' },
  ready: { labelKey: 'common:status.node.ready', color: 'gold' },
  in_progress: { labelKey: 'common:status.node.in_progress', color: 'processing' },
  awaiting_review: { labelKey: 'common:status.node.awaiting_review', color: 'warning' },
  passed: { labelKey: 'common:status.node.passed', color: 'success' },
  rejected: { labelKey: 'common:status.node.rejected', color: 'error' },
}

/** 「当前节点」判定（workitem.NodeStatus.Actionable 的前端镜像）。 */
export const ACTIONABLE_STATUSES = new Set(['ready', 'in_progress', 'awaiting_review', 'rejected'])

export const taskStatusMeta: Record<string, StatusMeta> = {
  draft: { labelKey: 'common:status.task.draft', color: 'warning' },
  open: { labelKey: 'common:status.task.open', color: 'processing' },
  done: { labelKey: 'common:status.task.done', color: 'success' },
  cancelled: { labelKey: 'common:status.task.cancelled', color: 'default' },
}

export const iterationStatusMeta: Record<string, StatusMeta> = {
  planned: { labelKey: 'common:status.iteration.planned', color: 'default' },
  active: { labelKey: 'common:status.iteration.active', color: 'processing' },
  closed: { labelKey: 'common:status.iteration.closed', color: 'success' },
  cancelled: { labelKey: 'common:status.iteration.cancelled', color: 'default' },
}

export const priorityMeta: Record<string, StatusMeta> = {
  low: { labelKey: 'common:status.priority.low', color: 'default' },
  normal: { labelKey: 'common:status.priority.normal', color: 'blue' },
  high: { labelKey: 'common:status.priority.high', color: 'orange' },
  urgent: { labelKey: 'common:status.priority.urgent', color: 'red' },
}

export const taskKindMeta: Record<string, StatusMeta> = {
  research: { labelKey: 'common:status.taskKind.research', color: 'purple' },
  design: { labelKey: 'common:status.taskKind.design', color: 'geekblue' },
  dev: { labelKey: 'common:status.taskKind.dev', color: 'blue' },
  test: { labelKey: 'common:status.taskKind.test', color: 'cyan' },
  ops: { labelKey: 'common:status.taskKind.ops', color: 'gold' },
  summary: { labelKey: 'common:status.taskKind.summary', color: 'green' },
  bug: { labelKey: 'common:status.taskKind.bug', color: 'red' },
}

export const memberRoleMeta: Record<string, StatusMeta> = {
  owner: { labelKey: 'common:status.memberRole.owner', color: 'purple' },
  member: { labelKey: 'common:status.memberRole.member', color: 'blue' },
  guest: { labelKey: 'common:status.memberRole.guest', color: 'default' },
}

export const nextActionStatusMeta: Record<string, StatusMeta> = {
  ready: { labelKey: 'common:status.nextAction.ready', color: 'gold' },
  in_progress: { labelKey: 'common:status.nextAction.in_progress', color: 'processing' },
  awaiting_review: { labelKey: 'common:status.nextAction.awaiting_review', color: 'warning' },
  blocked: { labelKey: 'common:status.nextAction.blocked', color: 'error' },
  done: { labelKey: 'common:status.nextAction.done', color: 'success' },
}

/** 按展示元数据取当前语言的标签；未知 code 原样返回，保证接口新增枚举时界面仍可读。 */
export function metaLabel(t: TFunction, meta: Record<string, StatusMeta>, code?: string): string {
  if (!code) return '—'
  const m = meta[code]
  return m ? t(m.labelKey) : code
}

/** RFC3339（UTC 存储）→ 当前用户时区展示（tech.md 约束 7；未设置时沿用浏览器本地时区）。 */
export function fmtTime(iso?: string): string {
  if (!iso) return '—'
  const d = toUserTimezone(iso)
  return d.isValid() ? d.format('YYYY-MM-DD HH:mm') : iso
}

/** 纯日期（YYYY-MM-DD）直接按日历日展示；带时刻的时间戳按当前用户时区取日期。 */
export function fmtDate(iso?: string): string {
  if (!iso) return '—'
  if (isDateOnly(iso)) return iso
  const d = toUserTimezone(iso)
  return d.isValid() ? d.format('YYYY-MM-DD') : iso
}

/** 用户展示名：显示名（用户名）；无显示名时仅用户名。全站用户位置统一用此格式。 */
export function userLabel(u: { displayName?: string; username: string }): string {
  return u.displayName
    ? i18n.t('common:user.label', { displayName: u.displayName, username: u.username })
    : u.username
}

/** userId → 展示名映射（userLabel 格式）。 */
export function memberNameMap(
  members: { userId: string; displayName?: string; username: string }[],
): Record<string, string> {
  const m: Record<string, string> = {}
  for (const mem of members) m[mem.userId] = userLabel(mem)
  return m
}

/** 按映射取用户展示名；查不到（成员已移除等）给「未知用户」，不露出内部 ID。 */
export function memberNameOf(names: Record<string, string>, userId?: string): string {
  return userId ? (names[userId] ?? i18n.t('common:user.unknown')) : '—'
}

/** 内置材料类型候选项（接口失败时兜底）；中文 / 英文文案在 common 词条。 */
export const ARTIFACT_KINDS: { value: string; labelKey: string }[] = [
  { value: 'research_report', labelKey: 'common:artifact.kind.research_report' },
  { value: 'tech_spike', labelKey: 'common:artifact.kind.tech_spike' },
  { value: 'spec', labelKey: 'common:artifact.kind.spec' },
  { value: 'requirement_clarification', labelKey: 'common:artifact.kind.requirement_clarification' },
  { value: 'design', labelKey: 'common:artifact.kind.design' },
  { value: 'test_plan', labelKey: 'common:artifact.kind.test_plan' },
  { value: 'test_cases', labelKey: 'common:artifact.kind.test_cases' },
  { value: 'test_execution', labelKey: 'common:artifact.kind.test_execution' },
  { value: 'test_report', labelKey: 'common:artifact.kind.test_report' },
  { value: 'pr', labelKey: 'common:artifact.kind.pr' },
  { value: 'summary', labelKey: 'common:artifact.kind.summary' },
  { value: 'meeting_minutes', labelKey: 'common:artifact.kind.meeting_minutes' },
  { value: 'intermediate_doc', labelKey: 'common:artifact.kind.intermediate_doc' },
  { value: 'pre_review', labelKey: 'common:artifact.kind.pre_review' },
  { value: 'file', labelKey: 'common:artifact.kind.file' },
]

/** 材料类型文案：内置 key 走词条（跟随界面语言），自定义类型回退服务端 label。 */
export function artifactKindLabel(t: TFunction, key: string, fallbackLabel?: string): string {
  return t(`common:artifact.kind.${key}`, { defaultValue: fallbackLabel ?? key })
}

/** 台账型材料（workitem.ArtifactKind.Multi）：同节点可多份，提交为追加而非替换。 */
export const MULTI_ARTIFACT_KINDS = new Set(['meeting_minutes', 'intermediate_doc'])

/** 材料来源（workitem.ArtifactProvider）。 */
export const ARTIFACT_PROVIDERS: { value: string; label: string }[] = [
  { value: 'git', label: 'git' },
  { value: 'svn', label: 'svn' },
  { value: 'outline', label: 'outline' },
  { value: 'redmine', label: 'redmine' },
  { value: 'file', label: 'file' },
  { value: 'url', label: 'url' },
  { value: 'inline', label: 'inline' },
]

export const TASK_KINDS = Object.keys(taskKindMeta)
export const PRIORITIES = ['low', 'normal', 'high', 'urgent']
export const MEMBER_ROLES = ['owner', 'member', 'guest']
