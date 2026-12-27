// 语言上下文与全局联动：antd ConfigProvider、dayjs、<html lang> 随当前语言切换。
// 语言是用户属性：登录用户的语言偏好由服务端 user_preferences.locale 决定
// （见 shared/preferences.ts 的 useLocalePreference），登录后记住到 localStorage；
// 未登录 / 首次打开时按 localStorage（上次登录账号的语言）→ 浏览器语言 → 默认简体中文兜底。
import { App as AntdApp, ConfigProvider } from 'antd'
import antdEnUS from 'antd/locale/en_US'
import antdZhCN from 'antd/locale/zh_CN'
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import type { Locale } from '../shared/types'
import { applyLocale, currentLocale, i18n, isLocale } from './index'

interface I18nContextValue {
  locale: Locale
  /** 切换界面语言：默认写入 localStorage（未登录兜底）；服务端偏好由调用方 PATCH。 */
  setLocale: (locale: Locale, opts?: { persist?: boolean }) => void
}

const I18nContext = createContext<I18nContextValue | null>(null)

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(() => currentLocale())

  const setLocale = useCallback((next: Locale, opts?: { persist?: boolean }) => {
    setLocaleState(next)
    applyLocale(next, opts)
  }, [])

  // 外部直接调用 i18n.changeLanguage 时同步 Provider 状态（如登出重置语言）。
  useEffect(() => {
    const onChanged = (lng: string) => {
      if (isLocale(lng)) setLocaleState(lng)
    }
    i18n.on('languageChanged', onChanged)
    return () => {
      i18n.off('languageChanged', onChanged)
    }
  }, [])

  const value = useMemo(() => ({ locale, setLocale }), [locale, setLocale])

  return (
    <I18nContext.Provider value={value}>
      <ConfigProvider locale={locale === 'en-US' ? antdEnUS : antdZhCN}>
        <AntdApp>{children}</AntdApp>
      </ConfigProvider>
    </I18nContext.Provider>
  )
}

export function useI18nLocale(): I18nContextValue {
  const ctx = useContext(I18nContext)
  if (!ctx) throw new Error('useI18nLocale must be used within I18nProvider')
  return ctx
}
