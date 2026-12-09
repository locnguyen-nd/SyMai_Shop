import type { Schemas } from '@symai/api'
import { newKey, parseIntStrict, toBaseQty, type FieldErrors } from '../products/units'

export interface LineUnit {
  id: number
  name: string
  factor: number
}

export interface ReceiptLine {
  key: string
  productId: number
  productName: string
  trackExpiry: boolean
  baseUnitName: string
  units: LineUnit[]
  unitId: number
  qty: string
  /** Giá nhập theo đơn vị đang chọn (VND, số nguyên). */
  unitCost: string
  batchCode: string
  /** YYYY-MM-DD */
  expiry: string
}

export function newLine(p: Pick<ReceiptLine, 'productId' | 'productName' | 'trackExpiry' | 'baseUnitName' | 'units'>, unitId: number): ReceiptLine {
  return { key: newKey(), ...p, unitId, qty: '1', unitCost: '', batchCode: '', expiry: '' }
}

const unitOf = (l: ReceiptLine) => l.units.find((u) => u.id === l.unitId)

export function lineTotal(l: ReceiptLine): number {
  return (parseIntStrict(l.qty) ?? 0) * (parseIntStrict(l.unitCost) ?? 0)
}

export function receiptTotal(lines: ReceiptLine[]): number {
  return lines.reduce((s, l) => s + lineTotal(l), 0)
}

/** Số lượng cộng vào tồn theo đơn vị gốc (2 Thùng × 6 = 12 Lon). */
export function lineBaseQty(l: ReceiptLine): number {
  return toBaseQty(parseIntStrict(l.qty) ?? 0, unitOf(l)?.factor ?? 1)
}

const DATE_RE = /^\d{4}-\d{2}-\d{2}$/

/** `strict=false` (lưu nháp): chỉ cần dòng hợp lệ về số; HSD bắt buộc kiểm khi Hoàn tất. */
export function validateReceipt(lines: ReceiptLine[], strict: boolean): FieldErrors {
  const e: FieldErrors = {}
  if (lines.length === 0) e.items = 'Thêm ít nhất 1 sản phẩm vào phiếu'
  lines.forEach((l, i) => {
    const q = parseIntStrict(l.qty)
    if (q === null || q < 1) e[`items.${i}.qty`] = 'Số lượng phải ≥ 1'
    if (parseIntStrict(l.unitCost) === null) e[`items.${i}.unit_cost`] = 'Nhập giá nhập (số nguyên VND)'
    if (l.expiry && !DATE_RE.test(l.expiry)) e[`items.${i}.expiry_date`] = 'Hạn dùng không hợp lệ'
    else if (strict && l.trackExpiry && !l.expiry) e[`items.${i}.expiry_date`] = 'Sản phẩm theo dõi HSD: bắt buộc nhập hạn dùng'
  })
  return e
}

export function toReceiptInput(
  lines: ReceiptLine[],
  extra: { supplierId?: number; note?: string; paid?: string },
): Schemas['GoodsReceiptInput'] {
  const paid = extra.paid ? parseIntStrict(extra.paid) : null
  return {
    ...(extra.supplierId ? { supplier_id: extra.supplierId } : {}),
    ...(extra.note?.trim() ? { note: extra.note.trim() } : {}),
    ...(paid !== null ? { paid_amount: paid } : {}),
    items: lines.map((l) => ({
      unit_id: l.unitId,
      qty: parseIntStrict(l.qty) ?? 0,
      unit_cost: parseIntStrict(l.unitCost) ?? 0,
      ...(l.batchCode.trim() ? { batch_code: l.batchCode.trim() } : {}),
      ...(l.expiry ? { expiry_date: l.expiry } : {}),
    })),
  }
}

export type Suggestion = Schemas['ReceiptSuggestion']

/**
 * Điền gợi ý từ lần nhập trước (O-07) vào dòng mới: chỉ điền ô còn trống/mặc định, không đè giá trị người dùng đã gõ.
 * Đơn vị gợi ý chỉ nhận khi còn nằm trong danh sách đơn vị của SP.
 */
export function applySuggestion(l: ReceiptLine, s: Suggestion | undefined): ReceiptLine {
  if (!s?.found) return l
  const unitOk = s.unit_id != null && l.units.some((u) => u.id === s.unit_id)
  return {
    ...l,
    unitId: unitOk && l.unitCost === '' ? (s.unit_id as number) : l.unitId,
    qty: l.qty === '1' && s.qty ? String(s.qty) : l.qty,
    unitCost: l.unitCost === '' && s.unit_cost != null ? String(s.unit_cost) : l.unitCost,
    batchCode: l.batchCode === '' && s.batch_code ? s.batch_code : l.batchCode,
    expiry: l.expiry === '' && l.trackExpiry && s.suggested_expiry ? s.suggested_expiry : l.expiry,
  }
}
