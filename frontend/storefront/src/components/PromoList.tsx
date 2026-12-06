import { useEffect, useState } from 'react'
import type { Promotion, Voucher } from '../lib/data'
import { PROMO_TYPE, compactVND, formatDate, formatDateShort, voucherBadge } from '../lib/format'
import { loadSavedVouchers, saveVoucher } from '../lib/storage'
import Countdown from './Countdown'

const TABS = [
  { key: 'all', label: 'Tất cả' },
  { key: 'sale', label: 'Giảm giá' },
  { key: 'gift', label: 'Quà tặng' },
  { key: 'combo', label: 'Combo' },
] as const

interface Props {
  promotions: Promotion[]
  vouchers: Voucher[]
  showVouchers: boolean
  showFlash: boolean
}

export default function PromoList({ promotions, vouchers, showVouchers, showFlash }: Props) {
  const [tab, setTab] = useState<(typeof TABS)[number]['key']>('all')
  const [saved, setSaved] = useState<string[]>([])
  useEffect(() => setSaved(loadSavedVouchers()), [])

  const rows = promotions
    .filter((p) => showFlash || p.type !== 'FLASH_SALE')
    .filter((p) => tab === 'all' || PROMO_TYPE[p.type ?? '']?.tab === tab)

  async function save(code: string) {
    setSaved(saveVoucher(code))
    try {
      await navigator.clipboard.writeText(code)
    } catch {
      /* clipboard bị chặn: mã vẫn được lưu */
    }
  }

  return (
    <div className="flex flex-col gap-5">
      <div role="tablist" aria-label="Loại ưu đãi" className="flex gap-2 overflow-x-auto">
        {TABS.map((t) => (
          <button key={t.key} role="tab" type="button" aria-selected={tab === t.key} aria-pressed={tab === t.key} className="chip" onClick={() => setTab(t.key)}>
            {t.label}
          </button>
        ))}
      </div>

      {showVouchers && vouchers.length > 0 && (
        <section aria-labelledby="h-voucher" className="flex flex-col gap-2">
          <h2 id="h-voucher" className="m-0 text-lg font-bold">
            Mã giảm giá của bạn
          </h2>
          <ul className="m-0 grid list-none gap-2 p-0 md:grid-cols-2">
            {vouchers.map((v) => (
              <li key={v.code} className="flex items-center gap-3 rounded-xl border border-dashed border-brand-300 bg-white p-3" data-testid="voucher">
                <span className="flex w-20 flex-none flex-col items-center rounded-lg bg-brand-50 py-2 text-center">
                  <b className="text-lg text-brand-800">{voucherBadge(v)}</b>
                  {!!v.min_order && <span className="text-[11px] text-muted">Đơn từ {compactVND(v.min_order)}</span>}
                </span>
                <span className="flex flex-1 flex-col text-sm">
                  <b>{v.name}</b>
                  <span className="text-muted">
                    Mã: <b className="text-ink">{v.code}</b> · HSD {formatDate(v.ends_at!)}
                  </span>
                  {v.remaining != null && <span className="text-xs text-mint-700">Còn {v.remaining} lượt</span>}
                </span>
                <button type="button" className="btn btn-primary !min-h-11 text-sm" disabled={saved.includes(v.code!)} onClick={() => save(v.code!)}>
                  {saved.includes(v.code!) ? 'Đã lưu' : 'Lưu mã'}
                </button>
              </li>
            ))}
          </ul>
          <p className="m-0 text-xs text-muted">Mã đã lưu sẽ được gợi ý khi đặt hàng. Mỗi số điện thoại có giới hạn lượt dùng.</p>
        </section>
      )}

      <section aria-labelledby="h-prog" className="flex flex-col gap-2">
        <h2 id="h-prog" className="m-0 text-lg font-bold">
          Chương trình đang diễn ra
        </h2>
        {rows.length === 0 && <p className="m-0 rounded-xl bg-white p-4 text-muted">Chưa có chương trình thuộc nhóm này.</p>}
        <ul className="m-0 grid list-none gap-3 p-0 md:grid-cols-2">
          {rows.map((p) => (
            <li key={p.slug} className="overflow-hidden rounded-2xl border border-line-soft bg-white">
              <a href={`/khuyen-mai/${p.slug}`} className="flex flex-col text-ink no-underline">
                <span className="flex items-center justify-between gap-2 bg-gradient-to-r from-brand-700 to-brand-400 px-4 py-3 text-white">
                  <b>{p.name}</b>
                  <span className="rounded-full bg-white/20 px-2 py-0.5 text-xs">{PROMO_TYPE[p.type ?? '']?.label}</span>
                </span>
                <span className="flex flex-col gap-1 p-4 text-sm">
                  <span>{p.description}</span>
                  <span className="text-xs text-muted">
                    {formatDateShort(p.starts_at!)} – {formatDate(p.ends_at!)} · Áp dụng online và tại shop
                  </span>
                  {showFlash && p.type === 'FLASH_SALE' && (
                    <span className="flex items-center gap-2">
                      Kết thúc sau <Countdown endsAt={p.ends_at!} />
                    </span>
                  )}
                  <span className="inline-flex min-h-11 items-center font-semibold text-brand-700">Xem {p.items?.length ?? 0} sản phẩm →</span>
                </span>
              </a>
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}

