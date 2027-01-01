// 个人界面偏好：界面语言、个人时区与迭代节点 / 任务列表的展示形式，服务端按用户保存（跨设备生效、用户之间互不影响）。
// 写入采用乐观更新：点击即切换，失败回滚并提示。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App } from 'antd'
import type { TFunction } from 'i18next'
import { useCallback, useEffect } from 'react'
import { useI18nLocale } from '../i18n/I18nProvider'
import { apiGet, apiPatch } from './api'
import { setDisplayTimezone } from './status'
import type { DisplayMode, Locale, UserPreferencesPatch, UserPreferencesView } from './types'

/** 默认值须与 store.DefaultUserPreferences 一致：简体中文、跟随系统默认时区、阶段卡片放行、任务纵向列表、邮件接收全部。 */
export const DEFAULT_PREFERENCES: UserPreferencesView = {
  locale: 'zh-CN',
  timezone: '',
  iterationNodeView: 'card',
  iterationTaskView: 'list',
  taskNodeView: 'card',
  taskSubtaskView: 'list',
  iterationNodeTaskView: 'list',
  recentProductIds: [],
  recentIterationIds: [],
  emailEventTypes: null,
}

/** 常用 IANA 时区（排在时区下拉前部，便于快速选择；后端以 time.LoadLocation 校验任意合法 IANA 时区）。 */
export const COMMON_TIMEZONE_VALUES: string[] = [
  'UTC',
  'Asia/Shanghai',
  'Asia/Hong_Kong',
  'Asia/Taipei',
  'Asia/Singapore',
  'Asia/Tokyo',
  'Asia/Seoul',
  'Asia/Kolkata',
  'Asia/Dubai',
  'Europe/London',
  'Europe/Berlin',
  'Europe/Paris',
  'Europe/Moscow',
  'America/New_York',
  'America/Chicago',
  'America/Denver',
  'America/Los_Angeles',
  'America/Sao_Paulo',
  'Australia/Sydney',
  'Pacific/Auckland',
]

/** 当前 UTC 偏移标注（如 UTC+08:00）；时区非法时返回空串。 */
function timezoneOffsetLabel(tz: string): string {
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone: tz,
      timeZoneName: 'longOffset' as Intl.DateTimeFormatOptions['timeZoneName'],
    }).formatToParts(new Date())
    const raw = parts.find((p) => p.type === 'timeZoneName')?.value ?? ''
    // longOffset 输出形如 GMT+08:00 / GMT-05:00 / GMT；统一为 UTC±HH:MM。
    if (raw === 'GMT' || raw === 'UTC') return 'UTC+00:00'
    if (raw.startsWith('GMT') || raw.startsWith('UTC')) return `UTC${raw.slice(3)}`
    return raw
  } catch {
    return ''
  }
}

function timezoneLabel(tz: string): string {
  const offset = timezoneOffsetLabel(tz)
  return offset ? `${tz} (${offset})` : tz
}

/** 浏览器支持的 IANA 时区全集（不支持 Intl.supportedValuesOf 或异常时返回空，由常用列表兜底）。 */
function supportedTimezoneValues(): string[] {
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] }
  if (typeof intl.supportedValuesOf !== 'function') return []
  try {
    return intl.supportedValuesOf('timeZone')
  } catch {
    return []
  }
}

let timezoneOptionCache: { value: string; label: string }[] | null = null

/** 时区下拉选项：常用时区在前，其余 IANA 时区按名称顺序补全（去重，标注当前 UTC 偏移）。 */
export function timezoneSelectOptions(): { value: string; label: string }[] {
  if (timezoneOptionCache) return timezoneOptionCache
  const seen = new Set<string>()
  const values: string[] = []
  for (const tz of [...COMMON_TIMEZONE_VALUES, ...supportedTimezoneValues()]) {
    if (seen.has(tz)) continue
    seen.add(tz)
    values.push(tz)
  }
  timezoneOptionCache = values.map((tz) => ({ value: tz, label: timezoneLabel(tz) }))
  return timezoneOptionCache
}

