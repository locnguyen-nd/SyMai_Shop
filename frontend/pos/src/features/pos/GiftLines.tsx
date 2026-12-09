import type { QuoteHint, QuoteWarning } from '@symai/api'
import { Icon } from '../../components/Icon'
import { hintMessage, outWarnings, type DisplayGift } from './giftLogic'

/** Dòng quà trong giỏ POS: màu khác dòng hàng (xanh ngọc), giá 0, thu ngân bỏ/đổi (cần PIN OWNER). */
export function GiftLineRow({
  gift,
  onRemove,
  onSwap,
  onRestore,
}: {
  gift: DisplayGift
  onRemove: () => void
  onSwap: () => void
  onRestore: () => void
}) {
  const removed = gift.state === 'REMOVED'
  const btn = 'inline-flex min-h-11 items-center justify-center rounded-[10px] border px-3 text-base font-semibold'
  return (
    <li
      data-testid="gift-line"
      data-state={gift.state}
      aria-label={`Quà tặng: ${gift.product_name}`}
      className={`flex flex-col gap-2 rounded-xl border border-dashed p-3 ${removed ? 'border-line bg-gray-50 text-muted' : 'border-emerald-400 bg-emerald-50'}`}
    >
      <div className="flex items-start gap-2 text-base">
        <span className="mt-0.5 shrink-0 rounded-full bg-emerald-700 px-2 py-0.5 text-sm font-bold uppercase text-white">Tặng</span>
        <div className="min-w-0 flex-1">
          <b className={`block ${removed ? 'line-through' : ''}`}>
            {gift.product_name} · {gift.unit_name} × {gift.qty}
          </b>
          <span className="text-sm text-muted">
            {gift.promotion_name}
            {gift.state === 'SWAPPED' && ` · đã đổi thay cho ${gift.original.map((o) => o.product_name).join(', ')}`}
            {removed && ' · đã bỏ, không trừ kho'}
          </span>
        </div>
        <b className="shrink-0 text-lg text-emerald-800" data-testid="gift-total">0</b>
      </div>
      <div className="flex flex-wrap gap-2">
        {removed ? (
          <button type="button" onClick={onRestore} className={`${btn} border-emerald-600 bg-white text-emerald-800`}>
            Khôi phục quà
          </button>
        ) : (
          <>
            <button type="button" onClick={onSwap} className={`${btn} border-emerald-600 bg-white text-emerald-800`}>
              Đổi quà
            </button>
            <button type="button" onClick={onRemove} aria-label={`Bỏ quà ${gift.product_name}`} className={`${btn} border-line bg-white text-red-700`}>
              <Icon name="close" /> <span className="ml-1">Bỏ quà</span>
            </button>
            {gift.state === 'SWAPPED' && (
              <button type="button" onClick={onRestore} className={`${btn} border-line bg-white text-ink-2`}>
                Dùng quà gốc
              </button>
            )}
          </>
        )}
      </div>
    </li>
  )
}

/** Gợi ý "Mua thêm … để nhận quà" + cảnh báo "Quà đã hết". */
export function GiftNotices({ hints, warnings }: { hints: QuoteHint[]; warnings: QuoteWarning[] }) {
  const ws = outWarnings(warnings)
  if (!hints.length && !ws.length) return null
  return (
    <div className="mb-2 flex flex-col gap-2" data-testid="gift-notices">
      {ws.map((w) => (
        <p key={`w${w.promotion_id}`} role="alert" data-testid="gift-out" className="m-0 rounded-xl bg-amber-100 px-4 py-3 text-base text-amber-800">
          <b>Quà đã hết.</b> {w.message}. Đơn vẫn bán được nhưng không tặng quà này.
        </p>
      ))}
      {hints.map((h) => (
        <p key={`h${h.promotion_id}`} role="status" data-testid="gift-hint" className="m-0 rounded-xl bg-emerald-50 px-4 py-3 text-base text-emerald-800">
          🎁 {hintMessage(h)}
        </p>
      ))}
    </div>
  )
}
