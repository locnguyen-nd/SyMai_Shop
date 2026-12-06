import { useState } from 'react'
import type { Promotion } from '../lib/data'
import { addToCart } from '../lib/cart'
import { formatVND } from '../lib/format'

type PItem = NonNullable<Promotion['items']>[number]

/** Danh sách SP trong chương trình khuyến mãi + thêm giỏ (giá cuối do server tính lại). */
export default function PromoItems({ items, flash }: { items: PItem[]; flash: boolean }) {
  const [added, setAdded] = useState('')
  const add = (i: PItem) => {
    addToCart(
      { unit_id: i.unit_id!, slug: '', name: i.product_name!, unit_name: i.unit_name!, price: i.sale_price ?? i.price!, image: '/img/box.svg' },
      1,
    )
    setAdded(`Đã thêm ${i.product_name} vào giỏ`)
  }
  return (
    <div className="flex flex-col gap-3">
      {added && (
        <p role="status" className="m-0 rounded-xl bg-mint-50 px-3 py-2 text-mint-800">
          {added}.{' '}
          <a href="/gio-hang" className="inline-flex min-h-11 items-center font-semibold">
            Xem giỏ hàng
          </a>
        </p>
      )}
      <ul className="m-0 grid list-none gap-3 p-0 sm:grid-cols-2 lg:grid-cols-3">
        {items.map((i) => {
          const limit = i.qty_limit ?? 0
          const pct = limit ? Math.min(100, Math.round(((i.sold_qty ?? 0) / limit) * 100)) : 0
          const soldOut = !!limit && (i.sold_qty ?? 0) >= limit
          return (
            <li key={i.unit_id} className="flex flex-col gap-2 rounded-xl border border-line-soft bg-white p-3">
              <b>
                {i.product_name} · {i.unit_name}
              </b>
              <span className="flex items-baseline gap-2">
                <b className="text-brand-800">{formatVND(i.sale_price ?? i.price!)}</b>
                {i.sale_price != null && <s className="text-sm text-muted">{formatVND(i.price!)}</s>}
              </span>
              {i.gift && (
                <span className="badge self-start bg-brand-50 text-brand-800">
                  Tặng {i.gift.qty} {i.gift.name}
                </span>
              )}
              {flash && limit > 0 && (
                <span className="flex flex-col gap-1 text-xs text-muted">
                  <span className="h-2 overflow-hidden rounded-full bg-brand-100" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label="Đã bán">
                    <i className="block h-full bg-brand-700" style={{ width: `${pct}%` }} />
                  </span>
                  Đã bán {i.sold_qty}/{limit}
                </span>
              )}
              <button type="button" className="btn btn-primary !min-h-11 text-sm" disabled={soldOut} onClick={() => add(i)}>
                {soldOut ? 'Hết suất' : 'Thêm vào giỏ'}
              </button>
            </li>
          )
        })}
      </ul>
    </div>
  )
}
