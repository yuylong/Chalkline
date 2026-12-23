// 左侧「产品」动态层级菜单：产品 → 迭代两级展开，各自最多展示 5 项，超出显示「更多...」。
// 最近查看的产品 / 迭代按最后查看时间倒序置顶（记录见 shared/preferences.ts）；
// 迭代在展开产品时才懒加载（useQueries），避免一次拉取全部产品的迭代。
import { useQueries, useQuery } from '@tanstack/react-query'
import type { MenuProps } from 'antd'
import { useMemo, useState } from 'react'
import { apiGet } from '../shared/api'
import { useRecentViews } from '../shared/preferences'
import type { IterationView, ListEnvelope, ProductListResult, ProductView } from '../shared/types'

/** 产品与每个产品的迭代各最多显示 5 项。 */
const MAX_VISIBLE = 5
const PRODUCTS_PAGE_SIZE = 200
const PRODUCTS_MAX_PAGES = 10

export const PRODUCTS_MORE_KEY = 'more:products'
export const ITERATIONS_MORE_PREFIX = 'more:iterations:'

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

const MORE_LABEL = <span style={{ color: '#8c8c8c' }}>更多...</span>

export function useProductNavItems(navigateTo: (path: string) => void): {
  item: NonNullable<MenuProps['items']>[number]
  openKeys: string[]
  onOpenChange: (keys: string[]) => void
} {
  // 根与每个产品的展开状态：初始均收起（仅保留用户本次会话内的展开 / 收起）。
  const [openKeys, setOpenKeys] = useState<string[]>([])
  const rootOpen = openKeys.includes('/products')
  const { recentProductIds, recentIterationIds } = useRecentViews()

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
    if (state.pending) return [placeholder(`iterations-loading:${p.id}`, '加载中…')]
    if (state.isError) return [placeholder(`iterations-error:${p.id}`, '加载失败')]
    const sorted = sortByRecent(state.items, recentIterationIds)
    if (sorted.length === 0) return [placeholder(`iterations-empty:${p.id}`, '暂无迭代')]
    const children: NonNullable<MenuProps['items']> = sorted.slice(0, MAX_VISIBLE).map((it) => ({
      key: `/iterations/${it.id}`,
      label: it.name,
    }))
    if (sorted.length > MAX_VISIBLE) {
      children.push({ key: `${ITERATIONS_MORE_PREFIX}${p.id}`, label: MORE_LABEL })
    }
    return children
  }

  let productItems: NonNullable<MenuProps['items']>
  if (!rootOpen) {
    productItems = [placeholder('products-pending', '…')]
  } else if (productsPending) {
    productItems = [placeholder('products-loading', '加载中…')]
  } else if (productsError) {
    productItems = [placeholder('products-error', '加载失败')]
  } else if (sortedProducts.length === 0) {
    productItems = [placeholder('products-empty', '暂无产品')]
  } else {
    productItems = sortedProducts.slice(0, MAX_VISIBLE).map((p) => ({
      key: `/products/${p.id}`,
      label: <NavLink name={p.name} onClick={() => navigateTo(`/products/${p.id}`)} />,
      children: productChildren(p),
    }))
    if (sortedProducts.length > MAX_VISIBLE) {
      productItems.push({ key: PRODUCTS_MORE_KEY, label: MORE_LABEL })
    }
  }

  return {
    item: {
      key: '/products',
      label: <NavLink name="产品" onClick={() => navigateTo('/products')} />,
      children: productItems,
    },
    openKeys,
    onOpenChange: (keys) => setOpenKeys(keys.includes('/products') ? keys : []),
  }
}
