// 迭代 / 任务成员设置：弹窗选择产品成员添加，添加 / 改角色 / 移除均立即生效
// （后端接口为整组替换 PUT .../members，前端提交变更后的完整成员列表）。
// 成员须先是产品成员；跟踪者（watcher）为访客权限只读。权限判定以后端为准，
// 本组件按传入的 canManage 控制是否可编辑，避免无效请求。
import { useMutation } from '@tanstack/react-query'
import { App, Button, Card, Form, Modal, Popconfirm, Select, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { apiPut } from './api'
import type { MemberAssignment, MemberView, TaskMemberView, IterationMemberView } from './types'

export interface MemberRowView {
  userId: string
  username: string
  displayName: string
  role: string
}

export const ITERATION_MEMBER_ROLE_OPTIONS: { value: string; label: string; color: string }[] = [
  { value: 'pm', label: 'PM', color: 'purple' },
  { value: 'dev', label: '开发', color: 'blue' },
  { value: 'test', label: '测试', color: 'cyan' },
  { value: 'watcher', label: '跟踪者（访客只读）', color: 'default' },
]

export const TASK_MEMBER_ROLE_OPTIONS: { value: string; label: string; color: string }[] = [
  { value: 'member', label: '成员', color: 'blue' },
  { value: 'watcher', label: '跟踪者（访客只读）', color: 'default' },
]

function roleMeta(options: { value: string; label: string; color: string }[], role: string) {
  return options.find((o) => o.value === role) ?? { value: role, label: role, color: 'default' }
}

/**
 * 成员设置卡片：展示当前成员；有管理权时可弹窗添加产品成员，
 * 并在成员表中直接改角色 / 移除，每次操作立即保存生效。
 * members 为后端返回的当前成员列表（迭代 / 任务成员视图同形）。
 */
export function MembersCard({
  title,
  endpoint,
  members,
  productMembers,
  roleOptions,
  canManage,
  onChanged,
  extraNote,
}: {
  title: string
  endpoint: string
  members: (IterationMemberView | TaskMemberView)[]
  productMembers: MemberView[]
  roleOptions: { value: string; label: string; color: string }[]
  canManage: boolean
  onChanged: () => void
  extraNote?: string
}) {
  const { message } = App.useApp()
  const [addOpen, setAddOpen] = useState(false)
  const [form] = Form.useForm<{ userId: string; role: string }>()

  const rows: MemberRowView[] = members.map((m) => ({
    userId: m.userId,
    username: m.username,
    displayName: m.displayName,
    role: m.role,
  }))

  const saveMut = useMutation({
    mutationFn: (v: { items: MemberAssignment[]; successMsg: string }) =>
      apiPut<{ items: (IterationMemberView | TaskMemberView)[] }>(endpoint, { members: v.items }),
    onSuccess: (_, v) => {
      message.success(v.successMsg)
      setAddOpen(false)
      form.resetFields()
      onChanged()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const existingIds = new Set(rows.map((r) => r.userId))
  const addable = productMembers.filter((m) => !existingIds.has(m.userId))

  const toAssignments = (list: MemberRowView[]): MemberAssignment[] =>
    list.map((r) => ({ userId: r.userId, role: r.role }))

  const addMember = (v: { userId: string; role: string }) => {
    saveMut.mutate({
      items: toAssignments([...rows, { userId: v.userId, username: '', displayName: '', role: v.role }]),
      successMsg: '成员已添加',
    })
  }

  const changeRole = (userId: string, role: string) => {
    saveMut.mutate({
      items: toAssignments(rows.map((r) => (r.userId === userId ? { ...r, role } : r))),
      successMsg: '成员角色已更新',
    })
  }

  const removeRow = (userId: string) => {
    saveMut.mutate({
      items: toAssignments(rows.filter((r) => r.userId !== userId)),
      successMsg: '成员已移除',
    })
  }

  return (
    <>
      <Card
        title={title}
        extra={
          canManage ? (
            <Button size="small" onClick={() => setAddOpen(true)}>
              添加成员
            </Button>
          ) : (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              只读（由迭代 PM / 任务负责人 / 产品 owner / admin 维护）
            </Typography.Text>
          )
        }
      >
        {extraNote && (
          <Typography.Paragraph type="secondary" style={{ fontSize: 12, marginBottom: 8 }}>
            {extraNote}
          </Typography.Paragraph>
        )}
        <Table<MemberRowView>
          rowKey="userId"
          size="small"
          pagination={false}
          scroll={{ x: 'max-content' }}
          dataSource={rows}
          locale={{ emptyText: '暂无成员' }}
          columns={[
            {
              title: '成员',
              key: 'user',
              render: (_, r) => `${r.displayName}（${r.username}）`,
            },
            {
              title: '角色',
              dataIndex: 'role',
              width: 220,
              render: (v: string, r) => {
                if (!canManage) {
                  const meta = roleMeta(roleOptions, v)
                  return <Tag color={meta.color}>{meta.label}</Tag>
                }
                return (
                  <Select
                    size="small"
                    value={v}
                    style={{ width: 200 }}
                    loading={saveMut.isPending}
                    options={roleOptions.map((o) => ({ value: o.value, label: o.label }))}
                    onChange={(role) => changeRole(r.userId, role)}
                  />
                )
              },
            },
            ...(canManage
              ? [
                  {
                    title: '操作',
                    key: 'op',
                    width: 90,
                    render: (_: unknown, r: MemberRowView) => (
                      <Popconfirm title="确认移除该成员？" onConfirm={() => removeRow(r.userId)}>
                        <Button size="small" danger loading={saveMut.isPending}>
                          移除
                        </Button>
                      </Popconfirm>
                    ),
                  },
                ]
              : []),
          ]}
        />
      </Card>

      <Modal
        title="添加成员"
        open={addOpen}
        onCancel={() => {
          setAddOpen(false)
          form.resetFields()
        }}
        confirmLoading={saveMut.isPending}
        onOk={() => form.submit()}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" onFinish={addMember} style={{ marginTop: 16 }}>
          <Form.Item
            name="userId"
            label="选择成员"
            rules={[{ required: true, message: '请选择成员' }]}
            extra={productMembers.length === 0 ? '产品暂无成员，请先添加产品成员' : undefined}
          >
            <Select
              showSearch
              optionFilterProp="label"
              placeholder="输入姓名或用户名搜索产品成员"
              options={addable.map((m) => ({
                value: m.userId,
                label: m.displayName ? `${m.displayName}（${m.username}）` : m.username,
              }))}
              notFoundContent="没有可添加的产品成员"
            />
          </Form.Item>
          <Form.Item name="role" label="角色" initialValue={roleOptions[0]?.value} rules={[{ required: true }]}>
            <Select options={roleOptions.map((r) => ({ value: r.value, label: r.label }))} />
          </Form.Item>
        </Form>
      </Modal>
    </>
  )
}
