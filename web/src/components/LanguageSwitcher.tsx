// 界面语言切换：顶栏、个人属性页与登录页共用。
// 登录用户的选择写入 user_preferences.locale（按人保存、跨设备生效、用户之间互不影响），
// 未登录时调用方直接传 setLocale（localStorage 兜底）。
import { Select } from 'antd'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { SUPPORTED_LOCALES } from '../i18n'
import type { Locale } from '../shared/types'

export function localeOptions(t: TFunction): { value: Locale; label: string }[] {
  return SUPPORTED_LOCALES.map((value) => ({
    value,
    label: t(value === 'en-US' ? 'common:locale.enUS' : 'common:locale.zhCN'),
  }))
}

export function LanguageSwitcher({
  locale,
  onChange,
  compact,
}: {
  locale: Locale
  onChange: (locale: Locale) => void
  compact?: boolean
}) {
  const { t } = useTranslation('common')
  return (
    <Select<Locale>
      aria-label={t('locale.switch')}
      size="small"
      value={locale}
      options={localeOptions(t)}
      onChange={onChange}
      variant="borderless"
      popupMatchSelectWidth={false}
      style={{ width: compact ? 104 : 116 }}
    />
  )
}
