// 个人界面偏好：迭代节点与任务列表的展示形式，服务端按用户保存（跨设备生效）。
// 写入采用乐观更新：点击即切换，失败回滚并提示。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App } from 'antd'
import { apiGet, apiPatch } from './api'
import type { DisplayMode, UserPreferencesPatch, UserPreferencesView } from './types'

/** 默认值须与 store.DefaultUserPreferences 一致：阶段卡片放行，任务纵向列表。 */
export const DEFAULT_PREFERENCES: UserPreferencesView = {
  iterationNodeView: 'card',
  iterationTaskView: 'list',
  taskNodeView: 'card',
  taskSubtaskView: 'list',
}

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
