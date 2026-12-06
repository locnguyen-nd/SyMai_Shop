import { formatDate, formatVND } from '../../lib/format'
import { Icon } from '../../components/Icon'
import { daysUntil, isNearExpiry } from './expiry'
import type { CartLine } from './cartStore'
import { lineTotal } from './money'

/** Một dòng giỏ: tên + HSD, ĐVT, SL, đơn giá, giảm giá, thành tiền, xóa. Vùng chạm ≥ 44px, chữ ≥ 16px. */
export function CartLineRow({
  line,
  index,
  selected,
  onSelect,
  onQty,
  onUnit,
  onDiscount,
  onRemove,
}: {
  line: CartLine
  index: number
  selected: boolean
  onSelect: () => void
  onQty: (qty: number) => void
  onUnit: (unitId: number) => void
  onDiscount: () => void
  onRemove: () => void
}) {
  const days = daysUntil(line.nearest_expiry)
  const near = isNearExpiry(line.nearest_expiry)
  const baseQty = line.qty * line.factor
  const short = line.available_base_qty > 0 && baseQty > line.available_base_qty
  const btn = 'inline-flex size-11 items-center justify-center rounded-[10px] border border-line bg-white text-xl font-semibold text-ink-2 hover:bg-brand-50'

  return (
    <li
      data-testid="cart-line"
      data-selected={selected || undefined}
      aria-label={`Dòng ${index + 1}: ${line.product_name}`}
      onClick={onSelect}
      onFocusCapture={onSelect}
      className={`flex flex-col gap-2 rounded-xl border bg-white p-3 ${selected ? 'border-brand-600 ring-2 ring-brand-100' : 'border-line'}`}
    >
      <div className="flex items-start gap-2">
        <span className="hidden w-6 shrink-0 pt-0.5 text-base text-muted xl:block">{index + 1}</span>
        <div className="min-w-0 flex-1 text-base">
          <b className="block">{line.product_name}</b>
          {line.nearest_expiry && (
            <span data-testid="expiry-note" className={near ? 'font-medium text-amber-800' : 'text-muted'}>
              {near ? '⚠ ' : ''}HSD gần nhất {formatDate(line.nearest_expiry)}
              {near && days !== null ? ` · cận date (còn ${days} ngày)` : ''}
            </span>
          )}
          {short && <span className="block text-red-800">Kho chỉ còn {line.available_base_qty} (đơn vị gốc)</span>}
        </div>
        <button type="button" onClick={onRemove} aria-label={`Xóa ${line.product_name}`} className={`${btn} shrink-0 text-red-700`}>
          <Icon name="close" />
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 xl:pl-8">
        <select
          aria-label="Đơn vị"
          value={line.unit_id}
          disabled={line.units.length < 2}
          onChange={(e) => onUnit(Number(e.target.value))}
          className="min-h-11 rounded-[10px] border border-line bg-white px-2 text-base"
        >
          {line.units.map((u) => (
            <option key={u.unit_id} value={u.unit_id}>
              {u.name}
              {u.factor > 1 ? ` (${u.factor})` : ''}
            </option>
          ))}
        </select>

        <div className="flex items-center gap-1" role="group" aria-label="Số lượng">
          <button type="button" className={btn} aria-label="Giảm số lượng" disabled={line.qty <= 1} onClick={() => onQty(line.qty - 1)}>−</button>
          <input
            data-qty-lid={line.lid}
            aria-label="Số lượng"
            inputMode="numeric"
            value={line.qty}
            onFocus={(e) => e.currentTarget.select()}
            onChange={(e) => onQty(Number(e.target.value.replace(/\D/g, '')) || 1)}
            className="min-h-11 w-16 rounded-[10px] border border-line bg-white text-center text-base font-semibold focus:border-brand-600 focus:outline-none"
          />
          <button type="button" className={btn} aria-label="Tăng số lượng" onClick={() => onQty(line.qty + 1)}>+</button>
        </div>

        <span className="text-base text-muted" aria-label="Đơn giá">{formatVND(line.price)}</span>
        <button
          type="button"
          onClick={onDiscount}
          className={`min-h-11 rounded-[10px] border border-dashed px-3 text-base ${line.discount > 0 ? 'border-brand-600 text-brand-800' : 'border-line text-muted'}`}
        >
          {line.discount > 0 ? `Giảm −${formatVND(line.discount)}` : 'Giảm giá'}
        </button>
        <b className="ml-auto text-lg" data-testid="line-total">{formatVND(lineTotal(line))}</b>
      </div>
    </li>
  )
}
