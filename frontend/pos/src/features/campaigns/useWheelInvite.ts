import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { SHOP_RECEIPT } from '../../components/receipt/config'
import { campaignApi } from './api'

/** Có chương trình WHEEL đang chạy thì trả {name,url} để in QR mời quay ở chân hóa đơn; lỗi mạng = không in. */
export function useWheelInvite(): { name: string; url: string } | null {
  const q = useQuery({ queryKey: ['store', 'campaigns', 'active'], queryFn: () => campaignApi.active(), staleTime: 5 * 60_000, retry: false })
  const w = q.data?.items.find((c) => c.kind === 'WHEEL')
  const name = w?.name
  return useMemo(() => (name ? { name, url: SHOP_RECEIPT.wheelUrl } : null), [name])
}
