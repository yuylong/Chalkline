// API 客户端：baseURL /api/v1、Cookie 会话、错误包络解析、401 跳登录。
// 会话令牌由服务端写入 HttpOnly Cookie（脚本不可读）；同源请求由浏览器自动携带，
// 刷新页面、关闭浏览器、重启机器后仍在有效期内保持登录。
import type { LoginResult, WhoamiView } from './types'

const BASE = '/api/v1'

// 清理旧版遗留在 localStorage 的会话令牌（新版本只认 HttpOnly Cookie，
// 避免历史 JWT 继续暴露在脚本可读的存储里）。
try {
  window.localStorage.removeItem('chalkline.session')
} catch {
  // 存储不可用时忽略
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
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'

  let res: Response
  try {
    res = await fetch(`${BASE}${path}`, {
      method,
      headers,
      // 会话 Cookie 同源自动携带；不使用跨域凭证。
      credentials: 'same-origin',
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
      if (!window.location.pathname.startsWith('/login')) window.location.assign('/login')
    }
    throw new ApiError(res.status, code, message, env?.error?.details)
  }
  return payload as T
}

/** 会话探测：已登录返回当前身份；未登录/过期（401）返回 null；网络或后端异常抛出。 */
export async function probeSession(): Promise<WhoamiView | null> {
  try {
    return await request<WhoamiView>('GET', '/auth/me', { noAuthRedirect: true })
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return null
    throw err
  }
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

/** multipart 上传（节点文件备份）：不设 Content-Type，由浏览器补边界。 */
export async function apiUpload<T>(path: string, form: FormData): Promise<T> {
  let res: Response
  try {
    res = await fetch(`${BASE}${path}`, {
      method: 'POST',
      body: form,
      credentials: 'same-origin',
      headers: { Accept: 'application/json' },
    })
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', '网络错误：无法连接服务器')
  }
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
    if (res.status === 401) {
      if (!window.location.pathname.startsWith('/login')) window.location.assign('/login')
    }
    throw new ApiError(res.status, code, message, env?.error?.details)
  }
  return payload as T
}

/** 登录：用户名密码换会话（服务端下发 HttpOnly Cookie）；失败返回 401 且不触发跳转。 */
export function apiLogin(username: string, password: string): Promise<LoginResult> {
  return request<LoginResult>('POST', '/auth/login', {
    body: { username, password },
    noAuthRedirect: true,
  })
}

let refreshDone = false

/**
 * 会话续期：每次打开控制台执行一次（Cookie 会话滑动过期，默认 30 天）。
 * 失败不阻断页面：401 由 request 统一跳登录，网络/503 时旧 Cookie 仍在有效期内。
 */
export function refreshSession(): Promise<void> {
  if (refreshDone) return Promise.resolve()
  refreshDone = true
  return request<{ expiry: string }>('POST', '/auth/refresh')
    .then(() => undefined)
    .catch(() => undefined)
}

/** 登出：服务端清除 HttpOnly Cookie。 */
export function apiLogout(): Promise<void> {
  return request<{ status: string }>('POST', '/auth/logout').then(() => undefined)
}
