// 未保存文档的本地编辑会话（新建任务 / 子任务说明等实体尚未创建的场景）。
// 实体还没有服务端记录，窗口只负责把内容编辑好并通过 BroadcastChannel 回填来源表单；
// 内容同时落在 localStorage，编辑窗口刷新或误关不会丢，过期会话在下次创建时清理。
const SESSION_PREFIX = 'chalkline.editor.session.'
const SESSION_TTL_MS = 7 * 24 * 60 * 60 * 1000

export interface LocalEditorSession {
  id: string
  /** 文档标题（如「任务描述」）。 */
  title?: string
  /** 所属上下文（如「新建任务 · 迭代 xxx」）。 */
  context?: string
  content: string
  updatedAt: string
}

function newId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

function sessionKey(id: string): string {
  return `${SESSION_PREFIX}${id}`
}

export function createLocalEditorSession(input: {
  content?: string
  title?: string
  context?: string
}): LocalEditorSession {
  const session: LocalEditorSession = {
    id: newId(),
    title: input.title,
    context: input.context,
    content: input.content ?? '',
    updatedAt: new Date().toISOString(),
  }
  try {
    cleanupLocalEditorSessions()
    window.localStorage.setItem(sessionKey(session.id), JSON.stringify(session))
  } catch {
    // 存储不可用时仍可在当前窗口中编辑并回填（刷新会丢，由使用方提示）
  }
  return session
}

export function readLocalEditorSession(id: string): LocalEditorSession | null {
  try {
    const raw = window.localStorage.getItem(sessionKey(id))
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<LocalEditorSession>
    if (!parsed || typeof parsed.content !== 'string') return null
    return {
      id,
      title: typeof parsed.title === 'string' ? parsed.title : undefined,
      context: typeof parsed.context === 'string' ? parsed.context : undefined,
      content: parsed.content,
      updatedAt: typeof parsed.updatedAt === 'string' ? parsed.updatedAt : new Date().toISOString(),
    }
  } catch {
    return null
  }
}

export function updateLocalEditorSession(
  id: string,
  patch: Partial<Pick<LocalEditorSession, 'title' | 'context' | 'content'>>,
): LocalEditorSession | null {
  const current = readLocalEditorSession(id)
  if (!current) return null
  const next: LocalEditorSession = {
    ...current,
    ...patch,
    updatedAt: new Date().toISOString(),
  }
  try {
    window.localStorage.setItem(sessionKey(id), JSON.stringify(next))
  } catch {
    // 忽略存储失败
  }
  return next
}

/** 清理过期会话（默认 7 天）；在新建会话时顺带执行，避免无限堆积。 */
export function cleanupLocalEditorSessions(): void {
  try {
    const now = Date.now()
    const stale: string[] = []
    for (let i = 0; i < window.localStorage.length; i += 1) {
      const key = window.localStorage.key(i)
      if (!key || !key.startsWith(SESSION_PREFIX)) continue
      try {
        const parsed = JSON.parse(window.localStorage.getItem(key) ?? '') as { updatedAt?: string }
        const t = parsed.updatedAt ? Date.parse(parsed.updatedAt) : 0
        if (!t || now - t > SESSION_TTL_MS) stale.push(key)
      } catch {
        stale.push(key)
      }
    }
    for (const key of stale) window.localStorage.removeItem(key)
  } catch {
    // 忽略
  }
}
