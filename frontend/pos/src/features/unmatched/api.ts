import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'

export const unmatchedKey = ['unmatched-transfers'] as const

/** Hàng đợi CK chưa gán; poll 15s để huy hiệu cập nhật. */
export function useUnmatched() {
  return useQuery({
    queryKey: unmatchedKey,
    queryFn: () => unwrap(api.GET('/bank-transactions/unmatched', {})),
    refetchInterval: 15_000,
    staleTime: 10_000,
  })
}
