// 控制台国际化入口（docs/tech.md「国际化（i18n）」、docs/modules/console.md「界面语言」）。
// 语言是用户属性：登录用户由服务端 user_preferences.locale 决定（跨设备生效、用户之间互不影响），
// 未登录时按 localStorage → 浏览器语言 → 默认简体中文 的顺序兜底。
// 词条按页面 / 领域分命名空间存放于 locales/<语言>/<命名空间>.json；
// 缺词条时回退简体中文（fallbackLng），开发环境在启动与运行时告警。
import i18next from 'i18next'
import { initReactI18next } from 'react-i18next'
import dayjs from 'dayjs'
import 'dayjs/locale/en'
import 'dayjs/locale/zh-cn'
import type { Locale } from '../shared/types'

import zhCommon from './locales/zh-CN/common.json'
import zhNav from './locales/zh-CN/nav.json'
import zhAuth from './locales/zh-CN/auth.json'
import zhProfile from './locales/zh-CN/profile.json'
import zhProducts from './locales/zh-CN/products.json'
import zhIterations from './locales/zh-CN/iterations.json'
import zhTasks from './locales/zh-CN/tasks.json'
import zhGates from './locales/zh-CN/gates.json'
import zhConfig from './locales/zh-CN/config.json'
import zhAdmin from './locales/zh-CN/admin.json'
import zhEditor from './locales/zh-CN/editor.json'
import enCommon from './locales/en-US/common.json'
import enNav from './locales/en-US/nav.json'
import enAuth from './locales/en-US/auth.json'
import enProfile from './locales/en-US/profile.json'
import enProducts from './locales/en-US/products.json'
import enIterations from './locales/en-US/iterations.json'
import enTasks from './locales/en-US/tasks.json'
import enGates from './locales/en-US/gates.json'
import enConfig from './locales/en-US/config.json'
import enAdmin from './locales/en-US/admin.json'
import enEditor from './locales/en-US/editor.json'

/** 支持的界面语言（首批：简体中文 / English）。 */
export const SUPPORTED_LOCALES: Locale[] = ['zh-CN', 'en-US']

/** 默认界面语言：简体中文。 */
export const DEFAULT_LOCALE: Locale = 'zh-CN'

/** 未登录兜底语言在 localStorage 的键名。 */
export const LOCALE_STORAGE_KEY = 'chalkline.locale'

/** 词条命名空间：按页面 / 领域划分，避免单文件膨胀。 */
export const I18N_NAMESPACES = [
  'common',
  'nav',
  'auth',
  'profile',
  'products',
  'iterations',
  'tasks',
  'gates',
  'config',
  'admin',
  'editor',
] as const

export const resources = {
  'zh-CN': {
    common: zhCommon,
    nav: zhNav,
    auth: zhAuth,
    profile: zhProfile,
    products: zhProducts,
    iterations: zhIterations,
    tasks: zhTasks,
    gates: zhGates,
    config: zhConfig,
    admin: zhAdmin,
    editor: zhEditor,
  },
  'en-US': {
    common: enCommon,
    nav: enNav,
    auth: enAuth,
    profile: enProfile,
    products: enProducts,
    iterations: enIterations,
    tasks: enTasks,
    gates: enGates,
    config: enConfig,
    admin: enAdmin,
    editor: enEditor,
  },
} as const

export function isLocale(value: unknown): value is Locale {
  return value === 'zh-CN' || value === 'en-US'
}

/** 读取未登录兜底语言：localStorage → 浏览器语言（en* → en-US，其余简体中文）。 */
export function detectInitialLocale(): Locale {
  try {
    const stored = window.localStorage.getItem(LOCALE_STORAGE_KEY)
    if (isLocale(stored)) return stored
  } catch {
    // 存储不可用时忽略
  }
  const nav = typeof navigator !== 'undefined' ? navigator.language || '' : ''
  return nav.toLowerCase().startsWith('en') ? 'en-US' : DEFAULT_LOCALE
}

