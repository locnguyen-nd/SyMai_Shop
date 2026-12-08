import { useEffect, useState } from 'react'
import { fetchActiveCampaigns } from '../../lib/api'
import { GiftIcon } from './shared'

/** Banner ở trang đặt hàng thành công: chỉ hiện khi có chương trình WHEEL đang chạy (lỗi mạng thì ẩn, không ảnh hưởng đơn). */
export default function WheelBanner() {
  const [name, setName] = useState<string | null>(null)
  useEffect(() => {
    let alive = true
    fetchActiveCampaigns()
      .then((l) => alive && setName(l.find((c) => c.kind === 'WHEEL')?.name ?? null))
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])
  if (!name) return null
  return (
    <a href="/vong-quay" data-testid="wheel-banner" className="flex w-full items-center gap-3 rounded-2xl bg-gradient-to-r from-brand-700 to-brand-400 p-3 text-left !text-white no-underline">
      <GiftIcon className="h-12 w-12 flex-none" />
      <span className="min-w-0 flex-1">
        <b className="block">Quay vòng quay may mắn!</b>
        <span className="text-sm opacity-95">{name}: đơn của bạn đủ điều kiện nhận lượt quay sau khi thanh toán hoặc giao xong.</span>
      </span>
      <span className="flex-none font-semibold" aria-hidden="true">›</span>
    </a>
  )
}
