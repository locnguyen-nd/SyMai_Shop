export interface VoucherLike {
  kind?: string
  value?: number
  max_discount?: number | null
  min_order?: number
}

/** Ước tính số tiền voucher giảm cho giỏ hiện tại (server tính lại khi đặt đơn). 0 nếu chưa đủ điều kiện. */
export function voucherSaving(v: VoucherLike, total: number): number {
  if (total < (v.min_order ?? 0)) return 0
  if (v.kind === 'PERCENT') {
    const raw = Math.floor((total * (v.value ?? 0)) / 100)
    return v.max_discount ? Math.min(raw, v.max_discount) : raw
  }
  if (v.kind === 'AMOUNT') return Math.min(v.value ?? 0, total)
  return 0
}

/** Còn thiếu bao nhiêu để đủ điều kiện dùng voucher (0 nếu đã đủ). */
export function voucherShortfall(v: VoucherLike, total: number): number {
  return Math.max(0, (v.min_order ?? 0) - total)
}
