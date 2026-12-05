// API 客户端：baseURL /api/v1、JWT 头、错误包络解析、401 清 token 跳登录。
// 会话令牌持久化在 localStorage：刷新页面、关闭浏览器、重启机器后仍保持登录；
// 每次打开控制台静默调用 /auth/refresh 续期（滑动过期，默认 30 天）。
import type { LoginResult } from './types'

const BASE = '/api/v1'
const TOKEN_KEY = 'chalkline.session'
// 临近过期视为已失效：避免带着必然 401 的票进入首页。
const EXPIRY_SKEW_MS = 60_000

interface JwtPayload {
  exp?: number
}

/** 读取 JWT 的 exp（毫秒）；非 JWT 或解析失败返回 null。 */
function jwtExpiryMs(jwt: string): number | null {
  const parts = jwt.split('.')
  if (parts.length !== 3) return null
  try {
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/')
    const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4)
    const payload = JSON.parse(atob(padded)) as JwtPayload
    return typeof payload.exp === 'number' ? payload.exp * 1000 : null
  } catch {
    return null
  }
}

function loadPersistedToken(): string | null {
  try {
    const stored = window.localStorage.getItem(TOKEN_KEY)
    if (!stored) return null
    const expiry = jwtExpiryMs(stored)
    if (expiry === null || expiry <= Date.now() + EXPIRY_SKEW_MS) {
      window.localStorage.removeItem(TOKEN_KEY)
      return null
    }
    return stored
  } catch {
    return null // 隐私模式等存储不可用：退回仅内存态
  }
}

let token: string | null = loadPersistedToken()

/** 写入 / 清除会话令牌；同步持久化到 localStorage。 */
export function setToken(v: string | null): void {
  token = v
  try {
    if (v) window.localStorage.setItem(TOKEN_KEY, v)
    else window.localStorage.removeItem(TOKEN_KEY)
  } catch {
    // 存储不可用时仅保留内存态
  }
}

export function getToken(): string | null {
  return token
}

/** 统一错误：message 可直接展示（后端保证不泄露内部细节）。 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details?: Record<string, unknown>

  constructor(status: number, code: string, message: string, details?: Record<string, unknown>) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

function fallbackMessage(status: number): string {
  if (status === 503) return '后端未就绪，请稍后重试'
  if (status === 404) return '资源不存在或不可见'
  if (status === 403) return '没有执行该操作的权限'
  return `请求失败（HTTP ${status}）`
}

interface Envelope {
  error?: { code?: string; message?: string; details?: Record<string, unknown> }
}

interface RequestOptions {
  body?: unknown
  /** 登录接口自身返回 401 时不跳转，交由登录页展示错误。 */
  noAuthRedirect?: boolean
}

async function request<T>(method: string, path: string, opts: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'

  let res: Response
  try {
    res = await fetch(`${BASE}${path}`, {
      method,
      headers,
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    })
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', '网络错误：无法连接服务器')
  }

  if (res.status === 204) return undefined as T
  let payload: unknown = null
  try {
    payload = await res.json()
  } catch {
    payload = null
  }

  if (!res.ok) {
    const env = payload as Envelope | null
    const code = env?.error?.code ?? 'UNKNOWN'
    const message = env?.error?.message?.trim() || fallbackMessage(res.status)
    if (res.status === 401 && !opts.noAuthRedirect) {
      setToken(null)
      if (!window.location.pathname.startsWith('/login')) window.location.assign('/login')
    }
    throw new ApiError(res.status, code, message, env?.error?.details)
  }
  return payload as T
}

export function apiGet<T>(path: string): Promise<T> {
  return request<T>('GET', path)
}

export function apiPost<T>(path: string, body?: unknown): Promise<T> {
  return request<T>('POST', path, { body })
}

export function apiPatch<T>(path: string, body?: unknown): Promise<T> {
  return request<T>('PATCH', path, { body })
}

export function apiPut<T>(path: string, body?: unknown): Promise<T> {
  return request<T>('PUT', path, { body })
}

export function apiDelete<T>(path: string): Promise<T> {
  return request<T>('DELETE', path)
}

/** 登录：用户名密码换 JWT；失败返回 401 且不触发跳转。 */
export function apiLogin(username: string, password: string): Promise<LoginResult> {
  return request<LoginResult>('POST', '/auth/login', {
    body: { username, password },
    noAuthRedirect: true,
  })
}

let refreshDone = false

/**
 * 会话续期：把当前有效令牌换成新票，每次打开控制台执行一次（滑动保持登录）。
 * 401 由 request 统一清票并跳登录；网络或后端未就绪时保留仍在有效期内的旧票。
 */
export function refreshSession(): Promise<void> {
  if (!token || refreshDone) return Promise.resolve()
  refreshDone = true
  return request<{ token: string }>('POST', '/auth/refresh')
    .then((r) => setToken(r.token))
    .catch(() => undefined)
}
