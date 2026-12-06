// 系统配置：与业务流程无直接关系的 admin 基础设施配置集中在一页，4 个题签分别配置。
// 题签状态走 URL（/system/:tab），刷新、后退、收藏与深链都能还原到同一题签。
import { Tabs, Typography } from 'antd'
import { Navigate, useNavigate, useParams } from 'react-router'
import LdapConfig from '../ldap/Config'
import LlmConfig from '../llm/Config'
import SmtpConfig from '../smtp/Config'
import WebhookList from '../webhooks/List'
import ArtifactKindList from '../kinds/List'

const TAB_KEYS = ['smtp', 'ldap', 'llm', 'webhooks', 'kinds'] as const

export default function SystemConfig() {
  const navigate = useNavigate()
  const { tab } = useParams()
  const activeKey = TAB_KEYS.find((key) => key === tab)
  if (!activeKey) return <Navigate to="/system/smtp" replace />

  return (
    <div>
      <Typography.Text type="secondary">
        以下配置与业务流程无直接关系，仅管理员可维护，修改后对全平台生效。
      </Typography.Text>
      <Tabs
        activeKey={activeKey}
        onChange={(key) => navigate(`/system/${key}`)}
        items={[
          { key: 'smtp', label: '邮箱配置', children: <SmtpConfig /> },
          { key: 'ldap', label: 'LDAP 认证', children: <LdapConfig /> },
          { key: 'llm', label: '大模型配置', children: <LlmConfig /> },
          { key: 'webhooks', label: 'Webhook 订阅', children: <WebhookList /> },
          { key: 'kinds', label: '材料类型', children: <ArtifactKindList /> },
        ]}
      />
    </div>
  )
}
