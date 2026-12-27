// 迭代 / 任务成员设置：弹窗选择候选成员添加，添加 / 改角色 / 移除均立即生效
// （后端接口为整组替换 PUT .../members，前端提交变更后的完整成员列表）。
// 成员须先是产品成员（任务成员另须属于任务所属迭代）；跟踪者（watcher）为访客权限只读。
// 任务负责人可直接作为固定行展示（assignee），不可在本组件删除 / 改角色。
// 权限判定以后端为准，本组件按传入的 canManage 控制是否可编辑，避免无效请求。
import { useMutation } from '@tanstack/react-query'
import { App, Button, Card, Form, Modal, Popconfirm, Select, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiPut } from './api'
import { userLabel } from './status'
import type { MemberAssignment, TaskMemberView, IterationMemberView } from './types'

export interface MemberRowView {
  userId: string
  username: string
  displayName: string
  role: string
}

/** 可加入成员列表的候选用户（产品成员 / 迭代成员视图均满足）。 */
export interface MemberCandidate {
  userId: string
  username: string
  displayName?: string
}

/** 成员角色选项：labelKey 指向 common 词条（跟随界面语言）。 */
export interface MemberRoleOption {
  value: string
  labelKey: string
  color: string
}

export const ITERATION_MEMBER_ROLE_OPTIONS: MemberRoleOption[] = [
  { value: 'pm', labelKey: 'common:members.role.pm', color: 'purple' },
  { value: 'tm', labelKey: 'common:members.role.tm', color: 'volcano' },
  { value: 'dev', labelKey: 'common:members.role.dev', color: 'blue' },
  { value: 'test', labelKey: 'common:members.role.test', color: 'cyan' },
  { value: 'watcher', labelKey: 'common:members.role.watcher', color: 'default' },
]

export const TASK_MEMBER_ROLE_OPTIONS: MemberRoleOption[] = [
  { value: 'member', labelKey: 'common:members.role.member', color: 'blue' },
  { value: 'watcher', labelKey: 'common:members.role.watcher', color: 'default' },
]

function roleMeta(
  options: MemberRoleOption[],
  role: string,
): { value: string; labelKey: string; color: string } {
  return options.find((o) => o.value === role) ?? { value: role, labelKey: role, color: 'default' }
}

/**
 * 成员设置卡片：展示当前成员；有管理权时可弹窗添加候选成员，
 * 并在成员表中直接改角色 / 移除，每次操作立即保存生效。
 * members 为后端返回的当前成员列表（迭代 / 任务成员视图同形）。
 * 传入 assignee 时在列表顶部固定展示负责人行（不可删除 / 改角色）。
 */
export function MembersCard({
  title,
  endpoint,
  members,
  candidateMembers,
  roleOptions,
  canManage,
  onChanged,
  assignee,
}: {
  title: string
  endpoint: string
  members: (IterationMemberView | TaskMemberView)[]
  candidateMembers: MemberCandidate[]
  roleOptions: MemberRoleOption[]
  canManage: boolean
  onChanged: () => void
  /** 固定展示的负责人（任务成员列表使用）：只读，不参与成员整组替换。 */
  assignee?: { userId: string; label: string }
}) {
  const { message } = App.useApp()
  const { t } = useTranslation('common')
  const [addOpen, setAddOpen] = useState(false)
  const [form] = Form.useForm<{ userId: string; role: string }>()

  const rows: MemberRowView[] = members
    .filter((m) => m.userId !== assignee?.userId)
    .map((m) => ({
      userId: m.userId,
      username: m.username,
      displayName: m.displayName,
      role: m.role,
    }))
  const dataSource: MemberRowView[] = assignee
    ? [{ userId: assignee.userId, username: '', displayName: assignee.label, role: 'assignee' }, ...rows]
    : rows
  const isAssignee = (userId: string) => assignee?.userId === userId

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
  const addable = candidateMembers.filter(
    (m) => !existingIds.has(m.userId) && m.userId !== assignee?.userId,
  )

  const toAssignments = (list: MemberRowView[]): MemberAssignment[] =>
    list.map((r) => ({ userId: r.userId, role: r.role }))

  const addMember = (v: { userId: string; role: string }) => {
    saveMut.mutate({
      items: toAssignments([...rows, { userId: v.userId, username: '', displayName: '', role: v.role }]),
      successMsg: t('members.added'),
    })
  }

  const changeRole = (userId: string, role: string) => {
    saveMut.mutate({
      items: toAssignments(rows.map((r) => (r.userId === userId ? { ...r, role } : r))),
      successMsg: t('members.roleUpdated'),
    })
  }

  const removeRow = (userId: string) => {
    saveMut.mutate({
      items: toAssignments(rows.filter((r) => r.userId !== userId)),
      successMsg: t('members.removed'),
    })
  }

  const roleLabel = (o: MemberRoleOption) => (o.labelKey.startsWith('common:') ? t(o.labelKey) : o.labelKey)

  return (
    <>
      <Card
        title={title}
        extra={
          canManage ? (
            <Button size="small" type="primary" onClick={() => setAddOpen(true)}>
              {t('members.add')}
            </Button>
          ) : (
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {t('members.readonlyHint')}
            </Typography.Text>
          )
        }
      >
        <Table<MemberRowView>
          rowKey="userId"
          size="small"
          pagination={false}
          scroll={{ x: 'max-content' }}
          dataSource={dataSource}
          locale={{ emptyText: t('members.empty') }}
          columns={[
            {
              title: t('members.member'),
              key: 'user',
              render: (_, r) => (isAssignee(r.userId) ? r.displayName : userLabel(r)),
            },
            {
              title: t('members.roleColumn'),
              dataIndex: 'role',
              width: 220,
              render: (v: string, r) => {
                if (isAssignee(r.userId)) return <Tag color="gold">{t('members.role.assignee')}</Tag>
                if (!canManage) {
                  const meta = roleMeta(roleOptions, v)
                  return <Tag color={meta.color}>{roleLabel(meta)}</Tag>
                }
                return (
                  <Select
                    size="small"
                    value={v}
                    style={{ width: 200 }}
                    loading={saveMut.isPending}
                    options={roleOptions.map((o) => ({ value: o.value, label: roleLabel(o) }))}
                    onChange={(role) => changeRole(r.userId, role)}
                  />
                )
              },
            },
            ...(canManage
              ? [
                  {
                    title: t('members.actions'),
                    key: 'op',
                    width: 90,
                    render: (_: unknown, r: MemberRowView) =>
                      isAssignee(r.userId) ? null : (
                        <Popconfirm title={t('members.removeConfirm')} onConfirm={() => removeRow(r.userId)}>
                          <Button size="small" danger loading={saveMut.isPending}>
                            {t('members.remove')}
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
        title={t('members.add')}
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
            label={t('members.selectMember')}
            rules={[{ required: true, message: t('members.selectMemberRequired') }]}
            extra={candidateMembers.length === 0 ? t('members.noCandidates') : undefined}
          >
            <Select
              showSearch
              optionFilterProp="label"
              placeholder={t('members.searchPlaceholder')}
              options={addable.map((m) => ({
                value: m.userId,
                label: userLabel(m),
              }))}
              notFoundContent={t('members.noAddable')}
            />
          </Form.Item>
          <Form.Item name="role" label={t('members.roleColumn')} initialValue={roleOptions[0]?.value} rules={[{ required: true }]}>
            <Select options={roleOptions.map((r) => ({ value: r.value, label: roleLabel(r) }))} />
          </Form.Item>
        </Form>
      </Modal>
    </>
  )
}
