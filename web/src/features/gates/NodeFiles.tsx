// 节点文件附件（台账型）：挂在迭代 / 任务的流程节点上，可多份、随时上传，
// 不参与评审与门禁判定（不变量 25）。上传 / 删除沿用挂材料权限，
// 下载沿用材料查看权限（后端强制校验）。
import {
  App,
  Button,
  Card,
  List,
  Modal,
  Popconfirm,
  Progress,
  Space,
  Tag,
  Typography,
  Upload,
} from 'antd'
import { useEffect, useRef, useState } from 'react'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { apiDelete, apiUpload } from '../../shared/api'
import { fmtTime, memberNameOf } from '../../shared/status'
import type { NodeFileView, NodeStateView } from '../../shared/types'

/** 单文件大小上限（与后端 CHALKLINE_FILE_MAX_BYTES 默认值 50 MiB 一致）。 */
export const NODE_FILE_MAX_BYTES = 50 * 1024 * 1024

function fmtSize(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

function UploadDragIcon() {
  return (
    <svg viewBox="0 0 48 48" width="44" height="44" aria-hidden="true">
      <path
        d="M24 28V17m0 0-4.5 4.5m4.5-4.5 4.5 4.5"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <path
        d="M13 35h22a7 7 0 0 0 1-13.94A10 10 0 0 0 16.2 18.3 8.5 8.5 0 0 0 13 35Z"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.5"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export type NodeFileUploader = (
  file: File,
  onProgress: (percent: number) => void,
) => Promise<void>

interface UploadItem {
  uid: number
  name: string
  size: number
  percent: number
  status: 'uploading' | 'done' | 'error'
  error?: string
}

/** 上传文件弹窗：可拖拽文件到框内，或点击「选择文件」打开文件对话框；列出文件与上传进度。 */
export function NodeFileUploadModal({
  open,
  onClose,
  uploadFile,
}: {
  open: boolean
  onClose: () => void
  uploadFile: NodeFileUploader
}) {
  const { message } = App.useApp()
  const { t } = useTranslation('gates')
  const [items, setItems] = useState<UploadItem[]>([])
  const nextUid = useRef(0)

  // 每次重新打开时清空上一轮的已完成列表；仍在进行的上传保留以便继续展示进度。
  useEffect(() => {
    if (open) {
      setItems((prev) =>
        prev.length === 0 || prev.some((it) => it.status === 'uploading') ? prev : [],
      )
    }
  }, [open])

  const patch = (uid: number, next: Partial<UploadItem>) => {
    setItems((prev) => prev.map((it) => (it.uid === uid ? { ...it, ...next } : it)))
  }

  const startUpload = (file: File) => {
    const uid = ++nextUid.current
    if (file.size > NODE_FILE_MAX_BYTES) {
      const error = t('files.tooLarge')
      message.error(t('files.tooLargeError', { name: file.name, error }))
      setItems((prev) => [
        ...prev,
        { uid, name: file.name, size: file.size, percent: 0, status: 'error', error },
      ])
      return
    }
    setItems((prev) => [
      ...prev,
      { uid, name: file.name, size: file.size, percent: 0, status: 'uploading' },
    ])
    uploadFile(file, (percent) => patch(uid, { percent }))
      .then(() => patch(uid, { percent: 100, status: 'done' }))
      .catch((err) =>
        patch(uid, { status: 'error', error: err instanceof Error ? err.message : t('files.uploadFailed') }),
      )
  }

  const hasFiles = items.length > 0

  return (
    <Modal open={open} title={t('files.uploadTitle')} footer={null} width={480} onCancel={onClose}>
      <Upload.Dragger
        name="file"
        showUploadList={false}
        multiple
        hasControlInside
        style={hasFiles ? { borderColor: '#52c41a', background: '#f6ffed' } : undefined}
        beforeUpload={(file) => {
          startUpload(file)
          return Upload.LIST_IGNORE
        }}
      >
        <div style={{ color: hasFiles ? '#52c41a' : '#1677ff', marginBottom: 8 }}>
          <UploadDragIcon />
        </div>
        <p className="ant-upload-text" style={{ marginBottom: 12 }}>
          {hasFiles ? t('files.dragMore') : t('files.dragHere')}
        </p>
        <Button type="primary">{t('files.chooseFile')}</Button>
        <p className="ant-upload-hint">{t('files.hint')}</p>
      </Upload.Dragger>
      {hasFiles && (
        <List
          size="small"
          bordered
          style={{ marginTop: 12, maxHeight: 240, overflowY: 'auto' }}
          dataSource={items}
          renderItem={(it) => (
            <List.Item>
              <div style={{ flex: 1, minWidth: 0 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <Typography.Text ellipsis style={{ fontSize: 13, flex: 1 }}>
                    {it.name}
                  </Typography.Text>
                  {it.status === 'done' && (
                    <Tag color="success" style={{ marginInlineEnd: 0 }}>
                      {t('files.uploaded')}
                    </Tag>
                  )}
                  {it.status === 'error' && (
                    <Tag color="error" style={{ marginInlineEnd: 0 }}>
                      {t('files.failed')}
                    </Tag>
                  )}
                </div>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {fmtSize(it.size)}
                  {it.status === 'uploading' ? t('files.uploading', { percent: it.percent }) : ''}
                </Typography.Text>
                {it.status === 'uploading' && (
                  <Progress
                    percent={it.percent}
                    size="small"
                    showInfo={false}
                    style={{ margin: '4px 0 0' }}
                  />
                )}
                {it.status === 'error' && it.error && (
                  <Typography.Text type="danger" style={{ fontSize: 12, display: 'block' }}>
                    {it.error}
                  </Typography.Text>
                )}
              </div>
            </List.Item>
          )}
        />
      )}
    </Modal>
  )
}

/** 上传文件的公共逻辑（组件内复用）：上传到指定节点，成功后刷新。 */
export function useNodeFileUpload(
  scope: 'task' | 'iteration',
  workItemId: string,
  nodeId: string,
  onChanged?: () => void,
) {
  const { message } = App.useApp()
  const { t } = useTranslation('gates')
  const uploadFile: NodeFileUploader = async (file, onProgress) => {
    const form = new FormData()
    form.append('nodeId', nodeId)
    form.append('file', file, file.name)
    try {
      await apiUpload(`/${scope}s/${workItemId}/files`, form, { onProgress })
      message.success(t('files.uploadedToast', { name: file.name }))
      onChanged?.()
    } catch (err) {
      const msg = err instanceof Error ? err.message : t('files.uploadFailed')
      message.error(t('files.uploadFailedToast', { name: file.name, message: msg }))
      throw err
    }
  }
  const remove = async (f: NodeFileView) => {
    try {
      await apiDelete(`/${scope}s/${workItemId}/files/${f.id}`)
      message.success(t('files.deleted'))
      onChanged?.()
    } catch (err) {
      message.error(err instanceof Error ? err.message : t('files.deleteFailed'))
    }
  }
  return { uploadFile, remove }
}

function nodeFileRow(
  t: TFunction,
  f: NodeFileView,
  canUpload: boolean,
  memberNames: Record<string, string>,
  remove: (f: NodeFileView) => void,
  nodeLabel?: string,
) {
  return (
    <List.Item
      actions={[
        f.downloadUrl ? (
          <a key="dl" href={f.downloadUrl}>
            {t('files.download')}
          </a>
        ) : null,
        canUpload ? (
          <Popconfirm key="del" title={t('files.deleteConfirm', { name: f.filename })} onConfirm={() => remove(f)}>
            <Button size="small" type="link" danger>
              {t('common:action.delete')}
            </Button>
          </Popconfirm>
        ) : null,
      ].filter(Boolean)}
    >
      <div style={{ display: 'flex', flexDirection: 'column', minWidth: 0 }}>
        <Space size={6} style={{ minWidth: 0 }}>
          <Typography.Text ellipsis style={{ fontSize: 13 }}>
            {f.filename}
          </Typography.Text>
          {nodeLabel && <Tag style={{ marginInlineEnd: 0 }}>{nodeLabel}</Tag>}
        </Space>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {fmtSize(f.sizeBytes)} · {memberNameOf(memberNames, f.uploadedBy)}
          {f.createdAt ? ` · ${fmtTime(f.createdAt)}` : ''}
        </Typography.Text>
      </div>
    </List.Item>
  )
}

export interface NodeFilesPanelProps {
  scope: 'task' | 'iteration'
  workItemId: string
  nodeId: string
  /** 本实例全部节点文件（组件内按 nodeId 过滤）。 */
  files?: NodeFileView[]
  canUpload: boolean
  memberNames?: Record<string, string>
  /** 上传 / 删除成功后刷新父级查询。 */
  onChanged?: () => void
}

export function NodeFilesPanel({
  scope,
  workItemId,
  nodeId,
  files,
  canUpload,
  memberNames,
  onChanged,
}: NodeFilesPanelProps) {
  const { t } = useTranslation('gates')
  const { uploadFile, remove } = useNodeFileUpload(scope, workItemId, nodeId, onChanged)
  const [uploadOpen, setUploadOpen] = useState(false)
  const mine = (files ?? [])
    .filter((f) => f.nodeId === nodeId)
    .sort((a, b) => (a.createdAt ?? '').localeCompare(b.createdAt ?? ''))

  return (
    <>
      <Card
        title={t('files.cardTitle')}
        extra={
          canUpload ? (
            <Button size="small" type="primary" onClick={() => setUploadOpen(true)}>
              {t('files.uploadTitle')}
            </Button>
          ) : undefined
        }
      >
        {mine.length === 0 ? (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {t('files.emptyNode')}
          </Typography.Text>
        ) : (
          <List
            size="small"
            bordered
            dataSource={mine}
            renderItem={(f) =>
              nodeFileRow(t, f, canUpload, memberNames ?? {}, (x) => void remove(x))
            }
          />
        )}
      </Card>
      {canUpload && (
        <NodeFileUploadModal
          open={uploadOpen}
          onClose={() => setUploadOpen(false)}
          uploadFile={uploadFile}
        />
      )}
    </>
  )
}

export interface TaskNodeFilesCardProps {
  workItemId: string
  /** 本实例全部节点文件（按上传时间汇总展示，带阶段标签）。 */
  files?: NodeFileView[]
  /** 流程节点（用于阶段名称标签）。 */
  nodes?: NodeStateView[]
  /** 上传目标节点（当前可操作节点）；为空时隐藏上传入口。 */
  uploadNodeId?: string
  canUpload: boolean
  memberNames?: Record<string, string>
  /** 上传 / 删除成功后刷新父级查询。 */
  onChanged?: () => void
}

/** 任务详情的文件附件框：汇总所有阶段文件，右上角一个上传按钮，行内标签标明所属阶段。 */
export function TaskNodeFilesCard({
  workItemId,
  files,
  nodes,
  uploadNodeId,
  canUpload,
  memberNames,
  onChanged,
}: TaskNodeFilesCardProps) {
  const { t } = useTranslation('gates')
  const uploadEnabled = canUpload && !!uploadNodeId
  const { uploadFile, remove } = useNodeFileUpload('task', workItemId, uploadNodeId ?? '', onChanged)
  const [uploadOpen, setUploadOpen] = useState(false)
  const all = [...(files ?? [])].sort((a, b) =>
    (a.createdAt ?? '').localeCompare(b.createdAt ?? '') || a.id.localeCompare(b.id),
  )
  const nodeName = (nodeId: string) => (nodes ?? []).find((n) => n.id === nodeId)?.name ?? nodeId

  return (
    <>
      <Card
        title={t('files.cardTitle')}
        extra={
          uploadEnabled ? (
            <Button size="small" type="primary" onClick={() => setUploadOpen(true)}>
              {t('files.uploadTitle')}
            </Button>
          ) : undefined
        }
      >
        {all.length === 0 ? (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {t('files.empty')}
          </Typography.Text>
        ) : (
          <List
            size="small"
            bordered
            dataSource={all}
            renderItem={(f) =>
              nodeFileRow(t, f, canUpload, memberNames ?? {}, (x) => void remove(x), nodeName(f.nodeId))
            }
          />
        )}
      </Card>
      {uploadEnabled && (
        <NodeFileUploadModal
          open={uploadOpen}
          onClose={() => setUploadOpen(false)}
          uploadFile={uploadFile}
        />
      )}
    </>
  )
}
