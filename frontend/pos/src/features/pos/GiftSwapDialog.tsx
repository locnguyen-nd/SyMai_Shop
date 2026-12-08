import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'
import { Modal } from './Modal'
import { swapQty, type DisplayGift } from './giftLogic'

/**
 * Đổi quà: chọn sản phẩm khác có CÙNG giá trị bán lẻ (quà gốc × SL = quà mới × SL mới, chia hết).
 * Giá trị quà gốc lấy từ giá bán lẻ của đơn vị quà (GET /products/{id}).
 */
export function GiftSwapDialog({
  gift,
  onClose,
  onPick,
}: {
  gift: DisplayGift | null
  onClose: () => void
  onPick: (u: Schemas['SellableUnit'], qty: number) => void
}) {
  return (
    <Modal open={gift !== null} title="Đổi quà tặng" onClose={onClose}>
      {gift && <SwapForm key={gift.key} gift={gift} onClose={onClose} onPick={onPick} />}
    </Modal>
  )
}

function SwapForm({ gift, onClose, onPick }: { gift: DisplayGift; onClose: () => void; onPick: (u: Schemas['SellableUnit'], qty: number) => void }) {
  const [q, setQ] = useState('')
  const orig = gift.original
  // Giá trị bán lẻ của quà gốc.
  const value = useQuery({
    queryKey: ['gift-value', orig.map((o) => `${o.unit_id}:${o.qty}`).join(',')],
    queryFn: async () => {
      let sum = 0
      for (const o of orig) {
        const p = await unwrap(api.GET('/products/{id}', { params: { path: { id: o.product_id } } }))
        sum += (p.units?.find((u) => u.id === o.unit_id)?.price ?? 0) * o.qty
      }
      return sum
    },
  })
  const search = useQuery({
    queryKey: ['gift-swap-search', q],
    enabled: q.trim().length >= 2,
    queryFn: () => unwrap(api.GET('/pos/lookup', { params: { query: { q: q.trim() } } })),
  })
  const oldValue = value.data ?? 0
  const rows = (search.data?.items ?? []).map((u) => ({ u, qty: swapQty(oldValue, u.price ?? 0) }))

  return (
    <div className="flex flex-col gap-4">
      <h2 className="m-0 text-xl font-bold">Đổi quà tặng</h2>
      <p className="m-0 text-base text-ink-2">
        Quà hiện tại: <b>{orig.map((o) => `${o.product_name} × ${o.qty}`).join(', ')}</b>
        {value.data != null && <> · giá trị bán lẻ <b>{formatVND(oldValue, true)}</b></>}. Chỉ đổi được sang món có cùng giá trị.
      </p>
      <TextField label="Tìm sản phẩm quà" autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder="Gõ tên hoặc mã…" />
      {value.isLoading && <p className="m-0 text-muted">Đang tính giá trị quà…</p>}
      {search.data && rows.length === 0 && <p className="m-0 text-muted">Không tìm thấy sản phẩm.</p>}
      <ul className="m-0 flex max-h-72 list-none flex-col gap-2 overflow-y-auto p-0" aria-label="Quà thay thế">
        {rows.map(({ u, qty }) => (
          <li key={u.unit_id}>
            <button
              type="button"
              disabled={qty === null || value.isLoading}
              onClick={() => qty !== null && onPick(u, qty)}
              className="flex min-h-12 w-full items-center gap-2 rounded-xl border border-line bg-white p-3 text-left text-base enabled:hover:border-emerald-600 disabled:opacity-50"
            >
              <span className="min-w-0 flex-1">
                <b className="block">{u.product_name} · {u.unit_name}</b>
                <span className="text-sm text-muted">{formatVND(u.price, true)}{qty === null ? ' · không cùng giá trị' : ` · tặng ${qty}`}</span>
              </span>
              {qty !== null && <b className="text-emerald-800">× {qty}</b>}
            </button>
          </li>
        ))}
      </ul>
      <Button variant="secondary" size="lg" onClick={onClose}>Hủy</Button>
    </div>
  )
}
