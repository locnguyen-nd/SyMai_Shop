/**
 * Tính tiền POS — thuần số nguyên VND (không float, BR-05).
 * Thứ tự (BR-15, phần POS): giá dòng → giảm giá dòng → giảm giá đơn.
 */

export interface MoneyLine {
  price: number
  qty: number
  /** Giảm giá cả dòng, VND. */
  discount: number
}

export interface Totals {
  /** Σ đơn giá × SL (trước giảm giá). */
  subtotal: number
  /** Σ giảm giá dòng (đã chặn không vượt thành tiền dòng). */
  lineDiscount: number
  /** Giảm giá đơn (đã chặn không vượt phần còn lại). */
  orderDiscount: number
  /** lineDiscount + orderDiscount — hiển thị "Giảm giá". */
  discount: number
  total: number
}

const clamp = (n: number, lo: number, hi: number) => Math.min(Math.max(n, lo), hi)
const int = (n: number) => (Number.isFinite(n) ? Math.trunc(n) : 0)

export function lineGross(l: Pick<MoneyLine, 'price' | 'qty'>): number {
  return int(l.price) * int(l.qty)
}

export function lineDiscountApplied(l: MoneyLine): number {
  return clamp(int(l.discount), 0, lineGross(l))
}

export function lineTotal(l: MoneyLine): number {
  return lineGross(l) - lineDiscountApplied(l)
}

export function calcTotals(lines: MoneyLine[], orderDiscount: number): Totals {
  let subtotal = 0
  let lineDiscount = 0
  for (const l of lines) {
    subtotal += lineGross(l)
    lineDiscount += lineDiscountApplied(l)
  }
  const afterLines = subtotal - lineDiscount
  const od = clamp(int(orderDiscount), 0, afterLines)
  return { subtotal, lineDiscount, orderDiscount: od, discount: lineDiscount + od, total: afterLines - od }
}

/** % → số tiền, làm tròn XUỐNG đến 100đ (BR-05). `pct` tối đa 1 chữ số thập phân. */
export function pctToAmount(base: number, pct: number): number {
  if (!(pct > 0) || !(base > 0)) return 0
  const tenths = Math.round(pct * 10) // 12.5% → 125
  return Math.floor((int(base) * tenths) / 100000) * 100
}

/** Giảm `amount` trên `base` có vượt hạn mức `maxPct` (%) của role? So sánh số nguyên, không chia float. */
export function exceedsDiscountLimit(amount: number, base: number, maxPct: number): boolean {
  if (amount <= 0) return false
  if (base <= 0) return true
  return int(amount) * 100 > Math.round(maxPct * 10) * base / 10
}

/** Có dòng/đơn nào giảm vượt hạn mức role → cần PIN quản lý. */
export function discountNeedsApproval(lines: MoneyLine[], orderDiscount: number, maxPct: number): boolean {
  for (const l of lines) {
    if (exceedsDiscountLimit(lineDiscountApplied(l), lineGross(l), maxPct)) return true
  }
  const t = calcTotals(lines, orderDiscount)
  return exceedsDiscountLimit(t.orderDiscount, t.subtotal - t.lineDiscount, maxPct)
}

/** Ghi nợ chỉ cho khách có SĐT (BR-06). */
export function canUseDebt(customer: { phone?: string | null } | null | undefined): boolean {
  return !!customer?.phone?.trim()
}

/** Nợ sau đơn vượt hạn mức khách → cần PIN quản lý (BR-06). */
export function debtNeedsApproval(customer: { debt_balance?: number; debt_limit?: number } | null | undefined, debtAmount: number): boolean {
  if (debtAmount <= 0) return false
  return (customer?.debt_balance ?? 0) + debtAmount > (customer?.debt_limit ?? 0)
}

/** Tiền thừa trả khách = max(0, khách đưa − phần tiền mặt phải thu). */
export function cashChange(cashAmount: number, received: number): number {
  return Math.max(0, int(received) - int(cashAmount))
}

/** Gợi ý mệnh giá: đúng số, rồi làm tròn lên 50k/100k/200k/500k; không trùng, tối đa 4. */
export function suggestCash(amount: number): number[] {
  if (amount <= 0) return []
  const ceilTo = (step: number) => Math.ceil(amount / step) * step
  const out: number[] = []
  for (const v of [amount, ceilTo(50_000), ceilTo(100_000), ceilTo(200_000), ceilTo(500_000)]) {
    if (!out.includes(v)) out.push(v)
  }
  return out.slice(0, 4)
}

export type PayMethod = 'CASH' | 'BANK_TRANSFER' | 'DEBT'

export interface PaymentPlan {
  cash: number
  transfer: number
  debt: number
  /** Tiền khách đưa (chỉ liên quan phần cash). */
  cashReceived?: number
}

export interface PaymentLine {
  method: PayMethod
  amount: number
  cash_received?: number
}

export type PlanCheck = { ok: true; payments: PaymentLine[] } | { ok: false; reason: string; diff: number }

/**
 * Kiểm tra & phân bổ payments: tổng = total (kể cả DEBT), không âm, tiền khách đưa ≥ phần tiền mặt.
 * `diff` = total − tổng đã phân bổ (dương: còn thiếu, âm: dư).
 */
export function buildPayments(plan: PaymentPlan, total: number): PlanCheck {
  const cash = int(plan.cash)
  const transfer = int(plan.transfer)
  const debt = int(plan.debt)
  const diff = total - (cash + transfer + debt)
  if (cash < 0 || transfer < 0 || debt < 0) return { ok: false, reason: 'Số tiền không được âm', diff }
  if (diff !== 0) {
    return {
      ok: false,
      reason: diff > 0 ? `Còn thiếu ${diff.toLocaleString('vi-VN')}đ` : `Dư ${(-diff).toLocaleString('vi-VN')}đ so với tổng tiền`,
      diff,
    }
  }
  const received = plan.cashReceived == null ? cash : int(plan.cashReceived)
  if (cash > 0 && received < cash) return { ok: false, reason: 'Khách đưa chưa đủ tiền mặt', diff: 0 }
  const payments: PaymentLine[] = []
  if (cash > 0) payments.push({ method: 'CASH', amount: cash, cash_received: received })
  if (transfer > 0) payments.push({ method: 'BANK_TRANSFER', amount: transfer })
  if (debt > 0) payments.push({ method: 'DEBT', amount: debt })
  if (payments.length === 0) return { ok: false, reason: 'Chưa chọn hình thức thanh toán', diff: 0 }
  return { ok: true, payments }
}

/** Parse ô nhập tiền ("2.100.000", "2100000", "2,1tr" không hỗ trợ) → số nguyên ≥ 0. */
export function parseMoney(text: string): number {
  const digits = text.replace(/\D/g, '')
  return digits ? Number(digits.slice(0, 12)) : 0
}
