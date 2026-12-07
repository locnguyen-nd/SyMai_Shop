import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'

export const labelKeys = { all: ['labels'] as const }

/** Danh sách nhãn (kể cả đã tắt) kèm product_count. STAFF cũng đọc được. */
export function useLabels(enabled = true) {
  return useQuery({ queryKey: labelKeys.all, enabled, queryFn: () => unwrap(api.GET('/admin/labels')), staleTime: 30_000 })
}
