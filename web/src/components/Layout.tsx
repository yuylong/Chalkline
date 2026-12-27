// 登录后布局：侧边导航（当前迭代/审批 ｜ 产品/审计/MCP 接入 ｜ 流程配置 ｜ 系统与集成）
// + 用户名下拉（个人属性 / 修改密码 / 登出）。配置类按角色分组可见。
// 窄屏（<768px）侧边栏收进抽屉，由头部菜单按钮打开，避免 200px 固定侧栏挤占手机屏宽。
// M3：订阅 SSE 事件流，事件到达即失效相关缓存（轮询仍兜底）。
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Avatar, Badge, Button, Drawer, Dropdown, Layout as AntLayout, Menu, Typography } from 'antd'
import type { MenuProps } from 'antd'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Outlet, useLocation, useNavigate } from 'react-router'
import { resetLocaleAfterLogout } from '../i18n'
import { apiGet, apiLogout, refreshSession } from '../shared/api'
import { useEditorEvents } from '../shared/editorChannel'
import { openEventStream } from '../shared/events'
import { type RecentView, useLocalePreference, useRecentViews } from '../shared/preferences'
import { useIsMobile } from '../shared/responsive'
import { userLabel } from '../shared/status'
import type {
  CurrentIterationView,
  IterationDetail,
  ListEnvelope,
  PendingReviewView,
  TaskDetail,
  WhoamiView,
} from '../shared/types'
import { ITERATIONS_MORE_PREFIX, PRODUCTS_MORE_KEY, useProductNavItems } from './ProductNav'
import { ErrorBoundary } from './ErrorBoundary'
import { LanguageSwitcher } from './LanguageSwitcher'

const REVIEW_POLL_MS = 10_000
// 用户文档入口：GitHub Wiki（Home 页），见 docs/modules/console.md「导航结构」。
const WIKI_URL = 'https://github.com/yuylong/Chalkline/wiki'

