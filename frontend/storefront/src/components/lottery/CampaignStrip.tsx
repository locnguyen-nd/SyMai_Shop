import { useEffect, useState } from 'react'
import type { PublicCampaign } from '@symai/api'
import { fetchActiveCampaigns } from '../../lib/api'
import { formatDateVN } from '../../lib/campaigns'
import { GiftIcon } from './shared'

const HREF = { NUMBER: '/lay-so', WHEEL: '/vong-quay' } as const
const CTA = { NUMBER: 'Lấy số may mắn', WHEEL: 'Quay ngay' } as const

/** Dải banner trang chủ: lấy chương trình đang chạy lúc khách mở trang (trang chủ là tĩnh nên không dựa vào dữ liệu lúc build). Lỗi/không có thì ẩn. */
export default function CampaignStrip() {
  const [list, setList] = useState<PublicCampaign[]>([])
  useEffect(() => {
    let alive = true
    fetchActiveCampaigns()
      .then((l) => alive && setList(l.filter((c) => !c.announced_at)))
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])
  if (list.length === 0) return null
  return (
    <div className="mb-3 flex flex-col gap-2" data-testid="campaign-strip">
      {list.map((c) => (
        <a key={c.id} href={HREF[c.kind]} className="flex items-center gap-3 rounded-2xl bg-gradient-to-r from-brand-700 to-brand-400 p-3 text-left !text-white no-underline">
          <GiftIcon className="h-12 w-12 flex-none" />
          <span className="min-w-0 flex-1">
            <b className="block truncate">{c.name}</b>
            <span className="text-sm opacity-95">{c.kind === 'NUMBER' ? 'Lấy số quay thưởng' : 'Vòng quay may mắn'} · đến {formatDateVN(c.ends_at)}</span>
          </span>
          <span className="flex-none rounded-full bg-white px-3 py-1.5 text-sm font-bold text-brand-700">{CTA[c.kind]}</span>
        </a>
      ))}
    </div>
  )
}
