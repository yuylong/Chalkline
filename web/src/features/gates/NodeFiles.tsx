// 节点文件备份（台账型）：挂在迭代 / 任务的流程节点上，可多份、随时上传，
// 不参与评审与门禁判定，仅作资料备份（不变量 25）。上传 / 删除沿用挂材料权限，
// 下载沿用材料查看权限（后端强制校验）。
import { App, Button, List, Popconfirm, Space, Typography, Upload } from 'antd'
import type { UploadProps } from 'antd'
import { apiDelete, apiUpload } from '../../shared/api'
import { fmtTime, memberNameOf } from '../../shared/status'
import type { NodeFileView } from '../../shared/types'

/** 单文件大小上限（与后端 CHALKLINE_FILE_MAX_BYTES 默认值 50 MiB 一致）。 */
export const NODE_FILE_MAX_BYTES = 50 * 1024 * 1024

function fmtSize(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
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
  const { message } = App.useApp()
  const mine = (files ?? [])
    .filter((f) => f.nodeId === nodeId)
    .sort((a, b) => (a.createdAt ?? '').localeCompare(b.createdAt ?? ''))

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

  return (
    <div>
      <Space wrap>
        <Typography.Text strong>文件备份</Typography.Text>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          （类台账：可随时上传多份，不参与评审与门禁，仅作资料备份；单文件 ≤ 50 MB）
        </Typography.Text>
        {canUpload && (
          <Upload {...uploadProps}>
            <Button size="small" type="primary">
              上传文件
            </Button>
          </Upload>
        )}
      </Space>
      <div style={{ marginTop: 8 }}>
        {mine.length === 0 ? (
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            该节点暂无文件。
          </Typography.Text>
        ) : (
          <List
            size="small"
            bordered
            dataSource={mine}
            renderItem={(f) => (
              <List.Item
                actions={[
                  f.downloadUrl ? (
                    <a key="dl" href={f.downloadUrl}>
                      下载
                    </a>
                  ) : null,
                  canUpload ? (
                    <Popconfirm
                      key="del"
                      title={`删除「${f.filename}」？`}
                      onConfirm={() => remove(f)}
                    >
                      <Button size="small" type="link" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  ) : null,
                ].filter(Boolean)}
              >
                <div style={{ display: 'flex', flexDirection: 'column', minWidth: 0 }}>
                  <Typography.Text ellipsis style={{ fontSize: 13 }}>
                    {f.filename}
                  </Typography.Text>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {fmtSize(f.sizeBytes)} · {memberNameOf(memberNames ?? {}, f.uploadedBy)}
                    {f.createdAt ? ` · ${fmtTime(f.createdAt)}` : ''}
                  </Typography.Text>
                </div>
              </List.Item>
            )}
          />
        )}
      </div>
    </div>
  )
}
