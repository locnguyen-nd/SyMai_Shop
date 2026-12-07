import type { PoItem, PoStatus, PurchaseOrderInput } from './types'

/**
 * BR-22: SL gợi ý (đơn vị gốc) = tốc độ bán 30 ngày × cover_days − tồn − đang đặt, không âm, làm tròn lên.
 * Server mới là nơi tính thật (POST /purchase-orders/from-low-stock); hàm này dùng cho mock và hiển thị giải thích.
 */
export function suggestQty(sold30: number, coverDays: number, onHand: number, onOrder: number): number {
  const need = Math.ceil((sold30 / 30) * coverDays)
  return Math.max(0, need - onHand - onOrder)
}

export const canEditPo = (s: PoStatus) => s === 'DRAFT'
export const canSendPo = (s: PoStatus) => s === 'DRAFT'
export const canReceivePo = (s: PoStatus) => s === 'SENT' || s === 'PARTIAL'

export const lineTotal = (i: Pick<PoItem, 'qty' | 'est_unit_cost'>) => i.qty * (i.est_unit_cost ?? 0)
export const poTotal = (items: Pick<PoItem, 'qty' | 'est_unit_cost'>[]) => items.reduce((s, i) => s + lineTotal(i), 0)

export interface PoLine {
  product_id: number
  product_name: string
  unit_id: number
  unit_name: string
  qty: string
  cost: string
}

/** Thêm dòng; cùng đơn vị bán thì cộng dồn SL thay vì thêm dòng trùng. */
export function addLine(lines: PoLine[], add: Omit<PoLine, 'qty' | 'cost'>, qty = 1): PoLine[] {
  const i = lines.findIndex((l) => l.unit_id === add.unit_id)
  if (i < 0) return [...lines, { ...add, qty: String(qty), cost: '' }]
  return lines.map((l, k) => (k === i ? { ...l, qty: String((Number(l.qty) || 0) + qty) } : l))
}

export function validatePo(f: { supplierId: string; lines: PoLine[] }): Record<string, string> {
  const e: Record<string, string> = {}
  if (!f.supplierId) e.supplier_id = 'Chọn nhà cung cấp'
  if (!f.lines.length) e.items = 'Thêm ít nhất 1 sản phẩm'
  f.lines.forEach((l, i) => {
    const q = Number(l.qty)
    if (!Number.isInteger(q) || q < 1) e[`items.${i}.qty`] = 'SL nguyên ≥ 1'
  })
  return e
}

export function toPoInput(f: { supplierId: string; expected: string; note: string; lines: PoLine[] }): PurchaseOrderInput {
  const out: PurchaseOrderInput = {
    supplier_id: Number(f.supplierId),
    items: f.lines.map((l) => ({
      product_id: l.product_id, unit_id: l.unit_id, qty: Number(l.qty),
      ...(l.cost.trim() ? { est_unit_cost: Number(l.cost.replace(/\D/g, '')) } : {}),
    })),
  }
  if (f.expected) out.expected_date = f.expected
  if (f.note.trim()) out.note = f.note.trim()
  return out
}

export const toLines = (items: PoItem[]): PoLine[] =>
  items.map((i) => ({ product_id: i.product_id, product_name: i.product_name, unit_id: i.unit_id, unit_name: i.unit_name, qty: String(i.qty), cost: i.est_unit_cost ? String(i.est_unit_cost) : '' }))

/** Phiếu nhập nháp tạo từ đơn → mở trang Nhập hàng. (ReceiptsPage chưa đọc `draft`: spec/FE cần nối tiếp.) */
export const receiptDraftPath = (id: number) => `/receipts?draft=${id}`
