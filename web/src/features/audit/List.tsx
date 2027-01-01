// 审计留痕检索（M3）：admin 全局检索；产品内检索走 /products/{id}/audit-logs
//（本页提供 productId 过滤，后端按产品归属过滤行）。
import { useQuery } from '@tanstack/react-query'
import { Button, Card, DatePicker, Form, Input, Select, Table, Tag, Typography } from 'antd'
import dayjs from 'dayjs'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiGet } from '../../shared/api'
import { useIsMobile } from '../../shared/responsive'
import { fmtTime, toUserTimezoneSelection } from '../../shared/status'
import { ApiErrorBanner } from '../../shared/ui'
import type { AuditListResult, AuditLogView } from '../../shared/types'

const PAGE_SIZE = 20

const SUBJECT_TYPES = ['product', 'iteration', 'task', 'module', 'workflow', 'user', 'webhook']

interface AuditFilterForm {
  actorId?: string
  action?: string
  subjectType?: string
  subjectId?: string
  productId?: string
  range?: [{ toISOString: () => string }, { toISOString: () => string }]
}

export default function AuditList() {
  const { t } = useTranslation('admin')
  const [query, setQuery] = useState<Record<string, string>>({})
  const [range, setRange] = useState<[string, string] | undefined>(undefined)
  const [page, setPage] = useState(1)
  // 窄屏筛选控件逐行铺满：固定宽度会撑破卡片并让整页横向滚动。
  const isMobile = useIsMobile()
  const rowStyle = isMobile ? { width: '100%', marginInlineEnd: 0 } : undefined

  const { data, isPending, isError, error } = useQuery({
    queryKey: ['audit', query, range, page],
    queryFn: () => {
      const params = new URLSearchParams()
      for (const [k, v] of Object.entries(query)) {
        if (v) params.set(k, v)
      }
      if (range?.[0]) params.set('from', range[0])
      if (range?.[1]) params.set('to', range[1])
      params.set('limit', String(PAGE_SIZE))
      params.set('offset', String((page - 1) * PAGE_SIZE))
      return apiGet<AuditListResult>(`/audit-logs?${params.toString()}`)
    },
  })

  return (
    <Card title={t('audit.title')} extra={<Typography.Text type="secondary">{t('audit.subtitle')}</Typography.Text>}>
      <Form<AuditFilterForm>
        layout="inline"
        style={{ marginBottom: 12 }}
        onFinish={(v) => {
          const { range: r, ...rest } = v
          setQuery({
            actorId: rest.actorId ?? '',
            action: rest.action ?? '',
            subjectType: rest.subjectType ?? '',
            subjectId: rest.subjectId ?? '',
            productId: rest.productId ?? '',
          })
          setRange(
            r && r[0] && r[1] ? [r[0].toISOString(), r[1].toISOString()] : undefined,
          )
          setPage(1)
        }}
      >
        <Form.Item name="actorId" style={rowStyle}>
          <Input placeholder={t('audit.placeholder.actorId')} style={{ width: isMobile ? '100%' : 200 }} allowClear />
        </Form.Item>
        <Form.Item name="action" style={rowStyle}>
          <Input placeholder={t('audit.placeholder.action')} style={{ width: isMobile ? '100%' : 170 }} allowClear />
        </Form.Item>
        <Form.Item name="subjectType" style={rowStyle}>
          <Select
            placeholder={t('audit.placeholder.subjectType')}
            style={{ width: isMobile ? '100%' : 130 }}
            allowClear
            options={SUBJECT_TYPES.map((st) => ({ value: st, label: st }))}
          />
        </Form.Item>
        <Form.Item name="subjectId" style={rowStyle}>
          <Input placeholder={t('audit.placeholder.subjectId')} style={{ width: isMobile ? '100%' : 180 }} allowClear />
        </Form.Item>
        <Form.Item name="productId" style={rowStyle}>
          <Input placeholder={t('audit.placeholder.productId')} style={{ width: isMobile ? '100%' : 200 }} allowClear />
        </Form.Item>
        <Form.Item
          name="range"
          style={rowStyle}
          // 选择的时刻按当前用户时区解释为对应时刻，提交时再由 toISOString 转 UTC。
          normalize={(v?: [dayjs.Dayjs | null, dayjs.Dayjs | null] | null) => {
            if (!v) return v
            return [
              v[0] ? toUserTimezoneSelection(v[0]) : v[0],
              v[1] ? toUserTimezoneSelection(v[1]) : v[1],
            ]
          }}
        >
          <DatePicker.RangePicker showTime style={{ width: isMobile ? '100%' : 340 }} />
        </Form.Item>
        <Form.Item style={rowStyle}>
          <Button type="primary" htmlType="submit">
            {t('common:action.search')}
          </Button>
        </Form.Item>
      </Form>

      {isError ? (
        <ApiErrorBanner error={error} />
      ) : (
        <Table<AuditLogView>
          rowKey="id"
          loading={isPending}
          scroll={{ x: 'max-content' }}
          dataSource={data?.items ?? []}
          pagination={{
            current: page,
            pageSize: PAGE_SIZE,
            total: data?.total ?? 0,
            showSizeChanger: false,
            onChange: setPage,
          }}
          columns={[
            { title: t('audit.col.time'), dataIndex: 'createdAt', width: 170, render: (v: string) => fmtTime(v) },
            { title: t('audit.col.actor'), dataIndex: 'actorName', width: 180 },
            { title: t('audit.col.action'), dataIndex: 'action', width: 180, render: (v: string) => <Tag>{v}</Tag> },
            {
              title: t('audit.col.subject'),
              key: 'subject',
              width: 220,
              render: (_, r) => (
                <Typography.Text style={{ fontSize: 12 }}>
                  {r.subjectType} / {r.subjectId}
                </Typography.Text>
              ),
            },
            {
              title: t('audit.col.payload'),
              dataIndex: 'payload',
              render: (v: Record<string, unknown> | null | undefined) => (
                <Typography.Text code style={{ fontSize: 12, wordBreak: 'break-all' }}>
                  {v && Object.keys(v).length ? JSON.stringify(v) : '—'}
                </Typography.Text>
              ),
            },
          ]}
        />
      )}
    </Card>
  )
}
