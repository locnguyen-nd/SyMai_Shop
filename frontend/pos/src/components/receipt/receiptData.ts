import type { Schemas } from '@symai/api'

/** Dữ liệu in hóa đơn — dựng từ Order trả về của POST /pos/orders + thông tin quầy. */
export interface ReceiptData {
  code: string
  createdAt: string
  cashier: string
  customerName: string | null
  lines: { name: string; unit: string; qty: number; unitPrice: number; discount: number; lineTotal: number }[]
  subtotal: number
  discount: number
  total: number
  /** Tiền mặt khách đưa (nếu có phần tiền mặt). */
  cashReceived: number | null
  change: number
  transfer: number
  debt: number
  /** Nợ cũ → nợ mới (chỉ khi có khách). */
  debtBefore: number | null
  debtAfter: number | null
  /** Có chương trình WHEEL đang chạy: in QR mời quay ở chân hóa đơn. */
  wheelInvite?: { name: string; url: string } | null
}

export function buildReceiptData(
  order: Schemas['Order'],
  extra: { cashier: string; cashReceived: number | null; debtBefore: number | null; wheelInvite?: { name: string; url: string } | null },
): ReceiptData {
  const sum = (m: string) => (order.payments ?? []).filter((p) => p.method === m).reduce((s, p) => s + (p.amount ?? 0), 0)
  const debt = sum('DEBT')
  return {
    code: order.code ?? '',
    createdAt: order.created_at ?? new Date().toISOString(),
    cashier: extra.cashier,
    customerName: order.customer?.name ?? null,
    lines: (order.items ?? []).map((i) => ({
      name: i.product_name ?? '',
      unit: i.unit_name ?? '',
      qty: i.qty ?? 0,
      unitPrice: i.unit_price ?? 0,
      discount: i.discount_amount ?? 0,
      lineTotal: i.line_total ?? 0,
    })),
    subtotal: order.subtotal ?? 0,
    discount: order.discount_amount ?? 0,
    total: order.total ?? 0,
    cashReceived: sum('CASH') > 0 ? extra.cashReceived : null,
    change: order.change_amount ?? 0,
    transfer: sum('BANK_TRANSFER'),
    debt,
    debtBefore: extra.debtBefore,
    debtAfter: extra.debtBefore == null ? null : extra.debtBefore + debt,
    wheelInvite: extra.wheelInvite ?? null,
  }
}
