import { useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'

export type Order = Schemas['Order']
/** Mock/BE trả thêm returned_qty mỗi dòng (spec chưa có → Spec issue). */
export type OrderItem = NonNullable<Order['items']>[number] & { returned_qty?: number }

export const orderKeys = {
  all: ['orders'] as const,
  one: (id: number) => ['order', id] as const,
  newWeb: ['orders', 'new-web'] as const,
}

/** Số đơn web NEW, poll 15s (chuông trên menu). */
export function useNewWebOrderCount() {
  return useQuery({
    queryKey: orderKeys.newWeb,
    queryFn: async () => {
      const r = await unwrap(api.GET('/orders', { params: { query: { channel: 'WEB', status: 'NEW', limit: 200 } } }))
      return r.items?.length ?? 0
    },
    refetchInterval: 15_000,
    staleTime: 10_000,
  })
}
