import type { GiftPromoPublic, QuoteGift, QuoteHint, QuoteWarning } from '@symai/api'
import { LabelGlyph } from './LabelIcon'
import { cardGiftText, firstGiftImage, giftOutWarnings, hintText, visibleHints } from '../lib/gifts'
import { formatDate } from '../lib/format'

/** Một dải nhỏ trên card: "Mua 2 tặng 1 …" + ảnh quà. Trả null nếu SP không có KM tặng quà. */
export function CardGiftStrip({ promos }: { promos: GiftPromoPublic[] }) {
  const t = cardGiftText(promos)
  if (!t) return null
  const img = firstGiftImage(promos)
  return (
    <span className="flex items-center gap-1.5 rounded-lg bg-brand-50 px-1.5 py-1 text-[12px] font-semibold leading-4 text-brand-800" data-testid="card-gift">
      {img ? (
        <img src={img} alt="" width={24} height={24} loading="lazy" className="h-6 w-6 shrink-0 rounded-md bg-white object-cover" />
      ) : (
        <LabelGlyph iconKey="gift" size={16} />
      )}
      <span className="line-clamp-2">
        {t.text}
        {t.more > 0 && <span className="font-medium text-muted"> +{t.more} KM</span>}
      </span>
    </span>
  )
}

/** Khối "Quà tặng khi mua" ở trang sản phẩm: tên KM, câu tóm tắt, ảnh + số lượng quà, hạn. */
export function GiftPromoBox({ promos }: { promos: GiftPromoPublic[] }) {
  if (!promos.length) return null
  return (
    <section aria-label="Quà tặng khi mua" data-testid="gift-promos" className="flex flex-col gap-2 rounded-2xl border border-brand-300 bg-brand-50 p-3">
      <h2 className="m-0 flex items-center gap-1.5 text-base font-bold text-brand-800">
        <LabelGlyph iconKey="gift" size={20} />
        Quà tặng khi mua
      </h2>
      {promos.map((p) => (
        <div key={p.promotion_id} className="flex flex-col gap-1.5 rounded-xl bg-white p-2.5">
          <b className="text-brand-800">{p.summary || p.name}</b>
          <ul className="m-0 flex list-none flex-wrap gap-2 p-0">
            {p.gifts.map((g, i) => (
              <li key={i} className="flex items-center gap-2 rounded-lg border border-line-soft px-2 py-1">
                {g.image_url && <img src={g.image_url} alt="" width={40} height={40} loading="lazy" className="h-10 w-10 rounded-md bg-brand-50 object-cover" />}
                <span className="text-sm">
                  {g.name} <b>× {g.qty}</b>
                </span>
              </li>
            ))}
          </ul>
          {p.ends_at && <span className="text-xs text-muted">Đến hết {formatDate(p.ends_at)} hoặc khi hết quà.</span>}
        </div>
      ))}
    </section>
  )
}

/** Dòng quà trong giỏ: nhãn "Tặng", giá 0, không chỉnh/xóa. */
export function CartGiftLines({ gifts }: { gifts: QuoteGift[] }) {
  if (!gifts.length) return null
  return (
    <ul className="m-0 flex list-none flex-col gap-2 p-0" aria-label="Quà tặng kèm" data-testid="gift-lines">
      {gifts.map((g) => (
        <li key={`${g.promotion_id}-${g.unit_id}`} data-testid="gift-line" className="flex items-center gap-3 rounded-xl border border-dashed border-brand-300 bg-brand-50 p-2.5">
          {g.image_url ? (
            <img src={g.image_url} alt="" width={44} height={44} loading="lazy" className="h-11 w-11 shrink-0 rounded-lg bg-white object-cover" />
          ) : (
            <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg bg-white text-brand-700">
              <LabelGlyph iconKey="gift" size={22} />
            </span>
          )}
          <span className="min-w-0 flex-1">
            <span className="block">
              <span className="mr-1.5 rounded-full bg-brand-700 px-2 py-0.5 text-[11px] font-bold uppercase text-white">Tặng</span>
              {g.product_name} · {g.unit_name}
            </span>
            <span className="block text-xs text-muted">{g.promotion_name}</span>
          </span>
          <span className="text-right">
            <b className="block">× {g.qty}</b>
            <span className="text-sm font-semibold text-mint-700">0đ</span>
          </span>
        </li>
      ))}
    </ul>
  )
}

/** Gợi ý "Mua thêm N để nhận quà" + cảnh báo "Quà đã hết". */
export function GiftNotices({ hints, warnings }: { hints: QuoteHint[]; warnings: QuoteWarning[] }) {
  const hs = visibleHints(hints)
  const ws = giftOutWarnings(warnings)
  if (!hs.length && !ws.length) return null
  return (
    <div className="flex flex-col gap-2" data-testid="gift-notices">
      {hs.map((h) => (
        <p key={h.promotion_id} role="status" data-testid="gift-hint" className="m-0 flex items-start gap-2 rounded-xl bg-mint-50 px-3 py-2 text-mint-800">
          <LabelGlyph iconKey="gift" size={18} />
          <span>{hintText(h)}</span>
        </p>
      ))}
      {ws.map((w) => (
        <p key={w.promotion_id} role="alert" data-testid="gift-out" className="m-0 rounded-xl bg-amber-50 px-3 py-2 text-amber-800">
          Quà đã hết: {w.message || 'chương trình tặng quà này tạm hết quà, đơn vẫn đặt được nhưng không kèm quà.'}
        </p>
      ))}
    </div>
  )
}

/** Danh sách quà ở trang thành công / tra cứu đơn. */
export function OrderGifts({ gifts }: { gifts: { name: string; unit?: string; qty: number }[] }) {
  if (!gifts.length) return null
  return (
    <section aria-label="Quà tặng kèm" data-testid="order-gifts" className="w-full rounded-xl border border-brand-300 bg-brand-50 p-3 text-left">
      <b className="mb-1 flex items-center gap-1.5 text-brand-800">
        <LabelGlyph iconKey="gift" size={18} />
        Quà tặng kèm đơn này
      </b>
      <ul className="m-0 list-none p-0">
        {gifts.map((g, i) => (
          <li key={i} className="flex justify-between gap-2 py-0.5">
            <span>
              <span className="mr-1.5 rounded-full bg-brand-700 px-2 py-0.5 text-[11px] font-bold uppercase text-white">Tặng</span>
              {g.name}
              {g.unit ? ` (${g.unit})` : ''} × {g.qty}
            </span>
            <span className="font-semibold text-mint-700">0đ</span>
          </li>
        ))}
      </ul>
    </section>
  )
}
