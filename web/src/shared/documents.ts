// 文档全屏展示页（评审投屏用）的上下文与路由构造。
// 独立页面不带侧栏与顶栏，深链可刷新：路由携带工作项范围、工作项 id 与材料 id，
// 页面重新拉取实例视图定位材料（含历史轮次归档版本），权限仍由后端判定。
export type DocumentScope = 'task' | 'iteration'

/** 文档来源上下文：某任务或某迭代的实例视图。 */
export interface DocumentViewContext {
  scope: DocumentScope
  workItemId: string
}

/** 文档全屏展示页路径；artifactId 为材料行 id（ArtifactRef.id）。 */
export function documentViewerPath(
  scope: DocumentScope,
  workItemId: string,
  artifactId: string,
): string {
  return `/documents/${scope}/${encodeURIComponent(workItemId)}/${encodeURIComponent(artifactId)}`
}

// ---- 独立编辑窗口（无控制台布局、可新标签页打开、保存后回写来源页） ----

/** 已有 inline 材料的编辑窗口路径。 */
export function artifactEditorPath(
  scope: DocumentScope,
  workItemId: string,
  artifactId: string,
): string {
  return `/editor/artifact/${scope}/${encodeURIComponent(workItemId)}/${encodeURIComponent(artifactId)}`
}

/**
 * 新建材料的草稿编辑窗口路径。
 * 编辑对象是本人暂存在服务端的材料草稿（按 节点 + 材料类型 定位），提交节点仍在原表单完成。
 */
export function artifactDraftEditorPath(
  scope: DocumentScope,
  workItemId: string,
  nodeId: string,
  kind: string,
): string {
  return `/editor/artifact-draft/${scope}/${encodeURIComponent(workItemId)}/${encodeURIComponent(nodeId)}/${encodeURIComponent(kind)}`
}

/** 任务描述的编辑窗口路径（直接写回任务字段）。 */
export function taskDescriptionEditorPath(taskId: string): string {
  return `/editor/task-description/${encodeURIComponent(taskId)}`
}

/** 未保存内容（新建实体说明等）的本地编辑会话窗口路径。 */
export function localEditorPath(sessionId: string): string {
  return `/editor/local/${encodeURIComponent(sessionId)}`
}

/** 以新标签页打开独立编辑窗口（由用户点击触发，浏览器才允许脚本关闭该窗口）。 */
export function openEditorWindow(path: string): void {
  window.open(path, '_blank')
}

/**
 * 需要先异步准备数据（如先暂存草稿）再打开编辑窗口时用：
 * 在点击事件里同步开空白窗口占位，准备完成后跳转，避免弹窗拦截。
 */
export function openBlankEditorWindow(): Window | null {
  return window.open('about:blank', '_blank')
}

export function navigateEditorWindow(win: Window | null, path: string): boolean {
  if (!win) return false
  win.location.href = path
  return true
}