/** 邮件通知事件分组（与后端 app.notifyAudiences 的事件类型一致）。 */
export const NOTIFY_EVENT_CATEGORIES: { key: string; events: string[] }[] = [
  { key: 'node', events: ['node.started', 'node.ready', 'node.passed', 'node.rejected'] },
  { key: 'gate', events: ['gate.pending', 'gate.overdue', 'gate.escalated'] },
  { key: 'artifact', events: ['artifact.added'] },
  {
    key: 'task',
    events: ['task.assigned', 'task.cancel_requested', 'task.cancelled', 'task.cancel_rejected'],
  },
  { key: 'iteration', events: ['iteration.created', 'iteration.closed'] },
]

/** 全部可配置的邮件事件类型。 */
export const ALL_NOTIFY_EVENT_TYPES = NOTIFY_EVENT_CATEGORIES.flatMap((c) => c.events)

/** 最近查看列表上限，与服务端 app.MaxRecentViews 一致。 */
export const MAX_RECENT_VIEWS = 20

/** Segmented 选项：卡片 / 纵向列表（文案跟随界面语言）。 */
export function displayModeOptions(t: TFunction): { value: DisplayMode; label: string }[] {
  return [
    { value: 'card', label: t('common:displayMode.card') },
    { value: 'list', label: t('common:displayMode.list') },
  ]
}

export const PREF_KEY = ['preferences'] as const

/** 读取个人界面偏好并提供保存入口；未保存或读取失败时回退默认值。 */
export function useUserPreferences() {
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { data, isPending } = useQuery({
    queryKey: PREF_KEY,
    queryFn: () => apiGet<UserPreferencesView>('/preferences'),
    staleTime: 5 * 60 * 1000,
  })

  const mutation = useMutation({
    mutationFn: (patch: UserPreferencesPatch) => apiPatch<UserPreferencesView>('/preferences', patch),
    onMutate: async (patch) => {
      await queryClient.cancelQueries({ queryKey: PREF_KEY })
      const previous = queryClient.getQueryData<UserPreferencesView>(PREF_KEY) ?? DEFAULT_PREFERENCES
      queryClient.setQueryData<UserPreferencesView>(PREF_KEY, { ...previous, ...patch })
      return { previous }
    },
    onError: (err: Error, _patch, ctx) => {
      if (ctx?.previous) queryClient.setQueryData(PREF_KEY, ctx.previous)
      message.error(err.message)
    },
    onSuccess: (saved) => queryClient.setQueryData(PREF_KEY, saved),
  })

  return {
    prefs: { ...DEFAULT_PREFERENCES, ...data },
    /** 首次读取未完成：此时渲染骨架，避免按默认值闪错形态后又切换。 */
    loading: isPending,
    update: mutation.mutate,
  }
}

/**
 * 界面语言偏好（语言是用户属性，按人保存、跨设备生效、用户之间互不影响）。
 * - enabled 为 false 时不发起请求（未登录页面沿用本机记住的语言 / 浏览器语言）；
 * - 读到服务端偏好即应用其 locale 并写入 localStorage（记住当前账号语言），换账号登录后由新账号偏好覆盖；
 * - changeLocale 立即切换界面并乐观 PATCH；失败回滚并提示。
 */
export function useLocalePreference(enabled = true) {
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const { locale, setLocale } = useI18nLocale()
  const { data } = useQuery({
    queryKey: PREF_KEY,
    queryFn: () => apiGet<UserPreferencesView>('/preferences'),
    staleTime: 5 * 60 * 1000,
    enabled,
  })

  useEffect(() => {
    const serverLocale = data?.locale
    if (serverLocale && serverLocale !== locale) setLocale(serverLocale)
  }, [data?.locale, locale, setLocale])

  const changeLocale = useCallback(
    (next: Locale) => {
      if (next === locale) return
      void queryClient.cancelQueries({ queryKey: PREF_KEY })
      const previous = queryClient.getQueryData<UserPreferencesView>(PREF_KEY)
      setLocale(next)
      if (previous) queryClient.setQueryData<UserPreferencesView>(PREF_KEY, { ...previous, locale: next })
      void apiPatch<UserPreferencesView>('/preferences', { locale: next })
        .then((saved) => queryClient.setQueryData(PREF_KEY, saved))
        .catch((err: Error) => {
          if (previous) {
            queryClient.setQueryData(PREF_KEY, previous)
            setLocale(previous.locale)
          } else {
            setLocale(locale)
          }
          message.error(err.message)
        })
    },
    [locale, message, queryClient, setLocale],
  )

  return { locale, changeLocale }
}

