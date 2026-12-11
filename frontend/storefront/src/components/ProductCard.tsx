import { useEffect, useRef, useState } from 'react'
import { useStore } from '@nanostores/react'
import type { Product } from '../lib/types'
import { formatVND, imgSrcSet } from '../lib/format'
import { MIN_PCT, clockOffset, displayUnit, flashLive, flashRemainingMs, formatClock, isSoldOut, salePct, savingsLabel, splitLabels } from '../lib/card'
import { addToCart, cart, setQty } from '../lib/cart'
import { showToast } from '../lib/toast'
import { useFresh } from '../lib/fresh'
import { LabelGlyph, LabelIcon } from './LabelIcon'
import { CardGiftStrip } from './GiftPromo'
import { CompareToggle } from './CompareToggle'

export { isSoldOut }

/** server_now chỉ tin được khi payload mới (lệch ≤ 10 phút); payload SSG cũ → dùng đồng hồ máy khách. */
const MAX_TRUSTED_SKEW = 10 * 60_000

interface Props {
  product: Product
  eager?: boolean
  /** Ghi đè hành vi thêm giỏ (mặc định: addToCart + toast). */
  onAdd?: (p: Product) => void
}

function useFlash(p: Product) {
  const f = p.flash
  const [now, setNow] = useState<number | null>(null)
  const offset = useRef(0)
  useEffect(() => {
    if (!f) return
    const o = clockOffset(f)
    offset.current = Math.abs(o) <= MAX_TRUSTED_SKEW ? o : 0
    const tick = () => setNow(Date.now())
    tick()
    const id = setInterval(tick, 1000)
    return () => clearInterval(id)
  }, [f])
  if (!f) return { live: false, clock: '', sold: 0, limit: 0 }
  // Trước khi hydrate: coi như còn hiệu lực (khớp HTML SSG), đồng hồ hiển thị --:--:--.
  const rem = now === null ? 1 : flashRemainingMs(f, offset.current, now)
  return { live: flashLive(f, rem), clock: now === null ? '--:--:--' : formatClock(rem), sold: f.sold_qty, limit: f.qty_limit }
}

