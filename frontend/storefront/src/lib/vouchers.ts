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

export interface RankedVoucher<V extends VoucherLike & { code?: string }> {
  v: V
  code: string
  save: number
  lack: number
}

/** Mã dùng được xếp trước (giảm nhiều nhất lên đầu); mã chưa đủ điều kiện xếp sau (thiếu ít nhất lên đầu). */
export function rankVouchers<V extends VoucherLike & { code?: string }>(vouchers: V[], total: number): RankedVoucher<V>[] {
  return vouchers
    .map((v) => ({ v, code: v.code ?? '', save: voucherSaving(v, total), lack: voucherShortfall(v, total) }))
    .filter((r) => r.code)
    .sort((a, b) => (b.save > 0 ? 1 : 0) - (a.save > 0 ? 1 : 0) || b.save - a.save || a.lack - b.lack)
}

/** Mã nên tự áp: dùng được và giảm nhiều nhất; '' nếu không có. */
export function bestVoucherCode<V extends VoucherLike & { code?: string }>(ranked: RankedVoucher<V>[]): string {
  return ranked.find((r) => r.save > 0 && r.lack === 0)?.code ?? ''
}
