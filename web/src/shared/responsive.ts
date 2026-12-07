// 响应式断点：与 antd 的 `md`（768px）对齐，小于该宽度按手机竖屏布局。
// 用 matchMedia 同步取初值，避免首帧按 PC 渲染再跳变（antd Grid.useBreakpoint
// 首帧返回空对象，会在手机上有一次明显重排）。
import { useEffect, useState } from 'react'

/** 手机/窄屏断点（与 antd `md` 对称区间一致）。 */
export const MOBILE_QUERY = '(max-width: 767.98px)'

/** 当前视口是否为手机窄屏；随窗口尺寸变化实时更新。 */
export function useIsMobile(): boolean {
  const [isMobile, setIsMobile] = useState(
    () => typeof window !== 'undefined' && window.matchMedia(MOBILE_QUERY).matches,
  )

  useEffect(() => {
    const mql = window.matchMedia(MOBILE_QUERY)
    const onChange = () => setIsMobile(mql.matches)
    onChange()
    mql.addEventListener('change', onChange)
    return () => mql.removeEventListener('change', onChange)
  }, [])

  return isMobile
}
