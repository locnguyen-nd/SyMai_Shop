import { useQuery } from '@tanstack/react-query'
import { createGiftApi, unwrap } from '@symai/api'
import { api } from '../../lib/api'

export const giftApi = createGiftApi(api)

export const giftKeys = {
  all: ['admin', 'gift-promotions'] as const,
  stats: (id: number) => ['admin', 'gift-promotions', 'stats', id] as const,
}

export interface UnitChoice {
  unit_id: number
  product_id: number
  product_name: string
  unit_name: string
  price: number
  excluded: boolean
  giftOnly: boolean
}

/** "Sản phẩm · đơn vị" để chọn điều kiện/quà, kèm cờ promo_excluded / is_gift_only. */
export function useUnitChoices() {
  return useQuery({
    queryKey: ['admin', 'gift-unit-choices'],
    staleTime: 30_000,
    queryFn: async () => {
      const r = await unwrap(api.GET('/products', { params: { query: { limit: 200 } } }))
      return (r.items ?? []).flatMap((p) =>
        (p.units ?? []).map((u): UnitChoice => {
          const f = p as { promo_excluded?: boolean; is_gift_only?: boolean }
          return {
            unit_id: u.id ?? 0, product_id: p.id ?? 0, product_name: p.name ?? '', unit_name: u.name ?? '', price: u.price ?? 0,
            excluded: f.promo_excluded === true, giftOnly: f.is_gift_only === true,
          }
        }),
      )
    },
  })
}
