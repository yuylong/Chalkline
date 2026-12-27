// 系统配置：平台级基础设施的 admin 配置集中在一页，题签分别配置。
// 流程配置（工作流模板、材料类型）不在这里——那是业务配置，见侧栏「流程配置」。
// 题签状态走 URL（/system/:tab），刷新、后退、收藏与深链都能还原到同一题签。
import { Tabs, Typography } from 'antd'
import { useTranslation } from 'react-i18next'
import { Navigate, useNavigate, useParams } from 'react-router'
import LdapConfig from '../ldap/Config'
import LlmConfig from '../llm/Config'
import SmtpConfig from '../smtp/Config'
import WebhookList from '../webhooks/List'

const TAB_KEYS = ['smtp', 'ldap', 'llm', 'webhooks'] as const

export default function SystemConfig() {
  const { t } = useTranslation('config')
  const navigate = useNavigate()
  const { tab } = useParams()
  const activeKey = TAB_KEYS.find((key) => key === tab)
  if (!activeKey) return <Navigate to="/system/smtp" replace />

  return (
    <div>
      <Typography.Text type="secondary">{t('system.intro')}</Typography.Text>
      <Tabs
        activeKey={activeKey}
        onChange={(key) => navigate(`/system/${key}`)}
        items={[
          { key: 'smtp', label: t('system.tab.smtp'), children: <SmtpConfig /> },
          { key: 'ldap', label: t('system.tab.ldap'), children: <LdapConfig /> },
          { key: 'llm', label: t('system.tab.llm'), children: <LlmConfig /> },
          { key: 'webhooks', label: t('system.tab.webhooks'), children: <WebhookList /> },
        ]}
      />
    </div>
  )
}
