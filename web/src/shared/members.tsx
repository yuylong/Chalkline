// 迭代 / 任务成员设置：整组编辑并保存（PUT .../members）。
// 成员须先是产品成员；跟踪者（watcher）为访客权限只读。权限判定以后端为准，
// 本组件按传入的 canManage 控制是否可编辑，避免无效请求。
import { useMutation } from '@tanstack/react-query'
import { App, Button, Card, Select, Space, Table, Tag, Typography } from 'antd'
import { useEffect, useState } from 'react'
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
 * 成员设置卡片：展示当前成员、可整组增删改角色并保存。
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
  const [rows, setRows] = useState<MemberRowView[]>([])
  const [draftUser, setDraftUser] = useState<string | undefined>(undefined)
  const [draftRole, setDraftRole] = useState<string>(roleOptions[0]?.value ?? '')

  useEffect(() => {
    setRows(members.map((m) => ({ userId: m.userId, username: m.username, displayName: m.displayName, role: m.role })))
  }, [members])

  const saveMut = useMutation({
    mutationFn: (items: MemberAssignment[]) =>
      apiPut<{ items: (IterationMemberView | TaskMemberView)[] }>(endpoint, { members: items }),
    onSuccess: () => {
      message.success('成员已保存')
      onChanged()
    },
    onError: (err: Error) => message.error(err.message),
  })

  const memberMap = new Map(productMembers.map((m) => [m.userId, m]))
  const existingIds = new Set(rows.map((r) => r.userId))
  const addable = productMembers.filter((m) => !existingIds.has(m.userId))

  const addRow = () => {
    if (!draftUser) return
    const u = memberMap.get(draftUser)
    if (!u) return
    setRows((prev) => [...prev, { userId: u.userId, username: u.username, displayName: u.displayName, role: draftRole }])
    setDraftUser(undefined)
  }

  return (
    <Card
      title={title}
      extra={
        canManage ? (
          <Space>
            <Select
              size="small"
              placeholder="选择产品成员"
              style={{ width: 180 }}
              value={draftUser}
              onChange={setDraftUser}
              showSearch
              optionFilterProp="label"
              options={addable.map((m) => ({ value: m.userId, label: `${m.displayName}（${m.username}）` }))}
              notFoundContent="没有可添加的产品成员"
            />
            <Select
              size="small"
              style={{ width: 140 }}
              value={draftRole}
              onChange={setDraftRole}
              options={roleOptions.map((r) => ({ value: r.value, label: r.label }))}
            />
            <Button size="small" onClick={addRow} disabled={!draftUser}>
              添加
            </Button>
            <Button
              size="small"
              type="primary"
              loading={saveMut.isPending}
              onClick={() => saveMut.mutate(rows.map((r) => ({ userId: r.userId, role: r.role })))}
            >
              保存成员
            </Button>
          </Space>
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
                  options={roleOptions.map((o) => ({ value: o.value, label: o.label }))}
                  onChange={(role) => setRows((prev) => prev.map((x) => (x.userId === r.userId ? { ...x, role } : x)))}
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
                    <Button size="small" danger onClick={() => setRows((prev) => prev.filter((x) => x.userId !== r.userId))}>
                      移除
                    </Button>
                  ),
                },
              ]
            : []),
        ]}
      />
    </Card>
  )
}