export default function Layout() {
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const { t } = useTranslation('nav')
  const { locale, changeLocale } = useLocalePreference()
  const isMobile = useIsMobile()
  const [navOpen, setNavOpen] = useState(false)

  const { data: whoami } = useQuery({
    queryKey: ['whoami'],
    queryFn: () => apiGet<WhoamiView>('/auth/me'),
  })
  // 与审批队列共用缓存键，徽标与队列页数据一致。
  const { data: pending } = useQuery({
    queryKey: ['reviews', 'pending'],
    queryFn: () => apiGet<ListEnvelope<PendingReviewView>>('/reviews/pending'),
    refetchInterval: REVIEW_POLL_MS,
  })
  const pendingCount = pending?.items.length ?? 0

  // 打开控制台即静默续期：Cookie 会话滑动保持，登录一次即可长期保持。
  useEffect(() => {
    void refreshSession()
  }, [])

  // M3 实时推送：任一领域事件到达 → 失效相关查询，TanStack Query 自动重取。
  useEffect(() => {
    return openEventStream((ev) => {
      switch (ev.subjectType) {
        case 'task':
          queryClient.invalidateQueries({ queryKey: ['tasks'] })
          queryClient.invalidateQueries({ queryKey: ['task'] })
          queryClient.invalidateQueries({ queryKey: ['task-workflow'] })
          queryClient.invalidateQueries({ queryKey: ['next-action', 'task'] })
          break
        case 'iteration':
          queryClient.invalidateQueries({ queryKey: ['iterations'] })
          queryClient.invalidateQueries({ queryKey: ['iteration'] })
          queryClient.invalidateQueries({ queryKey: ['iteration-workflow'] })
          queryClient.invalidateQueries({ queryKey: ['next-action', 'iteration'] })
          // 首页「当前迭代」随迭代推进刷新。
          queryClient.invalidateQueries({ queryKey: ['current-iteration'] })
          break
        case 'product':
          queryClient.invalidateQueries({ queryKey: ['products'] })
          queryClient.invalidateQueries({ queryKey: ['product'] })
          break
      }
      // 门禁类事件影响审批队列与概览；其余事件（task.assigned 等）一并刷新队列。
      queryClient.invalidateQueries({ queryKey: ['reviews'] })
      queryClient.invalidateQueries({ queryKey: ['overview'] })
    })
  }, [queryClient])

  // 独立编辑窗口保存成功后通过 BroadcastChannel 通知：失效对应查询，页面自动刷新。
  useEditorEvents((ev) => {
    switch (ev.type) {
      case 'artifact-saved':
        queryClient.invalidateQueries({
          queryKey: [ev.scope === 'task' ? 'task-workflow' : 'iteration-workflow', ev.workItemId],
        })
        queryClient.invalidateQueries({
          queryKey: [ev.scope === 'task' ? 'task' : 'iteration', ev.workItemId],
        })
        queryClient.invalidateQueries({ queryKey: ['tasks'] })
        queryClient.invalidateQueries({ queryKey: ['reviews'] })
        queryClient.invalidateQueries({ queryKey: ['overview'] })
        break
      case 'artifact-draft-saved':
        queryClient.invalidateQueries({
          queryKey: ['artifact-drafts', ev.scope, ev.workItemId],
        })
        break
      case 'task-description-saved':
        queryClient.invalidateQueries({ queryKey: ['task', ev.taskId] })
        queryClient.invalidateQueries({ queryKey: ['tasks'] })
        break
      case 'local-saved':
        break
    }
  })

  const roles = whoami?.user.roles ?? []
  const isAdmin = roles.includes('admin')
  const isPmOrAdmin = isAdmin || roles.includes('pm')

  // 菜单顺序：运营入口平铺（当前迭代、审批、产品、审计、MCP 接入、我的凭据），
  // 配置类按权限分组：「流程配置」（pm/admin：工作流模板、材料类型）、
  // 「系统与集成」（admin：用户管理、Provider 地址、系统配置）。
  // 分组用 Menu group（标题不可点）；「产品」为可动态展开的两级折叠子菜单，其余不做折叠子菜单；前端只做可见性，越权仍由后端拒绝。
  // 页面路由用 /mcpconfig，与 MCP 服务端点 POST /mcp 区分（nginx 把 /mcp 反代给 api）。
  // 个人属性 / 修改密码（右上角头像下拉）不属于左侧菜单，故不高亮任何菜单项。
  // 菜单高亮：按前缀匹配，顺序即优先级；产品详情高亮对应产品项（「产品」根仅在列表页高亮）；
  // 迭代 / 任务详情高亮所属迭代项（当前迭代显示为「当前迭代」）。
  const MENU_PREFIXES: Array<[string, string]> = [
    ['/system', '/system'],
    ['/reviews', '/reviews'],
    ['/audit', '/audit'],
    ['/mcpconfig', '/mcpconfig'],
    ['/credentials', '/credentials'],
    ['/users', '/users'],
    ['/artifact-kinds', '/artifact-kinds'],
    ['/workflows', '/workflows'],
    ['/integrations', '/integrations'],
    ['/products', '/products'],
  ]
  const path = location.pathname
  const productMatch = /^\/products\/[^/]+/.exec(path)
  const iterationMatch = /^\/iterations\/([^/]+)/.exec(path)
  const taskMatch = /^\/tasks\/([^/]+)/.exec(path)

  // 迭代 / 任务详情需与个人「当前迭代」比对：只有正在查看当前迭代时才高亮「当前迭代」，
  // 否则高亮所属迭代项（任务详情随任务所属迭代高亮）。
  const { data: currentIteration } = useQuery({
    queryKey: ['current-iteration'],
    queryFn: () => apiGet<CurrentIterationView>('/current-iteration'),
    enabled: !!iterationMatch || !!taskMatch,
  })
  const { data: taskDetail } = useQuery({
    queryKey: ['task', taskMatch?.[1]],
    queryFn: () => apiGet<TaskDetail>(`/tasks/${taskMatch?.[1]}`),
    enabled: !!taskMatch,
  })
  // 查看迭代时取所属产品：记录迭代最近查看的同时把所属产品提到「产品」菜单首位。
  const { data: viewedIteration } = useQuery({
    queryKey: ['iteration', iterationMatch?.[1]],
    queryFn: () => apiGet<IterationDetail>(`/iterations/${iterationMatch?.[1]}`),
    enabled: !!iterationMatch,
  })
  const viewedIterationProductId = viewedIteration?.productId
  const currentIterationId = currentIteration?.iteration?.id
  const viewingIterationId = iterationMatch?.[1] ?? taskDetail?.iterationId

  // 菜单高亮：按前缀匹配，顺序即优先级；产品详情高亮对应产品项（「产品」根仅在列表页高亮），
  // 迭代 / 任务详情高亮所属迭代项（当前迭代显示为「当前迭代」）。
  let selectedKeys: string[]
  if (path.startsWith('/profile') || path.startsWith('/password')) {
    selectedKeys = []
  } else if (productMatch) {
    selectedKeys = [productMatch[0]]
  } else if (viewingIterationId) {
    selectedKeys = viewingIterationId === currentIterationId ? ['/'] : [`/iterations/${viewingIterationId}`]
  } else if (path === '/') {
    selectedKeys = ['/']
  } else {
    const prefix = MENU_PREFIXES.find(([p]) => path.startsWith(p))?.[1]
    selectedKeys = prefix ? [prefix] : []
  }

  // 进入产品 / 迭代详情页即记录最近查看（含菜单、链接与浏览器前进后退）；
  // 查看迭代时同时记录其所属产品，使「产品」菜单的顺序随之调整。
  // 偏好首次加载完成后会再次触发，避免在偏好未知时以空列表覆盖服务端记录。
  const { recordRecentViews } = useRecentViews()
  useEffect(() => {
    const pm = /^\/products\/([^/]+)/.exec(path)
    if (pm) recordRecentViews([{ kind: 'product', id: pm[1] }])
    const im = /^\/iterations\/([^/]+)/.exec(path)
    if (im) {
      const views: RecentView[] = [{ kind: 'iteration', id: im[1] }]
      if (viewedIterationProductId) views.push({ kind: 'product', id: viewedIterationProductId })
      recordRecentViews(views)
    }
  }, [path, viewedIterationProductId, recordRecentViews])

  const navigateTo = (to: string) => {
    if (isMobile) setNavOpen(false)
    navigate(to)
  }

  const productNav = useProductNavItems(navigateTo, viewingIterationId)

  const handleMenuClick = (key: string) => {
    if (isMobile) setNavOpen(false)
    if (key === PRODUCTS_MORE_KEY) {
      navigate('/products')
      return
    }
    if (key.startsWith(ITERATIONS_MORE_PREFIX)) {
      navigate(`/products/${key.slice(ITERATIONS_MORE_PREFIX.length)}`)
      return
    }
    navigate(key)
  }

  const menuItems: NonNullable<MenuProps['items']> = [
    { key: '/', label: t('menu.currentIteration') },
    {
      key: '/reviews',
      label: (
        <Badge count={pendingCount} size="small" offset={[10, 0]}>
          {t('menu.reviews')}
        </Badge>
      ),
    },
    { type: 'divider' },
    productNav.item,
    ...(isAdmin ? [{ key: '/audit', label: t('menu.audit') }] : []),
    { key: '/mcpconfig', label: t('menu.mcp') },
    { key: '/credentials', label: t('menu.credentials') },
  ]
  if (isPmOrAdmin) {
    menuItems.push(
      { type: 'divider' },
      {
        type: 'group',
        label: t('menu.workflowConfig'),
        children: [
          { key: '/workflows', label: t('menu.workflows') },
          { key: '/artifact-kinds', label: t('menu.artifactKinds') },
        ],
      },
    )
  }
  if (isAdmin) {
    menuItems.push(
      { type: 'divider' },
      {
        type: 'group',
        label: t('menu.systemIntegration'),
        children: [
          { key: '/users', label: t('menu.users') },
          { key: '/integrations', label: t('menu.providers') },
          { key: '/system', label: t('menu.system') },
        ],
      },
    )
  }

  const accountMenu: MenuProps = {
    items: [
      { key: '/profile', label: t('account.profile') },
      { key: '/password', label: t('account.password') },
      { type: 'divider' },
      { key: 'logout', label: t('account.logout') },
    ],
    onClick: ({ key }) => {
      if (key === 'logout') {
        void apiLogout()
          .catch(() => undefined)
          .finally(() => {
            queryClient.clear()
            // 语言是用户属性：登出清掉本机兜底语言，避免影响下一个登录的用户。
            resetLocaleAfterLogout()
            navigate('/login', { replace: true })
          })
        return
      }
      navigate(key)
    },
  }

  // 路由变化后收起窄屏抽屉（菜单点击已处理，这里兜住浏览器前进/后退）。
  useEffect(() => {
    setNavOpen(false)
  }, [location.pathname])

  const wikiLink = (
    <Typography.Link href={WIKI_URL} target="_blank" rel="noreferrer" style={{ fontSize: 12 }}>
      {t('docsLink')}
    </Typography.Link>
  )

  const brand = (
    <div style={{ padding: '20px 16px 12px' }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
        <img src="/favicon.svg" alt="" width={28} height={28} style={{ flexShrink: 0 }} />
        <Typography.Title level={4} style={{ margin: 0 }}>
          Chalk<span style={{ color: '#c2410c' }}>line</span>
        </Typography.Title>
      </div>
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        {t('brand.slogan')}
      </Typography.Text>
    </div>
  )

  const desktopBrand = (
    <div style={{ display: 'flex', alignItems: 'center', gap: 10, padding: '17px 16px' }}>
      <img src="/favicon.svg" alt="" width={28} height={28} style={{ flexShrink: 0 }} />
      <Typography.Title level={4} style={{ margin: 0 }}>
        Chalk<span style={{ color: '#c2410c' }}>line</span>
      </Typography.Title>
      <Typography.Text
        type="secondary"
        style={{ borderLeft: '1px solid #e7e5e4', marginLeft: 2, paddingLeft: 10, fontSize: 12 }}
      >
        {t('brand.slogan')}
      </Typography.Text>
    </div>
  )

  const accountArea = (
    <Dropdown menu={accountMenu} trigger={['click']}>
      <span style={{ cursor: 'pointer', display: 'inline-flex', alignItems: 'center', gap: 8 }}>
        <Avatar style={{ background: '#c2410c' }}>
          {(whoami?.user.displayName || whoami?.user.username || '?').slice(0, 1)}
        </Avatar>
        {!isMobile && (
          <Typography.Text>
            {whoami ? userLabel(whoami.user) : '…'}
          </Typography.Text>
        )}
      </span>
    </Dropdown>
  )

  return (
    <AntLayout style={{ height: '100vh', overflow: 'hidden' }}>
      {!isMobile && (
        <AntLayout.Header
          style={{
            flexShrink: 0,
            background: '#fff',
            display: 'flex',
            alignItems: 'center',
            gap: 8,
            paddingInline: 0,
            borderBottom: '1px solid #f0f0f0',
            height: 'auto',
            lineHeight: 'normal',
          }}
        >
          {desktopBrand}
          <div style={{ flex: 1 }} />
          <div style={{ paddingInline: 24, display: 'flex', alignItems: 'center', gap: 12 }}>
            <LanguageSwitcher locale={locale} onChange={changeLocale} compact />
            {accountArea}
          </div>
        </AntLayout.Header>
      )}
      <AntLayout style={{ flex: 1, minHeight: 0, minWidth: 0 }}>
        {!isMobile && (
          <AntLayout.Sider
            theme="light"
            width={200}
            style={{ height: '100%', overflowY: 'auto' }}
          >
            <div style={{ display: 'flex', flexDirection: 'column', minHeight: '100%' }}>
              <Menu
                mode="inline"
                selectedKeys={selectedKeys}
                openKeys={productNav.openKeys}
                onOpenChange={productNav.onOpenChange}
                items={menuItems}
                onClick={({ key }) => handleMenuClick(key)}
              />
              <div style={{ flex: 1 }} />
              <div style={{ padding: '12px 16px' }}>
                {wikiLink}
                <Typography.Text
                  type="secondary"
                  style={{ display: 'block', marginTop: 4, fontSize: 12 }}
                >
                  © 2026 Yulong Yu
                </Typography.Text>
              </div>
            </div>
          </AntLayout.Sider>
        )}
        <AntLayout style={{ minWidth: 0, minHeight: 0 }}>
          {isMobile && (
            <AntLayout.Header
              style={{
                flexShrink: 0,
                background: '#fff',
                display: 'flex',
                alignItems: 'center',
                gap: 8,
                paddingInline: 12,
                borderBottom: '1px solid #f0f0f0',
              }}
            >
              <Button
                type="text"
                aria-label={t('openNav')}
                onClick={() => setNavOpen(true)}
                style={{ fontSize: 18, paddingInline: 6 }}
              >
                ☰
              </Button>
              <img src="/favicon.svg" alt="" width={22} height={22} style={{ flexShrink: 0 }} />
              <Typography.Text strong>Chalk<span style={{ color: '#c2410c' }}>line</span></Typography.Text>
              <div style={{ flex: 1 }} />
              {accountArea}
            </AntLayout.Header>
          )}
          <AntLayout.Content
            style={{
              padding: isMobile ? 12 : 16,
              background: '#f6f7f9',
              overflowY: 'auto',
              minHeight: 0,
            }}
          >
            <ErrorBoundary resetKey={location.pathname}>
              <Outlet />
            </ErrorBoundary>
          </AntLayout.Content>
        </AntLayout>
      </AntLayout>
      {isMobile && (
        <Drawer
          open={navOpen}
          onClose={() => setNavOpen(false)}
          placement="left"
          width={248}
          closable={false}
          styles={{ body: { padding: 0 } }}
        >
          <div style={{ display: 'flex', alignItems: 'flex-start' }}>
            <div style={{ flex: 1, minWidth: 0 }}>{brand}</div>
            <Button
              type="text"
              aria-label={t('closeNav')}
              onClick={() => setNavOpen(false)}
              style={{ margin: '12px 8px 0 0' }}
            >
              ✕
            </Button>
          </div>
          <Menu
            mode="inline"
            selectedKeys={selectedKeys}
            openKeys={productNav.openKeys}
            onOpenChange={productNav.onOpenChange}
            items={menuItems}
            onClick={({ key }) => handleMenuClick(key)}
            style={{ borderInlineEnd: 'none' }}
          />
          <div style={{ padding: '12px 16px' }}>{wikiLink}</div>
          <div style={{ padding: '0 16px 12px' }}>
            <LanguageSwitcher locale={locale} onChange={changeLocale} />
          </div>
        </Drawer>
      )}
    </AntLayout>
  )
}
