// 工作流模板管理：列表、YAML 编辑（新建/更新）、导入、导出、归档。
// 校验在后端（YAML 解析 + DAG/门禁校验），失败信息直接展示；前端只做文本编辑。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, Button, Card, Input, Modal, Popconfirm, Select, Space, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { apiGet, apiPatch, apiPost } from '../../shared/api'
import type { ListEnvelope, WorkflowExport, WorkflowView } from '../../shared/types'
import { ApiErrorBanner } from '../../shared/ui'

const buildYamlTemplate = (t: TFunction) => `# ${t('workflows.template.comment')}
id: wf-custom
name: ${t('workflows.template.name')}
scope: task
version: 1
settings:
  require_children_done: false
  allow_skip_nodes: false
nodes:
  - { id: start, name: ${t('workflows.template.startName')}, type: normal }
  - { id: done, name: ${t('workflows.template.doneName')}, type: terminal }
edges:
  - { from: start, to: done }
`

type EditorMode = 'create' | 'edit' | 'import' | 'export'

interface EditorState {
  mode: EditorMode
  id?: string
  title?: string
}

export default function WorkflowList() {
  const { t } = useTranslation('config')
  const queryClient = useQueryClient()
  const { message } = App.useApp()
  const [scope, setScope] = useState<string | undefined>(undefined)
  const [editor, setEditor] = useState<EditorState | null>(null)
  const [yaml, setYaml] = useState('')
  const [loadingYaml, setLoadingYaml] = useState(false)

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['workflows', scope ?? 'all'],
    queryFn: () =>
      apiGet<ListEnvelope<WorkflowView>>(`/workflows${scope ? `?scope=${encodeURIComponent(scope)}` : ''}`),
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['workflows'] })

  const saveMut = useMutation({
    mutationFn: (v: { mode: EditorMode; id?: string; yaml: string }) =>
      v.mode === 'edit' && v.id
        ? apiPatch<WorkflowView>(`/workflows/${v.id}`, { yaml: v.yaml })
        : v.mode === 'import'
          ? apiPost<WorkflowView>('/workflows/import', { yaml: v.yaml })
          : apiPost<WorkflowView>('/workflows', { yaml: v.yaml }),
    onSuccess: () => {
      message.success(t('workflows.saved'))
      setEditor(null)
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const archiveMut = useMutation({
    mutationFn: (id: string) => apiPost<{ status: string }>(`/workflows/${id}/archive`),
    onSuccess: () => {
      message.success(t('workflows.archived'))
      void invalidate()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const openEditor = async (next: EditorState) => {
    setEditor(next)
    setYaml('')
    if (next.mode === 'create') {
      setYaml(buildYamlTemplate(t))
      return
    }
    if (!next.id) {
      setYaml('') // 导入：留空由用户粘贴
      return
    }
    setLoadingYaml(true)
    try {
      const out = await apiGet<WorkflowExport>(`/workflows/${next.id}/export`)
      setYaml(out.yaml)
    } catch (err) {
      message.error(err instanceof Error ? err.message : t('workflows.loadFailed'))
      setEditor(null)
    } finally {
      setLoadingYaml(false)
    }
  }

  const download = () => {
    const blob = new Blob([yaml], { type: 'text/yaml;charset=utf-8' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = `${editor?.id ?? 'workflow'}.yaml`
    a.click()
    URL.revokeObjectURL(a.href)
  }

  const readOnly = editor?.mode === 'export'

  return (
    <Card
      title={t('workflows.title')}
      extra={
        <Space>
          <Select
            allowClear
            placeholder={t('workflows.allScopes')}
            style={{ width: 160 }}
            value={scope}
            onChange={(v) => setScope(v)}
            options={[
              { value: 'task', label: t('workflows.scope.task') },
              { value: 'iteration', label: t('workflows.scope.iteration') },
            ]}
          />
          <Button onClick={() => openEditor({ mode: 'import' })}>{t('workflows.importYaml')}</Button>
          <Button type="primary" onClick={() => openEditor({ mode: 'create' })}>
            {t('workflows.create')}
          </Button>
        </Space>
      }
    >
      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Table<WorkflowView>
          rowKey="id"
          loading={isPending}
          scroll={{ x: 'max-content' }}
          dataSource={data?.items ?? []}
          pagination={false}
          columns={[
            { title: t('workflows.col.id'), dataIndex: 'id', width: 200, ellipsis: true },
            { title: t('workflows.col.name'), dataIndex: 'name', width: 220 },
            {
              title: t('workflows.col.scope'),
              dataIndex: 'scope',
              width: 110,
              render: (v: string) => (
                <Tag color={v === 'task' ? 'blue' : 'purple'}>
                  {t(v === 'task' ? 'workflows.scope.task' : 'workflows.scope.iteration')}
                </Tag>
              ),
            },
            { title: t('workflows.col.version'), dataIndex: 'version', width: 80, render: (v: number) => `v${v}` },
            {
              title: t('workflows.col.status'),
              dataIndex: 'status',
              width: 100,
              render: (v: string) =>
                v === 'active' ? (
                  <Tag color="green">{t('workflows.status.active')}</Tag>
                ) : (
                  <Tag>{t('workflows.status.archived')}</Tag>
                ),
            },
            {
              title: t('workflows.col.ops'),
              key: 'op',
              width: 240,
              render: (_, r) => (
                <Space>
                  <Button size="small" onClick={() => openEditor({ mode: 'edit', id: r.id, title: r.name })}>
                    {t('common:action.edit')}
                  </Button>
                  <Button size="small" onClick={() => openEditor({ mode: 'export', id: r.id, title: r.name })}>
                    {t('workflows.export')}
                  </Button>
                  {r.status === 'active' && (
                    <Popconfirm title={t('workflows.archiveConfirm')} onConfirm={() => archiveMut.mutate(r.id)}>
                      <Button size="small" danger>
                        {t('workflows.archive')}
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
              ),
            },
          ]}
        />
      )}

      <Modal
        title={
          editor
            ? `${t(`workflows.modeTitle.${editor.mode}`)}${editor.title ? ` · ${editor.title}` : ''}`
            : ''
        }
        open={editor !== null}
        width={760}
        onCancel={() => setEditor(null)}
        confirmLoading={saveMut.isPending}
        okText={readOnly ? t('common:action.close') : t('common:action.save')}
        cancelText={t('common:action.cancel')}
        onOk={() => (readOnly ? setEditor(null) : saveMut.mutate({ mode: editor!.mode, id: editor!.id, yaml }))}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary" style={{ marginTop: 8 }}>
          {editor?.mode === 'import'
            ? t('workflows.hint.import')
            : editor?.mode === 'edit'
              ? t('workflows.hint.edit')
              : t('workflows.hint.create')}
        </Typography.Paragraph>
        <Input.TextArea
          value={yaml}
          onChange={(e) => setYaml(e.target.value)}
          readOnly={readOnly}
          rows={20}
          spellCheck={false}
          style={{ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace', fontSize: 13 }}
          placeholder={loadingYaml ? t('common:action.loading') : undefined}
        />
        {readOnly && (
          <Space style={{ marginTop: 12 }}>
            <Button onClick={download}>{t('workflows.downloadYaml')}</Button>
          </Space>
        )}
      </Modal>
    </Card>
  )
}
