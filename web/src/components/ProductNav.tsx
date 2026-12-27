// 左侧「产品」动态层级菜单：产品 → 迭代两级展开，各自最多展示 5 项，超出显示「更多...」。
// 最近查看的产品 / 迭代按最后查看时间倒序置顶（记录见 shared/preferences.ts；
// 查看迭代时其所属产品也记为最近查看，见 Layout.tsx）；
// 迭代在展开产品时才懒加载（useQueries），避免一次拉取全部产品的迭代。
import { useQueries, useQuery } from '@tanstack/react-query'
import type { MenuProps } from 'antd'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'
import { apiGet } from '../shared/api'
import { useRecentViews } from '../shared/preferences'
import type { IterationDetail, IterationView, ListEnvelope, ProductListResult, ProductView } from '../shared/types'

/** 产品与每个产品的迭代各最多显示 5 项。 */
const MAX_VISIBLE = 5
const PRODUCTS_PAGE_SIZE = 200
const PRODUCTS_MAX_PAGES = 10

export const PRODUCTS_MORE_KEY = 'more:products'
export const ITERATIONS_MORE_PREFIX = 'more:iterations:'

/** 「产品」根与具体产品子菜单直接选中时的标题高亮类（样式见 index.css，与普通菜单项一致）。 */
const SELECTED_CLASS = 'product-nav-selected'

/** 按最近查看时间倒序排序；未查看过的保持原有顺序（稳定排序）。 */
function sortByRecent<T extends { id: string }>(items: T[], recentIds: string[]): T[] {
  if (recentIds.length === 0) return items
  const rank = new Map(recentIds.map((id, i) => [id, i]))
  return [...items].sort((a, b) => {
    const ra = rank.get(a.id)
    const rb = rank.get(b.id)
    if (ra === undefined && rb === undefined) return 0
    if (ra === undefined) return 1
    if (rb === undefined) return -1
    return ra - rb
  })
}

async function fetchAllProducts(): Promise<ProductView[]> {
  const items: ProductView[] = []
  for (let page = 0; page < PRODUCTS_MAX_PAGES; page++) {
    const res = await apiGet<ProductListResult>(
      `/products?limit=${PRODUCTS_PAGE_SIZE}&offset=${page * PRODUCTS_PAGE_SIZE}`,
    )
    items.push(...res.items)
    if (res.items.length === 0 || items.length >= res.total) break
  }
  return items
}

