import { useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import type { PendingScan } from './logic'

export type Stocktake = Schemas['Stocktake']
export type Status = NonNullable<Stocktake['status']>

export const STATUS_LABEL: Record<Status, string> = {
  COUNTING: 'Đang đếm',
  REVIEW: 'Chờ duyệt',
  APPLIED: 'Đã cập nhật tồn',
  CANCELLED: 'Đã hủy',
}
export const STATUS_TONE: Record<Status, 'brand' | 'warning' | 'success' | 'neutral'> = {
  COUNTING: 'brand',
  REVIEW: 'warning',
  APPLIED: 'success',
  CANCELLED: 'neutral',
}

export const stKeys = {
  list: ['stocktakes'] as const,
  one: (id: number) => ['stocktake', id] as const,
  variance: (id: number) => ['stocktake-variance', id] as const,
}

export const useStocktakes = (cursor?: string, limit = 50) =>
  useQuery({
    queryKey: [...stKeys.list, cursor, limit],
    queryFn: () => unwrap(api.GET('/inventory/stocktakes', { params: { query: { cursor, limit } } })),
  })

export const useStocktake = (id: number) =>
  useQuery({
    queryKey: stKeys.one(id),
    queryFn: () => unwrap(api.GET('/inventory/stocktakes/{id}', { params: { path: { id } } })),
    refetchInterval: 8000,
  })

export const useVariance = (id: number) =>
  useQuery({
    queryKey: stKeys.variance(id),
    queryFn: () => unwrap(api.GET('/inventory/stocktakes/{id}/variance', { params: { path: { id }, query: { filter: 'all' } } })),
    refetchInterval: 8000, // thấy lượt đếm của máy khác
  })

/** Gửi 1 lượt đếm (idempotent theo client_scan_id). Ném ApiError (có .status) khi lỗi. */
export const sendScan = (s: PendingScan) =>
  unwrap(
    api.POST('/inventory/stocktakes/{id}/scans', {
      params: { path: { id: s.stocktake_id } },
      body: {
        client_scan_id: s.client_scan_id, barcode: s.barcode, unit_id: s.unit_id, qty: s.qty, device_id: s.device_id, batch_id: s.batch_id,
        batch_code: s.batch_id == null ? s.batch_code : undefined,
        expiry_date: s.batch_id == null ? (s.expiry_date ?? undefined) : undefined,
      },
    }),
  )
