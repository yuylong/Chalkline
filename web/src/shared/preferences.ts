// 个人界面偏好：迭代节点与任务列表的展示形式，服务端按用户保存（跨设备生效）。
// 写入采用乐观更新：点击即切换，失败回滚并提示。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App } from 'antd'
import { useCallback } from 'react'
import { apiGet, apiPatch } from './api'
import type { DisplayMode, UserPreferencesPatch, UserPreferencesView } from './types'

/** 默认值须与 store.DefaultUserPreferences 一致：阶段卡片放行，任务纵向列表。 */
export const DEFAULT_PREFERENCES: UserPreferencesView = {
  iterationNodeView: 'card',
  iterationTaskView: 'list',
  taskNodeView: 'card',
  taskSubtaskView: 'list',
  recentProductIds: [],
  recentIterationIds: [],
}

/** 最近查看列表上限，与服务端 app.MaxRecentViews 一致。 */
export const MAX_RECENT_VIEWS = 20

/** Segmented 选项：卡片 / 纵向列表。 */
export const DISPLAY_MODE_OPTIONS: { value: DisplayMode; label: string }[] = [
  { value: 'card', label: '卡片' },
  { value: 'list', label: '列表' },
]

const PREF_KEY = ['preferences'] as const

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

export type RecentKind = 'product' | 'iteration'

const RECENT_FIELD: Record<RecentKind, 'recentProductIds' | 'recentIterationIds'> = {
  product: 'recentProductIds',
  iteration: 'recentIterationIds',
}

/**
 * 最近查看的产品 / 迭代列表（含记录入口）。
 * 进入详情页即调用 `recordRecentView`：新 id 提到最前，去重截断后静默 PATCH 落库（失败不打扰用户）。
 */
export function useRecentViews() {
  const queryClient = useQueryClient()
  const { data, isPending } = useQuery({
    queryKey: PREF_KEY,
    queryFn: () => apiGet<UserPreferencesView>('/preferences'),
    staleTime: 5 * 60 * 1000,
  })
  const prefs = { ...DEFAULT_PREFERENCES, ...data }

  const recordRecentView = useCallback(
    (kind: RecentKind, id: string) => {
      if (isPending) return
      const field = RECENT_FIELD[kind]
      const current = queryClient.getQueryData<UserPreferencesView>(PREF_KEY) ?? DEFAULT_PREFERENCES
      const ids = current[field] ?? []
      if (ids[0] === id) return
      const nextIds = [id, ...ids.filter((x) => x !== id)].slice(0, MAX_RECENT_VIEWS)
      const next: UserPreferencesView =
        field === 'recentProductIds'
          ? { ...current, recentProductIds: nextIds }
          : { ...current, recentIterationIds: nextIds }
      queryClient.setQueryData<UserPreferencesView>(PREF_KEY, next)
      void apiPatch<UserPreferencesView>('/preferences', { [field]: nextIds })
        .then((saved) => queryClient.setQueryData(PREF_KEY, saved))
        .catch(() => undefined)
    },
    [isPending, queryClient],
  )

  return {
    recentProductIds: prefs.recentProductIds ?? [],
    recentIterationIds: prefs.recentIterationIds ?? [],
    recordRecentView,
  }
}