function flattenKeys(obj: Record<string, unknown>, prefix = ''): string[] {
  const out: string[] = []
  for (const [k, v] of Object.entries(obj)) {
    const path = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      out.push(...flattenKeys(v as Record<string, unknown>, path))
    } else {
      out.push(path)
    }
  }
  return out
}

/** 开发环境校验 zh-CN / en-US 词条 key 完全对齐，不一致时告警（运行时不阻断）。 */
export function warnLocaleParity(): void {
  if (!import.meta.env.DEV) return
  for (const ns of I18N_NAMESPACES) {
    const zhKeys = new Set(flattenKeys(resources['zh-CN'][ns] as Record<string, unknown>))
    const enKeys = new Set(flattenKeys(resources['en-US'][ns] as Record<string, unknown>))
    const missingInEn = [...zhKeys].filter((k) => !enKeys.has(k))
    const missingInZh = [...enKeys].filter((k) => !zhKeys.has(k))
    if (missingInEn.length > 0) {
      console.warn(`[i18n] en-US/${ns} 缺少词条: ${missingInEn.join(', ')}`)
    }
    if (missingInZh.length > 0) {
      console.warn(`[i18n] zh-CN/${ns} 缺少词条: ${missingInZh.join(', ')}`)
    }
  }
}

export const i18n = i18next.createInstance()

void i18n.use(initReactI18next).init({
  resources,
  lng: detectInitialLocale(),
  fallbackLng: DEFAULT_LOCALE,
  supportedLngs: SUPPORTED_LOCALES,
  ns: [...I18N_NAMESPACES],
  defaultNS: 'common',
  interpolation: { escapeValue: false },
  returnEmptyString: false,
  returnNull: false,
  saveMissing: import.meta.env.DEV,
  missingKeyHandler: (lngs, ns, key) => {
    console.warn(`[i18n] 缺少词条 ${ns}:${key}（${lngs.join(' / ')}）`)
  },
  parseMissingKeyHandler: (key) => {
    // 中英均缺词条时展示 key 末段，避免界面出现完整命名空间路径；开发环境已由 missingKeyHandler 告警。
    const idx = key.lastIndexOf('.')
    return idx >= 0 ? key.slice(idx + 1) : key
  },
})

/** 当前界面语言（归一化为受支持的 Locale）。 */
export function currentLocale(): Locale {
  return isLocale(i18n.language) ? i18n.language : DEFAULT_LOCALE
}

function titleFor(locale: Locale): string {
  const res = resources[locale]?.common?.app?.consoleTitle
  return res ?? resources['zh-CN'].common.app.consoleTitle
}

/** 应用界面语言：i18n、dayjs、<html lang>、页面标题同步切换；默认写入 localStorage 作为未登录兜底。 */
export function applyLocale(locale: Locale, opts: { persist?: boolean } = {}): void {
  void i18n.changeLanguage(locale)
  dayjs.locale(locale === 'en-US' ? 'en' : 'zh-cn')
  document.documentElement.lang = locale
  document.title = titleFor(locale)
  if (opts.persist !== false) {
    try {
      window.localStorage.setItem(LOCALE_STORAGE_KEY, locale)
    } catch {
      // 存储不可用时忽略
    }
  }
}

/** 清除未登录兜底语言（登出时调用，避免上一个用户的语言影响下一个用户）。 */
export function clearStoredLocale(): void {
  try {
    window.localStorage.removeItem(LOCALE_STORAGE_KEY)
  } catch {
    // 存储不可用时忽略
  }
}

/** 登出后回到浏览器语言 / 默认中文，不写入 localStorage。 */
export function resetLocaleAfterLogout(): Locale {
  clearStoredLocale()
  const next = detectInitialLocale()
  applyLocale(next, { persist: false })
  return next
}

// 模块加载即应用初始语言：dayjs、<html lang> 与标题在首屏渲染前就位。
applyLocale(currentLocale(), { persist: false })
warnLocaleParity()
