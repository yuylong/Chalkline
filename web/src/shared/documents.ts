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