/** 登录后同步当前用户的个人时区到全站绝对时间展示；未登录 / 登出时回退浏览器本地时区。 */
export function useDisplayTimezone(enabled = true) {
  const { data } = useQuery({
    queryKey: PREF_KEY,
    queryFn: () => apiGet<UserPreferencesView>('/preferences'),
    staleTime: 5 * 60 * 1000,
    enabled,
  })
  useEffect(() => {
    setDisplayTimezone(enabled ? (data?.timezone ?? '') : '')
    return () => setDisplayTimezone('')
  }, [enabled, data?.timezone])
}

export type RecentKind = 'product' | 'iteration'

/** 一条最近查看记录；一次可提交多条，合并为同一次 PATCH。 */
export interface RecentView {
  kind: RecentKind
  id: string
}

function bumpRecent(ids: string[], id: string): string[] {
  if (ids[0] === id) return ids
  return [id, ...ids.filter((x) => x !== id)].slice(0, MAX_RECENT_VIEWS)
}

/**
 * 最近查看的产品 / 迭代列表（含记录入口）。
 * 进入详情页即调用 `recordRecentViews`：新 id 提到最前，去重截断后静默 PATCH 落库（失败不打扰用户）。
 * 多条记录合并成一次 PATCH，避免并发响应互相覆盖。
 */
export function useRecentViews() {
  const queryClient = useQueryClient()
  const { data, isPending } = useQuery({
    queryKey: PREF_KEY,
    queryFn: () => apiGet<UserPreferencesView>('/preferences'),
    staleTime: 5 * 60 * 1000,
  })
  const prefs = { ...DEFAULT_PREFERENCES, ...data }

  const recordRecentViews = useCallback(
    (views: RecentView[]) => {
      if (isPending || views.length === 0) return
      const current = queryClient.getQueryData<UserPreferencesView>(PREF_KEY) ?? DEFAULT_PREFERENCES
      const currentProductIds = current.recentProductIds ?? []
      const currentIterationIds = current.recentIterationIds ?? []
      let nextProductIds = currentProductIds
      let nextIterationIds = currentIterationIds
      for (const v of views) {
        if (v.kind === 'product') nextProductIds = bumpRecent(nextProductIds, v.id)
        else nextIterationIds = bumpRecent(nextIterationIds, v.id)
      }
      const patch: UserPreferencesPatch = {}
      if (nextProductIds !== currentProductIds) patch.recentProductIds = nextProductIds
      if (nextIterationIds !== currentIterationIds) patch.recentIterationIds = nextIterationIds
      if (patch.recentProductIds === undefined && patch.recentIterationIds === undefined) return
      queryClient.setQueryData<UserPreferencesView>(PREF_KEY, { ...current, ...patch })
      void apiPatch<UserPreferencesView>('/preferences', patch)
        .then((saved) => queryClient.setQueryData(PREF_KEY, saved))
        .catch(() => undefined)
    },
    [isPending, queryClient],
  )

  const recordRecentView = useCallback(
    (kind: RecentKind, id: string) => recordRecentViews([{ kind, id }]),
    [recordRecentViews],
  )

  return {
    recentProductIds: prefs.recentProductIds ?? [],
    recentIterationIds: prefs.recentIterationIds ?? [],
    recordRecentView,
    recordRecentViews,
  }
}
