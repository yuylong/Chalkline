// API 客户端：baseURL /api/v1、Cookie 会话、错误包络解析、401 跳登录。
// 会话令牌由服务端写入 HttpOnly Cookie（脚本不可读）；同源请求由浏览器自动携带，
// 刷新页面、关闭浏览器、重启机器后仍在有效期内保持登录。
import { i18n } from '../i18n'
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
  if (status === 503) return i18n.t('common:error.http503')
  if (status === 404) return i18n.t('common:error.http404')
  if (status === 403) return i18n.t('common:error.http403')
  return i18n.t('common:error.http', { status })
}

/**
 * 错误文案：简体中文下保留服务端具体 message（即中文说明）；
 * 其他语言优先按稳定错误码取本地化词条，未收录该 code 时回退服务端 message。
 */
function localizeByCode(code: string, serverMessage?: string): string {
  if (i18n.language !== 'zh-CN' && i18n.exists(`common:error.code.${code}`)) {
    return i18n.t(`common:error.code.${code}`)
  }
  return serverMessage || ''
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
    throw new ApiError(0, 'NETWORK_ERROR', i18n.t('common:error.network'))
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
    const message = localizeByCode(code, env?.error?.message?.trim()) || fallbackMessage(res.status)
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

export interface UploadOptions {
  /** 上传进度（0–100）。 */
  onProgress?: (percent: number) => void
  signal?: AbortSignal
}

/** multipart 上传（节点文件附件）：不设 Content-Type，由浏览器补边界；经 XHR 提供上传进度。 */
export function apiUpload<T>(path: string, form: FormData, opts: UploadOptions = {}): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `${BASE}${path}`)
    xhr.setRequestHeader('Accept', 'application/json')
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) {
        opts.onProgress?.(Math.min(100, Math.round((e.loaded / e.total) * 100)))
      }
    }
    xhr.onload = () => {
      let payload: unknown = null
      try {
        payload = xhr.responseText ? JSON.parse(xhr.responseText) : null
      } catch {
        payload = null
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        opts.onProgress?.(100)
        resolve(payload as T)
        return
      }
      const env = payload as Envelope | null
      const code = env?.error?.code ?? 'UNKNOWN'
      const message = localizeByCode(code, env?.error?.message?.trim()) || fallbackMessage(xhr.status)
      if (xhr.status === 401) {
        if (!window.location.pathname.startsWith('/login')) window.location.assign('/login')
      }
      reject(new ApiError(xhr.status, code, message, env?.error?.details))
    }
    xhr.onerror = () => reject(new ApiError(0, 'NETWORK_ERROR', i18n.t('common:error.network')))
    xhr.onabort = () => reject(new ApiError(0, 'ABORTED', i18n.t('common:error.aborted')))
    if (opts.signal) {
      if (opts.signal.aborted) {
        xhr.abort()
        return
      }
      opts.signal.addEventListener('abort', () => xhr.abort(), { once: true })
    }
    xhr.send(form)
  })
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