function LabelRail({ labels }: { labels: Product['labels'] }) {
  const { shown, rest } = splitLabels(labels)
  const [open, setOpen] = useState(false)
  if (!shown.length) return null
  return (
    <div className="absolute right-2 top-2 z-10 flex flex-col items-center gap-1.5" data-testid="label-rail">
      {shown.map((l) => (
        <LabelIcon key={l.code} label={l} />
      ))}
      {rest.length > 0 && (
        <div className="relative -my-2">
          <button
            type="button"
            aria-label={`Còn ${rest.length} nhãn khác`}
            aria-expanded={open}
            onClick={() => setOpen((v) => !v)}
            className="flex h-11 w-11 items-center justify-center rounded-full border-0 bg-transparent p-0"
          >
            <span className="flex h-7 w-7 items-center justify-center rounded-full bg-white text-xs font-bold text-ink-2 shadow-[0_1px_4px_rgba(31,26,36,.22)]">+{rest.length}</span>
          </button>
          {open && (
            <ul className="absolute right-0 top-11 z-20 m-0 flex w-44 list-none flex-col gap-1.5 rounded-xl bg-white p-2.5 text-xs shadow-lg">
              {rest.map((l) => (
                <li key={l.code} className="flex items-start gap-1.5">
                  <LabelGlyph iconKey={l.icon_key} size={14} />
                  <span>
                    <b>{l.name}</b>
                    {l.description && <span className="block text-muted">{l.description}</span>}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}

function CartControl({ p, onAdd }: { p: Product; onAdd?: (p: Product) => void }) {
  const unit = p.units.find((u) => u.in_stock)
  const lines = useStore(cart)
  const line = unit ? lines.find((l) => l.unit_id === unit.unit_id) : undefined
  const [stepper, setStepper] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  const arm = () => {
    clearTimeout(timer.current)
    timer.current = setTimeout(() => setStepper(false), 3000)
  }
  if (!unit) {
    return (
      <button type="button" disabled aria-label={`${p.name} đã hết hàng`} className="btn !min-h-11 border-0 bg-gray-100 text-sm text-gray-500">
        Hết hàng
      </button>
    )
  }
  const add = () => {
    if (onAdd) onAdd(p)
    else {
      addToCart({ unit_id: unit.unit_id, slug: p.slug, name: p.name, unit_name: unit.name, price: unit.price, compare_at: unit.compare_at_price, image: p.image })
      showToast(`Đã thêm ${p.name} vào giỏ`)
    }
    setStepper(true)
    arm()
  }
  if (stepper && line) {
    return (
      <div className="flex min-h-11 items-center justify-between rounded-xl border border-brand-700 bg-white" data-testid="card-stepper">
        <button
          type="button"
          aria-label={`Bớt ${p.name}`}
          className="flex h-11 w-11 items-center justify-center rounded-xl border-0 bg-transparent text-xl font-semibold text-brand-700"
          onClick={() => {
            setQty(unit.unit_id, line.qty - 1)
            if (line.qty - 1 <= 0) setStepper(false)
            else arm()
          }}
        >
          −
        </button>
        <b aria-label={`${line.qty} trong giỏ`}>{line.qty}</b>
        <button
          type="button"
          aria-label={`Thêm một ${p.name}`}
          className="flex h-11 w-11 items-center justify-center rounded-xl border-0 bg-transparent text-xl font-semibold text-brand-700"
          onClick={add}
        >
          +
        </button>
      </div>
    )
  }
  return (
    <button type="button" onClick={add} aria-label={`Thêm ${p.name} vào giỏ`} className="btn btn-primary !min-h-11 gap-1.5 text-sm">
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M6 6h15l-1.5 9h-12z" />
        <path d="M6 6 5 3H2" />
        <circle cx="9" cy="20" r="1.5" />
        <circle cx="18" cy="20" r="1.5" />
      </svg>
      Thêm vào giỏ
    </button>
  )
}

export function ProductCard({ product, eager, onAdd }: Props) {
  const p = useFresh(product)
  const unit = displayUnit(p)
  const soldOut = isSoldOut(p)
  const flash = useFlash(p)
  const pct = unit && !soldOut ? salePct(unit.compare_at_price, unit.price) : 0
  const hasDiscount = !soldOut && pct > 0
  const save = unit && !soldOut ? savingsLabel(unit.compare_at_price, unit.price) : null
  const baseUnit = p.units[0]
  const unitSuffix = unit && baseUnit && unit.unit_id !== baseUnit.unit_id ? ` / ${unit.name}` : ''
  const showFlash = flash.live && !soldOut

  return (
    <li className="relative flex flex-col overflow-hidden rounded-[14px] border border-line-soft bg-white" data-flash={showFlash ? '1' : undefined}>
      {showFlash && (
        <div className="flex min-h-7 items-center justify-between bg-gradient-to-r from-[#e11d48] to-[#f97316] px-2.5 text-xs font-bold text-white" data-testid="card-flash">
          <span>⚡ FLASH</span>
          <span className="tabular-nums" aria-label="Thời gian còn lại">
            {flash.clock}
          </span>
        </div>
      )}
      <div className="relative">
        <a href={`/san-pham/${p.slug}`} tabIndex={-1} aria-hidden="true" className="block">
          <div className={`aspect-square overflow-hidden bg-brand-50 ${soldOut ? 'grayscale' : ''}`}>
            <img
              src={p.image}
              srcSet={imgSrcSet(p.image)}
              sizes="(min-width:1024px) 25vw, 50vw"
              alt={p.name}
              width={400}
              height={400}
              loading={eager ? 'eager' : 'lazy'}
              decoding="async"
              className={`h-full w-full object-cover ${soldOut ? 'opacity-55' : ''}`}
            />
          </div>
        </a>
        {hasDiscount && pct >= MIN_PCT && (
          <span
            className="pointer-events-none absolute left-0 top-0 z-10 flex flex-col items-center rounded-br-[14px] bg-gradient-to-br from-[#f43f5e] to-[#e11d48] px-2 py-1 leading-none text-white"
            data-testid="pct-badge"
            aria-label={`Giảm ${pct}%`}
          >
            <span className="text-[10px] font-semibold">GIẢM</span>
            <b className="text-sm">-{pct}%</b>
          </span>
        )}
        {soldOut && (
          <span className="pointer-events-none absolute inset-0 flex items-center justify-center">
            <span className="rounded-full bg-ink/80 px-3 py-1 text-sm font-semibold text-white" data-testid="sold-out-overlay">
              Hết hàng
            </span>
          </span>
        )}
        <LabelRail labels={p.labels} />
        <CompareToggle product={p} />
      </div>
      <div className="flex flex-1 flex-col gap-1.5 p-2.5 sm:p-3">
        <a href={`/san-pham/${p.slug}`} className="flex flex-1 flex-col gap-1.5 text-ink no-underline" data-testid="product-link">
          <span className="line-clamp-2 min-h-[2.5rem] font-semibold leading-5">{p.name}</span>
          {showFlash && flash.limit > 0 && (
            <span
              className="relative h-4 overflow-hidden rounded-full bg-rose-100"
              role="progressbar"
              aria-valuenow={Math.min(100, Math.round((flash.sold / flash.limit) * 100))}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-label="Đã bán"
              data-testid="card-sold-bar"
            >
              <i className="absolute inset-y-0 left-0 bg-gradient-to-r from-[#fb7185] to-[#fb923c]" style={{ width: `${Math.min(100, (flash.sold / flash.limit) * 100)}%` }} />
              <span className="relative flex h-full items-center justify-center text-[10px] font-bold text-ink">
                Đã bán {flash.sold}/{flash.limit}
              </span>
            </span>
          )}
          <b className={`text-base ${hasDiscount ? 'text-[#e11d48]' : 'text-brand-800'}`}>
            {unit ? formatVND(unit.price) : 'Liên hệ'}
            {unitSuffix && <span className="text-xs font-medium text-muted">{unitSuffix}</span>}
          </b>
          <span className="flex min-h-5 flex-wrap items-center gap-x-2 gap-y-0.5">
            {hasDiscount && unit?.compare_at_price && <s className="text-[13px] text-[#7a7381]">{formatVND(unit.compare_at_price)}</s>}
            {hasDiscount && save && <span className="rounded-full bg-mint-50 px-2 text-[11px] font-semibold leading-5 text-mint-800">Tiết kiệm {save}</span>}
          </span>
          <CardGiftStrip promos={p.gift_promos ?? []} />
        </a>
        <CartControl p={p} onAdd={onAdd} />
      </div>
    </li>
  )
}