/** 子菜单标题（产品 / 「产品」根）：点名称跳转，点右侧固有箭头由 Menu 自己展开 / 收起。 */
function NavLink({ name, onClick }: { name: string; onClick: () => void }) {
  return (
    <span
      title={name}
      style={{ display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}
      onClick={(e) => {
        // 阻止冒泡，避免触发 SubMenu 的展开 / 收起切换。
        e.stopPropagation()
        onClick()
      }}
    >
      {name}
    </span>
  )
}

function placeholder(key: string, label: string) {
  return { key, label, disabled: true }
}

export function useProductNavItems(
  navigateTo: (path: string) => void,
  viewingIterationId?: string,
): {
  item: NonNullable<MenuProps['items']>[number]
  openKeys: string[]
  onOpenChange: (keys: string[]) => void
} {
  const { t } = useTranslation('nav')
  const moreLabel = <span style={{ color: '#8c8c8c' }}>{t('products.more')}</span>
  // 「产品」一级默认展开、每个产品的迭代分组默认收起；查看产品 / 迭代时自动展开对应层级（见下方 effect）。
  const [openKeys, setOpenKeys] = useState<string[]>(['/products'])
  const rootOpen = openKeys.includes('/products')
  const { recentProductIds, recentIterationIds } = useRecentViews()

  const path = useLocation().pathname
  const productIdInPath = /^\/products\/([^/]+)/.exec(path)?.[1]
  const rootSelected = path === '/products'

  // 查看迭代（含节点详情）时取其所属产品，用于自动展开「产品」与其产品分组；查询与迭代详情页共用缓存。
  const { data: viewingIteration } = useQuery({
    queryKey: ['iteration', viewingIterationId],
    queryFn: () => apiGet<IterationDetail>(`/iterations/${viewingIterationId}`),
    enabled: !!viewingIterationId,
  })
  const viewingProductId = productIdInPath ?? viewingIteration?.productId

  // 查看产品 / 迭代时自动展开对应层级；用户手动收起后停留在当前路由不会再次展开。
  useEffect(() => {
    if (!viewingProductId) return
    setOpenKeys((prev) => {
      const wanted = ['/products', `/products/${viewingProductId}`]
      const next = [...prev]
      for (const k of wanted) {
        if (!next.includes(k)) next.push(k)
      }
      return next.length === prev.length ? prev : next
    })
  }, [viewingProductId, viewingIterationId])

  const {
    data: products,
    isPending: productsPending,
    isError: productsError,
  } = useQuery({
    queryKey: ['products', 'nav'],
    queryFn: fetchAllProducts,
    enabled: rootOpen,
  })

  const expandedProductIds = useMemo(
    () =>
      rootOpen
        ? openKeys.filter((k) => k.startsWith('/products/')).map((k) => k.slice('/products/'.length))
        : [],
    [openKeys, rootOpen],
  )

  const iterationQueries = useQueries({
    queries: expandedProductIds.map((pid) => ({
      queryKey: ['iterations', pid],
      queryFn: () => apiGet<ListEnvelope<IterationView>>(`/products/${pid}/iterations`),
    })),
  })

  const sortedProducts = useMemo(
    () => sortByRecent(products ?? [], recentProductIds),
    [products, recentProductIds],
  )

  const iterationState = new Map<string, { items: IterationView[]; pending: boolean; isError: boolean }>()
  expandedProductIds.forEach((pid, i) => {
    const q = iterationQueries[i]
    iterationState.set(pid, { items: q?.data?.items ?? [], pending: q?.isPending ?? true, isError: q?.isError ?? false })
  })

  const productChildren = (p: ProductView): MenuProps['items'] => {
    const state = iterationState.get(p.id)
    if (!state) return [placeholder(`iterations-pending:${p.id}`, '…')]
    if (state.pending) return [placeholder(`iterations-loading:${p.id}`, t('products.loading'))]
    if (state.isError) return [placeholder(`iterations-error:${p.id}`, t('products.loadFailed'))]
    const sorted = sortByRecent(state.items, recentIterationIds)
    if (sorted.length === 0) return [placeholder(`iterations-empty:${p.id}`, t('products.noIterations'))]
    const children: NonNullable<MenuProps['items']> = sorted.slice(0, MAX_VISIBLE).map((it) => ({
      key: `/iterations/${it.id}`,
      label: it.name,
    }))
    if (sorted.length > MAX_VISIBLE) {
      children.push({ key: `${ITERATIONS_MORE_PREFIX}${p.id}`, label: moreLabel })
    }
    return children
  }

  let productItems: NonNullable<MenuProps['items']>
  if (!rootOpen) {
    productItems = [placeholder('products-pending', '…')]
  } else if (productsPending) {
    productItems = [placeholder('products-loading', t('products.loading'))]
  } else if (productsError) {
    productItems = [placeholder('products-error', t('products.loadFailed'))]
  } else if (sortedProducts.length === 0) {
    productItems = [placeholder('products-empty', t('products.noProducts'))]
  } else {
    productItems = sortedProducts.slice(0, MAX_VISIBLE).map((p) => ({
      key: `/products/${p.id}`,
      className: p.id === productIdInPath ? SELECTED_CLASS : undefined,
      label: <NavLink name={p.name} onClick={() => navigateTo(`/products/${p.id}`)} />,
      children: productChildren(p),
    }))
    if (sortedProducts.length > MAX_VISIBLE) {
      productItems.push({ key: PRODUCTS_MORE_KEY, label: moreLabel })
    }
  }

  return {
    item: {
      key: '/products',
      className: rootSelected ? SELECTED_CLASS : undefined,
      label: <NavLink name={t('products.root')} onClick={() => navigateTo('/products')} />,
      children: productItems,
    },
    openKeys,
    onOpenChange: (keys) => setOpenKeys(keys.includes('/products') ? keys : []),
  }
}
