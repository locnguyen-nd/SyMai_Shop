import { useEffect, useState } from 'react'
import type { Product } from '../lib/types'
import { formatVND } from '../lib/format'
import { addToCart } from '../lib/cart'
import { useFresh } from '../lib/fresh'
import { track } from '../lib/analytics'
import { GiftPromoBox } from './GiftPromo'
import { CompareToggle } from './CompareToggle'
import { FREE_SHIP_TEXT, messengerAskLink, zaloAskLink } from '../lib/config'

/** Island chi tiết SP: chọn đơn vị (Lon/Thùng), số lượng, thêm giỏ, hỏi Zalo/Messenger. */
export default function ProductBuy({ product }: { product: Product }) {
  const p = useFresh(product)
  useEffect(() => track('view_item', { slug: product.slug }), [product.slug])
  const firstInStock = p.units.find((u) => u.in_stock) ?? p.units[0]
  const [unitId, setUnitId] = useState(firstInStock?.unit_id)
  const [qty, setQty] = useState(1)
  const [added, setAdded] = useState(false)
  const unit = p.units.find((u) => u.unit_id === unitId) ?? firstInStock
  const soldOut = !unit?.in_stock
  if (!unit) return null

  const saving = unit.compare_at_price && unit.compare_at_price > unit.price ? unit.compare_at_price - unit.price : 0

  const add = () => {
    addToCart({ unit_id: unit.unit_id, slug: p.slug, name: p.name, unit_name: unit.name, price: unit.price, compare_at: unit.compare_at_price, image: p.image }, qty)
    setAdded(true)
  }

  return (
    <>
      <div className="flex items-baseline gap-2">
        <b className="text-2xl text-brand-800" data-testid="price">
          {formatVND(unit.price)}
        </b>
        {saving > 0 && <s className="text-muted">{formatVND(unit.compare_at_price!)}</s>}
      </div>

      <GiftPromoBox promos={p.gift_promos ?? []} />

      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="mb-1.5 text-sm text-muted">Chọn quy cách</legend>
        {p.units.map((u) => {
          const on = u.unit_id === unit.unit_id
          const save = u.compare_at_price && u.compare_at_price > u.price ? u.compare_at_price - u.price : 0
          return (
            <label
              key={u.unit_id}
              className={`flex min-h-14 items-center gap-3 rounded-xl p-3 ${on ? 'border-2 border-brand-700 bg-brand-50' : 'border border-line bg-white'} ${u.in_stock ? '' : 'opacity-60'}`}
            >
              <input
                type="radio"
                name="unit"
                className="h-5 w-5 accent-brand-700"
                checked={on}
                disabled={!u.in_stock}
                onChange={() => {
                  setUnitId(u.unit_id)
                  setAdded(false)
                }}
              />
              <span className="flex-1">
                <b>{u.name}</b>
                {save > 0 && (
                  <>
                    <br />
                    <span className="text-xs text-mint-700">Tiết kiệm {formatVND(save)}</span>
                  </>
                )}
                {!u.in_stock && (
                  <>
                    <br />
                    <span className="text-xs text-muted">Hết hàng</span>
                  </>
                )}
              </span>
              <b>{formatVND(u.price)}</b>
            </label>
          )
        })}
      </fieldset>

      <div className="flex items-center gap-3">
        <span className="text-muted">Số lượng</span>
        <button
          type="button"
          aria-label="Giảm"
          className="h-11 w-11 rounded-[10px] border border-line bg-white text-lg"
          onClick={() => setQty((q) => Math.max(1, q - 1))}
        >
          −
        </button>
        <b className="w-8 text-center" aria-live="polite" data-testid="qty">
          {qty}
        </b>
        <button
          type="button"
          aria-label="Tăng"
          className="h-11 w-11 rounded-[10px] border border-line bg-white text-lg"
          onClick={() => setQty((q) => Math.min(99, q + 1))}
        >
          +
        </button>
        <span className={`ml-auto text-sm ${soldOut ? 'text-muted' : 'text-mint-700'}`}>{soldOut ? 'Hết hàng' : 'Còn hàng'}</span>
      </div>

      <p className="m-0 text-sm font-medium text-mint-800" data-testid="free-ship">
        🚚 {FREE_SHIP_TEXT}
      </p>
      <div>
        <CompareToggle product={p} variant="text" />
      </div>

      {added && (
        <p role="status" className="m-0 rounded-xl bg-mint-50 px-3 py-2 text-mint-800">
          Đã thêm vào giỏ.{' '}
          <a href="/gio-hang" className="inline-flex min-h-11 items-center font-semibold">
            Xem giỏ hàng
          </a>
        </p>
      )}

      <div className="safe-bottom fixed inset-x-0 bottom-0 z-30 border-t border-line-soft bg-white px-4 pb-3 pt-3 md:static md:border-0 md:p-0">
        <div className="mx-auto flex max-w-6xl gap-2">
          <a
            href={zaloAskLink(p.name)}
            target="_blank"
            rel="noopener noreferrer"
            className="btn flex-1 border border-zalo !text-[#0052cc]"
          >
            Hỏi Zalo
          </a>
          <a
            href={messengerAskLink(p.name, `product_${p.slug}`)}
            target="_blank"
            rel="noopener noreferrer"
            className="btn flex-1 border border-messenger !text-[#6d28d9]"
          >
            Messenger
          </a>
          <button type="button" className="btn btn-primary flex-[2]" disabled={soldOut} onClick={add}>
            {soldOut ? 'Hết hàng' : 'Thêm vào giỏ'}
          </button>
        </div>
      </div>
    </>
  )
}
