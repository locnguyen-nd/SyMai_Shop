import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { env } from '../../lib/env'

export type Einvoice = Schemas['Einvoice']
export type EinvoiceBuyer = Schemas['EinvoiceBuyer']
export type EinvoiceMode = 'OFF' | 'ALL' | 'ON_REQUEST'

export const einvoiceKeys = {
  mode: ['einvoice', 'mode'] as const,
  order: (orderId: number) => ['einvoice', 'order', orderId] as const,
  list: ['einvoices'] as const,
  report: ['einvoice', 'report'] as const,
}

/** Chế độ hiệu lực (cờ `einvoice` tắt = OFF) từ /settings/public — STAFF cũng đọc được. Lỗi mạng = OFF. */
export function useEinvoiceMode() {
  return useQuery({
    queryKey: einvoiceKeys.mode,
    staleTime: 60_000,
    queryFn: async (): Promise<EinvoiceMode> => {
      try {
        const r = await fetch(`${env.apiBase}/settings/public`, { cache: 'no-cache' })
        if (!r.ok) return 'OFF'
        const j = (await r.json()) as { einvoice_mode?: string }
        return j.einvoice_mode === 'ALL' || j.einvoice_mode === 'ON_REQUEST' ? j.einvoice_mode : 'OFF'
      } catch {
        return 'OFF'
      }
    },
  })
}

export interface OrderEinvoice { current?: Einvoice; history?: Einvoice[] }

/** Hóa đơn của đơn; 404 = chưa có. Poll mỗi 3s khi còn PENDING/SUBMITTED, tối đa `maxMs`. */
export function useOrderEinvoice(orderId: number | undefined, opts: { poll?: boolean; maxMs?: number } = {}) {
  const [started] = useState(() => Date.now())
  return useQuery({
    queryKey: einvoiceKeys.order(orderId ?? 0),
    enabled: !!orderId,
    retry: false,
    queryFn: async (): Promise<OrderEinvoice | null> => {
      const r = await api.GET('/orders/{id}/einvoice', { params: { path: { id: orderId! } } })
      if (r.response.status === 404) return null
      return unwrap(Promise.resolve(r)) as Promise<OrderEinvoice>
    },
    refetchInterval: (q) => {
      if (!opts.poll) return false
      const st = q.state.data?.current?.status
      if (st && st !== 'PENDING' && st !== 'SUBMITTED') return false
      return Date.now() - started < (opts.maxMs ?? 30_000) ? 3_000 : false
    },
  })
}

export const STATUS_LABEL: Record<string, string> = {
  PENDING: 'Đang chờ xuất',
  SUBMITTED: 'Đang xử lý',
  ISSUED: 'Đã xuất',
  FAILED: 'Lỗi, đang thử lại',
  NEEDS_ACTION: 'Cần xử lý',
  CANCELLED: 'Đã hủy',
  SKIPPED: 'Bỏ qua',
}
export const STATUS_TONE: Record<string, 'neutral' | 'danger' | 'warning' | 'success' | 'brand'> = {
  PENDING: 'warning', SUBMITTED: 'warning', ISSUED: 'success', FAILED: 'warning', NEEDS_ACTION: 'danger', CANCELLED: 'neutral', SKIPPED: 'neutral',
}
export const KIND_LABEL: Record<string, string> = { ISSUE: 'Phát hành', REPLACE: 'Thay thế', ADJUST: 'Điều chỉnh' }

/** MST hợp lệ: 10 hoặc 13 số (rỗng = bán cho người tiêu dùng). */
export const isTaxCode = (v: string) => /^(\d{10}|\d{13})$/.test(v.trim())
