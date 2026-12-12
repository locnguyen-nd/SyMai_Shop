import type { Schemas } from '@symai/api'

/** Dữ liệu in hóa đơn — dựng từ Order trả về của POST /pos/orders + thông tin quầy. */
export interface ReceiptData {
  code: string
  createdAt: string
  cashier: string
  customerName: string | null
  lines: { name: string; unit: string; qty: number; unitPrice: number; discount: number; lineTotal: number }[]
  /** Dòng quà tặng (is_gift): in ở mục "QUÀ TẶNG", số tiền 0. */
  gifts?: { name: string; unit: string; qty: number }[]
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
  /** Hóa đơn điện tử đã xuất: in số HĐ + QR tra cứu. */
  einvoice?: { series: string; no: string; lookupUrl: string | null } | null
  /** Đơn còn phải trả bằng chuyển khoản: in VietQR động (số tiền còn lại, nội dung = mã đơn) thay QR website/Zalo. */
  payQr?: PayQr | null
}

export interface PayQr {
  payload: string
  amount: number
  content: string
  account?: string
}

/** Dòng quà tặng của đơn (hợp đồng mục 12: items[].is_gift). */
const isGift = (i: object) => (i as { is_gift?: boolean }).is_gift === true

export function buildReceiptData(
  order: Schemas['Order'],
  extra: { cashier: string; cashReceived: number | null; debtBefore: number | null; wheelInvite?: { name: string; url: string } | null; einvoice?: ReceiptData['einvoice']; payQr?: PayQr | null },
): ReceiptData {
  const sum = (m: string) => (order.payments ?? []).filter((p) => p.method === m).reduce((s, p) => s + (p.amount ?? 0), 0)
  const debt = sum('DEBT')
  return {
    code: order.code ?? '',
    createdAt: order.created_at ?? new Date().toISOString(),
    cashier: extra.cashier,
    customerName: order.customer?.name ?? null,
    lines: (order.items ?? []).filter((i) => !isGift(i)).map((i) => ({
      name: i.product_name ?? '',
      unit: i.unit_name ?? '',
      qty: i.qty ?? 0,
      unitPrice: i.unit_price ?? 0,
      discount: i.discount_amount ?? 0,
      lineTotal: i.line_total ?? 0,
    })),
    gifts: (order.items ?? []).filter(isGift).map((i) => ({ name: i.product_name ?? '', unit: i.unit_name ?? '', qty: i.qty ?? 0 })),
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
    einvoice: extra.einvoice ?? null,
    payQr: extra.payQr ?? null,
  }
}
