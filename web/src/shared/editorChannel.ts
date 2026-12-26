// 独立编辑窗口与来源页之间的同源消息通道（BroadcastChannel）。
// 保存成功后由编辑窗口广播事件：来源页据此失效查询或回填表单字段。
// 普通保存不会触发 SSE 领域事件，所以需要这条主动通知。
import { useEffect, useRef } from 'react'
import type { DocumentScope } from './documents'
import type { ArtifactDraft } from './types'

export type EditorEvent =
  | { type: 'artifact-saved'; scope: DocumentScope; workItemId: string; artifactId: string }
  | {
      type: 'artifact-draft-saved'
      scope: DocumentScope
      workItemId: string
      nodeId: string
      kind: string
      draft?: ArtifactDraft
    }
  | { type: 'task-description-saved'; taskId: string }
  | { type: 'local-saved'; sessionId: string; content: string }

const CHANNEL_NAME = 'chalkline-document-editor'

let sender: BroadcastChannel | null = null

function channel(): BroadcastChannel | null {
  if (typeof BroadcastChannel === 'undefined') return null
  if (!sender) sender = new BroadcastChannel(CHANNEL_NAME)
  return sender
}

/** 广播一条编辑事件（同源的所有标签页 / 窗口均会收到）。 */
export function emitEditorEvent(ev: EditorEvent): void {
  channel()?.postMessage(ev)
}

/** 订阅编辑事件；组件卸载时自动断开。 */
export function useEditorEvents(handler: (ev: EditorEvent) => void): void {
  const ref = useRef(handler)
  ref.current = handler
  useEffect(() => {
    if (typeof BroadcastChannel === 'undefined') return
    const bc = new BroadcastChannel(CHANNEL_NAME)
    bc.onmessage = (msg) => {
      const ev = msg.data as EditorEvent | null
      if (ev && typeof ev.type === 'string') ref.current(ev)
    }
    return () => bc.close()
  }, [])
}
