import type { Product } from '../lib/types'
import { formatVND, imgSrcSet } from '../lib/format'

export function isSoldOut(p: Product) {
  return p.units.every((u) => !u.in_stock)
}

/** Nhãn hiển thị trên thẻ: Date xa / Tặng quà / Hết hàng. */
export function cardBadges(p: Product) {
  const out: { text: string; cls: string }[] = []
  if (isSoldOut(p)) out.push({ text: 'Hết hàng', cls: 'bg-gray-100 text-gray-600' })
  if (p.far_expiry_label) out.push({ text: p.far_expiry_label, cls: 'bg-mint-50 text-mint-800' })
  if (p.tags.includes('GIFT')) out.push({ text: 'Tặng quà', cls: 'bg-brand-50 text-brand-800' })
  return out
}

interface Props {
  product: Product
  eager?: boolean
  onAdd?: (p: Product) => void
}

export function ProductCard({ product: p, eager, onAdd }: Props) {
  const unit = p.units.find((u) => u.in_stock) ?? p.units[0]
  const soldOut = isSoldOut(p)
  return (
    <li className="flex flex-col gap-1.5 rounded-[14px] border border-line-soft bg-white p-2.5 sm:p-3">
      <a href={`/san-pham/${p.slug}`} className="flex flex-col gap-1.5 text-ink no-underline" data-testid="product-link">
        <div className="aspect-square overflow-hidden rounded-[10px] bg-brand-50">
          <img
            src={p.image}
            srcSet={imgSrcSet(p.image)}
            sizes="(min-width:1024px) 25vw, 50vw"
            alt={`Ảnh ${p.name}`}
            width={400}
            height={400}
            loading={eager ? 'eager' : 'lazy'}
            decoding="async"
            className="h-full w-full object-cover"
          />
        </div>
        <span className="line-clamp-2 min-h-[2.5rem] font-semibold leading-5">{p.name}</span>
        <span className="flex min-h-6 flex-wrap gap-1">
          {cardBadges(p).map((b) => (
            <span key={b.text} className={`badge ${b.cls}`}>
              {b.text}
            </span>
          ))}
        </span>
        <b className="text-brand-800">{unit ? formatVND(unit.price) : 'Liên hệ'}</b>
      </a>
      {onAdd && (
        <button
          type="button"
          disabled={soldOut}
          onClick={() => onAdd(p)}
          aria-label={`Thêm ${p.name} vào giỏ`}
          className="btn btn-primary !min-h-11 text-sm"
        >
          {soldOut ? 'Hết hàng' : '+ Giỏ'}
        </button>
      )}
    </li>
  )
}
