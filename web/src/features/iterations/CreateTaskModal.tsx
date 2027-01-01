// 新建一级任务弹窗：迭代页与节点详情页共用。
// 模块树与任务流模板仅在弹窗打开时拉取；是否允许建该类型任务由后端按当前阶段
// allows_task_kinds 白名单校验。可选 iterationNodeId 可指定所属节点（节点详情页默认当前节点）。
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { App, DatePicker, Form, Input, Modal, Select, Space, Switch, TreeSelect } from 'antd'
import type { Dayjs } from 'dayjs'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { apiGet, apiPost } from '../../shared/api'
import { LocalDocumentField } from '../../shared/DocumentField'
import { metaLabel, PRIORITIES, priorityMeta, TASK_KINDS, taskKindMeta } from '../../shared/status'
import { moduleTreeData } from '../../shared/ui'
import type {
  CreateTaskInput,
  ListEnvelope,
  ModuleView,
  TaskView,
  WorkflowView,
} from '../../shared/types'

type CreateTaskForm = CreateTaskInput & { range?: [Dayjs, Dayjs] }

interface CreateTaskModalProps {
  open: boolean
  iterationId: string
  iterationName: string
  productId: string
  memberOptions: { value: string; label: string }[]
  iterationNodes: { id: string; name: string }[]
  /** 默认所属节点（节点详情页传当前节点）；未传则默认未归属。 */
  defaultIterationNodeId?: string
  onClose: () => void
}

export default function CreateTaskModal({
  open,
  iterationId,
  iterationName,
  productId,
  memberOptions,
  iterationNodes,
  defaultIterationNodeId,
  onClose,
}: CreateTaskModalProps) {
  const { message } = App.useApp()
  const { t } = useTranslation('iterations')
  const queryClient = useQueryClient()
  const [form] = Form.useForm<CreateTaskForm>()

  const modulesQuery = useQuery({
    queryKey: ['modules', productId],
    queryFn: () => apiGet<ListEnvelope<ModuleView>>(`/products/${productId}/modules`),
    enabled: open && productId !== '',
  })
  const workflowsQuery = useQuery({
    queryKey: ['workflows'],
    queryFn: () => apiGet<ListEnvelope<WorkflowView>>('/workflows'),
    enabled: open,
  })

  // 每次打开重置为默认值，并按入口预选所属节点（节点详情页默认当前节点）。
  useEffect(() => {
    if (!open) return
    form.resetFields()
    form.setFieldsValue({
      draft: false,
      kind: 'dev',
      priority: 'normal',
      iterationNodeId: defaultIterationNodeId || undefined,
    })
  }, [open, defaultIterationNodeId, form])

  const createTaskMut = useMutation({
    mutationFn: (v: CreateTaskForm) =>
      apiPost<TaskView>(`/iterations/${iterationId}/tasks`, {
        title: v.title,
        description: v.description ?? '',
        kind: v.kind ?? 'dev',
        priority: v.priority ?? 'normal',
        assigneeId: v.assigneeId ?? '',
        moduleIds: v.moduleIds ?? [],
        memberIds: v.memberIds ?? [],
        workflowId: v.workflowId ?? '',
        iterationNodeId: v.iterationNodeId ?? '',
        startsOn: v.range?.[0] ? v.range[0].format('YYYY-MM-DD') : '',
        endsOn: v.range?.[1] ? v.range[1].format('YYYY-MM-DD') : '',
        draft: v.draft ?? false,
      }),
    onSuccess: (res) => {
      message.success(
        res.draft ? t('detail.messages.draftTaskCreated') : t('detail.messages.taskCreated'),
      )
      form.resetFields()
      onClose()
      queryClient.invalidateQueries({ queryKey: ['tasks', iterationId] })
      queryClient.invalidateQueries({ queryKey: ['iteration', iterationId] })
      queryClient.invalidateQueries({ queryKey: ['next-action', 'iteration', iterationId] })
    },
    onError: (err: Error) => message.error(err.message),
  })

  return (
    <Modal
      title={t('detail.tasks.createTask')}
      open={open}
      onCancel={onClose}
      confirmLoading={createTaskMut.isPending}
      onOk={() => form.submit()}
      forceRender
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={(v) => createTaskMut.mutate(v)}
        style={{ marginTop: 16 }}
      >
        <Form.Item
          name="title"
          label={t('detail.taskForm.titleLabel')}
          rules={[{ required: true, message: t('detail.taskForm.titleRequired') }]}
          extra={t('detail.taskForm.titleExtra')}
        >
          <Input />
        </Form.Item>
        <Form.Item
          name="draft"
          label={t('detail.taskForm.draftLabel')}
          valuePropName="checked"
          extra={t('detail.taskForm.draftExtra')}
        >
          <Switch checkedChildren={t('tasks.draft')} unCheckedChildren={t('detail.taskForm.formal')} />
        </Form.Item>
        <Form.Item name="description" label={t('detail.taskForm.descriptionLabel')}>
          <LocalDocumentField
            title={t('detail.taskForm.descriptionFieldTitle')}
            context={t('detail.taskForm.descriptionContext', { iteration: iterationName })}
            placeholder={t('detail.taskForm.descriptionPlaceholder')}
          />
        </Form.Item>
        <Space size={12} wrap>
          <Form.Item name="kind" label={t('detail.taskForm.kindLabel')}>
            <Select
              style={{ width: 120 }}
              options={TASK_KINDS.map((k) => ({ value: k, label: metaLabel(t, taskKindMeta, k) }))}
            />
          </Form.Item>
          <Form.Item name="priority" label={t('detail.taskForm.priorityLabel')}>
            <Select
              style={{ width: 120 }}
              options={PRIORITIES.map((p) => ({ value: p, label: metaLabel(t, priorityMeta, p) }))}
            />
          </Form.Item>
          <Form.Item name="assigneeId" label={t('detail.taskForm.assigneeLabel')}>
            <Select
              style={{ width: 160 }}
              allowClear
              showSearch
              optionFilterProp="label"
              placeholder={t('detail.taskForm.assigneePlaceholder')}
              options={memberOptions}
            />
          </Form.Item>
        </Space>
        <Form.Item
          name="iterationNodeId"
          label={t('detail.taskForm.iterationNodeLabel')}
          extra={t('detail.taskForm.iterationNodeExtra')}
        >
          <Select
            style={{ width: 220 }}
            allowClear
            placeholder={t('detail.taskForm.iterationNodePlaceholder')}
            options={iterationNodes.map((n) => ({ value: n.id, label: n.name }))}
          />
        </Form.Item>
        <Form.Item name="range" label={t('detail.taskForm.rangeLabel')}>
          <DatePicker.RangePicker style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="moduleIds" label={t('detail.taskForm.modulesLabel')}>
          <TreeSelect
            multiple
            allowClear
            treeDefaultExpandAll
            placeholder={t('detail.taskForm.modulesPlaceholder')}
            style={{ width: '100%' }}
            treeData={moduleTreeData(modulesQuery.data?.items ?? [])}
          />
        </Form.Item>
        <Form.Item name="workflowId" label={t('detail.taskForm.workflowLabel')}>
          <Select
            allowClear
            placeholder={t('detail.taskForm.workflowPlaceholder')}
            loading={workflowsQuery.isPending}
            options={(workflowsQuery.data?.items ?? [])
              .filter((w) => w.scope === 'task' && w.status === 'active')
              .map((w) => ({
                value: w.id,
                label: t('workflowOption', { name: w.name, version: w.version }),
              }))}
          />
        </Form.Item>
      </Form>
    </Modal>
  )
}
