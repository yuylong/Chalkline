// 节点文件附件（台账型）：挂在迭代 / 任务的流程节点上，可多份、随时上传，
// 不参与评审与门禁判定（不变量 25）。上传 / 删除沿用挂材料权限，
// 下载沿用材料查看权限（后端强制校验）。
import { App, Button, Card, List, Modal, Popconfirm, Space, Tag, Typography, Upload } from 'antd'
import type { UploadProps } from 'antd'
import { useState } from 'react'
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
        d="M24 31V13m0 0-6 6m6-6 6 6"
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

/** 上传文件弹窗：可拖拽文件到框内，或点击「选择文件」打开文件对话框。 */
export function NodeFileUploadModal({
  open,
  onClose,
  uploadProps,
}: {
  open: boolean
  onClose: () => void
  uploadProps: UploadProps
}) {
  return (
    <Modal
      open={open}
      title="上传文件"
      footer={null}
      width={480}
      onCancel={onClose}
      destroyOnHidden
    >
      <Upload.Dragger
        {...uploadProps}
        hasControlInside
        beforeUpload={(file, fileList) => {
          const result = uploadProps.beforeUpload?.(file, fileList)
          if (file.size <= NODE_FILE_MAX_BYTES) onClose()
          return result
        }}
      >
        <div style={{ color: '#1677ff', marginBottom: 8 }}>
          <UploadDragIcon />
        </div>
        <p className="ant-upload-text" style={{ marginBottom: 12 }}>
          将文件拖到此处，或
        </p>
        <Button type="primary">选择文件</Button>
        <p className="ant-upload-hint">任意类型文件，单文件不超过 50 MB</p>
      </Upload.Dragger>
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
  const uploadProps: UploadProps = {
    name: 'file',
    showUploadList: false,
    multiple: true,
    beforeUpload: (file) => {
      if (file.size > NODE_FILE_MAX_BYTES) {
        message.error(`「${file.name}」超过单文件上限 50 MB`)
        return Upload.LIST_IGNORE
      }
      const form = new FormData()
      form.append('nodeId', nodeId)
      form.append('file', file, file.name)
      apiUpload(`/${scope}s/${workItemId}/files`, form)
        .then(() => {
          message.success(`已上传「${file.name}」`)
          onChanged?.()
        })
        .catch((err) => message.error(err instanceof Error ? err.message : '上传失败'))
      return Upload.LIST_IGNORE
    },
  }
  const remove = async (f: NodeFileView) => {
    try {
      await apiDelete(`/${scope}s/${workItemId}/files/${f.id}`)
      message.success('已删除文件')
      onChanged?.()
    } catch (err) {
      message.error(err instanceof Error ? err.message : '删除失败')
    }
  }
  return { uploadProps, remove }
}

function nodeFileRow(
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
            下载
          </a>
        ) : null,
        canUpload ? (
          <Popconfirm key="del" title={`删除「${f.filename}」？`} onConfirm={() => remove(f)}>
            <Button size="small" type="link" danger>
              删除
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
  const { uploadProps, remove } = useNodeFileUpload(scope, workItemId, nodeId, onChanged)
  const [uploadOpen, setUploadOpen] = useState(false)
  const mine = (files ?? [])
    .filter((f) => f.nodeId === nodeId)
    .sort((a, b) => (a.createdAt ?? '').localeCompare(b.createdAt ?? ''))

  return (
    <>
      <Card
        title="文件附件"
        extra={
          canUpload ? (
            <Button size="small" type="primary" onClick={() => setUploadOpen(true)}>
              上传文件
            </Button>
          ) : undefined
        }
      >
        {mine.length === 0 ? (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            该节点暂无附件。
          </Typography.Text>
        ) : (
          <List
            size="small"
            bordered
            dataSource={mine}
            renderItem={(f) =>
              nodeFileRow(f, canUpload, memberNames ?? {}, (x) => void remove(x))
            }
          />
        )}
      </Card>
      {canUpload && (
        <NodeFileUploadModal
          open={uploadOpen}
          onClose={() => setUploadOpen(false)}
          uploadProps={uploadProps}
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
  const uploadEnabled = canUpload && !!uploadNodeId
  const { uploadProps, remove } = useNodeFileUpload('task', workItemId, uploadNodeId ?? '', onChanged)
  const [uploadOpen, setUploadOpen] = useState(false)
  const all = [...(files ?? [])].sort((a, b) =>
    (a.createdAt ?? '').localeCompare(b.createdAt ?? '') || a.id.localeCompare(b.id),
  )
  const nodeName = (nodeId: string) => (nodes ?? []).find((n) => n.id === nodeId)?.name ?? nodeId

  return (
    <>
      <Card
        title="文件附件"
        extra={
          uploadEnabled ? (
            <Button size="small" type="primary" onClick={() => setUploadOpen(true)}>
              上传文件
            </Button>
          ) : undefined
        }
      >
        {all.length === 0 ? (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            暂无附件。
          </Typography.Text>
        ) : (
          <List
            size="small"
            bordered
            dataSource={all}
            renderItem={(f) =>
              nodeFileRow(f, canUpload, memberNames ?? {}, (x) => void remove(x), nodeName(f.nodeId))
            }
          />
        )}
      </Card>
      {uploadEnabled && (
        <NodeFileUploadModal
          open={uploadOpen}
          onClose={() => setUploadOpen(false)}
          uploadProps={uploadProps}
        />
      )}
    </>
  )
}
