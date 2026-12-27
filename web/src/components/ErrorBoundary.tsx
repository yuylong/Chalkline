// 渲染异常兜底：任一页面抛未捕获异常时显示错误信息与「重试」，而不是整页白屏。
// React 19 在没有错误边界时会卸载整棵树（createRoot 默认 onUncaughtError），
// 一个数据形状不如预期就会让用户看到空白页且无从排查。
// 错误详情照常写 console，便于现场打开开发者工具定位。
import { Button, Result, Typography } from 'antd'
import { Component } from 'react'
import type { ErrorInfo, ReactNode } from 'react'
import { Translation } from 'react-i18next'

interface Props {
  children: ReactNode
  /** 变化即清除错误状态（传当前路由 pathname，换页后可正常渲染）。 */
  resetKey?: string
}

interface State {
  error: Error | null
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null }

  static getDerivedStateFromError(error: Error): State {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('页面渲染失败：', error, info.componentStack)
  }

  componentDidUpdate(prev: Props) {
    if (prev.resetKey !== this.props.resetKey && this.state.error) {
      this.setState({ error: null })
    }
  }

  render() {
    const { error } = this.state
    if (!error) return this.props.children
    return (
      <Translation ns="common">
        {(t) => (
          <Result
            status="error"
            title={t('errorBoundary.title')}
            subTitle={
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {error.message || String(error)}
              </Typography.Text>
            }
            extra={
              <Button type="primary" onClick={() => this.setState({ error: null })}>
                {t('errorBoundary.retry')}
              </Button>
            }
          />
        )}
      </Translation>
    )
  }
}
