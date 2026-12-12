import { Navigate, useParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { Spinner, ErrorState } from '../../components/Card'
import { NotFoundPage } from '../../pages/StatusPages'
import { call } from '../admin/http'
import { OrderDetailPage } from './OrderDetailPage'

/**
 * /orders/:ref — ref là id số (như cũ) hoặc mã đơn (SM2612120004, link trong tin Zalo/Messenger).
 * Mã đơn được tra bằng /orders/lookup rồi chuyển sang /orders/:id.
 */
export function OrderRoute() {
  const ref = useParams().ref ?? ''
  const isId = /^\d+$/.test(ref)
  const q = useQuery({
    queryKey: ['order-by-code', ref],
    enabled: !isId && ref !== '',
    queryFn: async () => {
      const r = await call<{ id: number; code: string }[] | { items: { id: number; code: string }[] }>('GET', `/orders/lookup?q=${encodeURIComponent(ref)}`)
      const list = Array.isArray(r) ? r : r.items
      return list.find((o) => o.code.toLowerCase() === ref.toLowerCase())?.id ?? null
    },
  })
  if (isId) return <OrderDetailPage />
  if (q.isLoading) return <Spinner />
  if (q.error) return <ErrorState error={q.error} onRetry={() => void q.refetch()} />
  if (q.data == null) return <NotFoundPage />
  return <Navigate to={`/orders/${q.data}`} replace />
}
