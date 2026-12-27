// 个人属性页的界面语言切换：语言是用户属性，选择写入 user_preferences.locale
// （按人保存、跨设备生效、用户之间互不影响）。顶栏与登录页不提供切换入口。
import { Select } from 'antd'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { SUPPORTED_LOCALES } from '../i18n'
import type { Locale } from '../shared/types'

function localeOptions(t: TFunction): { value: Locale; label: string }[] {
  return SUPPORTED_LOCALES.map((value) => ({
    value,
    label: t(value === 'en-US' ? 'common:locale.enUS' : 'common:locale.zhCN'),
  }))
}

export function LanguageSwitcher({
  locale,
  onChange,
}: {
  locale: Locale
  onChange: (locale: Locale) => void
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
      style={{ width: 116 }}
    />
  )
}
