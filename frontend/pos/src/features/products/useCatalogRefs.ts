import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'

export interface Ref {
  id: number
  name: string
}

/**
 * Spec chưa có endpoint /brands, /categories → suy ra danh sách hãng/nhóm từ /products
 * (đủ cho cửa hàng vài trăm SP). Xem "Spec issue" trong báo cáo F-02.
 */
export function useCatalogRefs() {
  const q = useQuery({
    queryKey: ['catalog-refs'],
    staleTime: 60_000,
    queryFn: async () => {
      const res = await unwrap(api.GET('/products', { params: { query: { limit: 200 } } }))
      const brands = new Map<number, string>()
      const categories = new Map<number, string>()
      for (const p of res.items ?? []) {
        if (p.brand?.id) brands.set(p.brand.id, p.brand.name ?? '')
        if (p.category?.id) categories.set(p.category.id, p.category.name ?? '')
      }
      const toList = (m: Map<number, string>): Ref[] =>
        [...m].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name, 'vi'))
      return { brands: toList(brands), categories: toList(categories) }
    },
  })
  return { brands: q.data?.brands ?? [], categories: q.data?.categories ?? [] }
}
