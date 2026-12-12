/** Phân tích lỗi Problem của /store/orders (spec 0.6.x: 409 kèm meta.lines = ProblemLine của MỌI dòng thiếu). */
export interface ProblemLike {
  status?: number
  code?: string
  meta?: unknown
  problem?: { meta?: unknown } | undefined
}

interface RawLine {
  unit_id?: number
  reason?: string
  available_qty?: number
  available?: number
}

const STOCK_CODES = new Set(['OUT_OF_STOCK', 'INSUFFICIENT_STOCK'])
const STOCK_REASONS = new Set(['OUT_OF_STOCK', 'INSUFFICIENT_STOCK', 'PRODUCT_INACTIVE'])

/**
 * unit_id thiếu hàng của lỗi 409. Đọc `meta.lines` (spec hiện hành); vẫn nhận `meta.shortages` (v0.5, tương thích).
 * `available` theo đơn vị bán của dòng, tối thiểu 0.
 */
export function shortagesOf(e: unknown): { unit_id: number; available: number }[] {
  const err = e as ProblemLike | null
  if (!err || typeof err !== 'object' || !err.code || !STOCK_CODES.has(err.code)) return []
  const meta = (err.problem?.meta ?? err.meta) as { lines?: RawLine[]; shortages?: RawLine[] } | undefined
  const lines = (meta?.lines ?? meta?.shortages ?? []).filter(
    (l) => typeof l.unit_id === 'number' && (!l.reason || STOCK_REASONS.has(l.reason)),
  )
  const out = new Map<number, number>()
  for (const l of lines) out.set(l.unit_id!, Math.max(l.available_qty ?? l.available ?? 0, 0))
  return [...out].map(([unit_id, available]) => ({ unit_id, available }))
}

/** Dòng hàng trả về từ GET /store/orders/lookup. */
export interface LookupItem {
  product_name: string
  unit_name?: string
  qty: number
  unit_price?: number
  line_total?: number
  is_gift?: boolean
}
export interface LookupResult {
  code: string
  status: string
  payment_status?: string
  fulfillment?: string
  total?: number
  paid_amount?: number
  created_at?: string
  updated_at?: string
  items: LookupItem[]
  /** Khách đã yêu cầu xuất hóa đơn khi đặt. */
  einvoice_requested?: boolean
  /** Hóa đơn điện tử hiện hành (null/undefined: chưa có). */
  einvoice?: { status: string; series?: string | null; invoice_no?: string | null; lookup_url?: string | null } | null
}

/** Chuẩn hoá payload tra cứu (BE trả product_name/unit_name/unit_price; chấp nhận cả dạng cũ name/price). */
export function normalizeLookup(raw: unknown): LookupResult {
  const r = (raw ?? {}) as Record<string, unknown>
  const items = Array.isArray(r.items) ? (r.items as Record<string, unknown>[]) : []
  return {
    code: String(r.code ?? ''),
    status: String(r.status ?? ''),
    payment_status: r.payment_status as string | undefined,
    fulfillment: r.fulfillment as string | undefined,
    total: r.total as number | undefined,
    paid_amount: r.paid_amount as number | undefined,
    created_at: r.created_at as string | undefined,
    updated_at: r.updated_at as string | undefined,
    einvoice_requested: r.einvoice_requested === true ? true : undefined,
    einvoice: (r.einvoice as LookupResult['einvoice']) ?? null,
    items: items.map((i) => ({
      product_name: String(i.product_name ?? i.name ?? ''),
      unit_name: i.unit_name as string | undefined,
      qty: Number(i.qty ?? 0),
      unit_price: (i.unit_price ?? i.price) as number | undefined,
      line_total: i.line_total as number | undefined,
      is_gift: i.is_gift === true ? true : undefined,
    })),
  }
}

/** Nhãn trạng thái đơn web cho khách (OrderStatus của spec). */
export const ORDER_STATUS_TEXT: Record<string, string> = {
  NEW: 'Mới đặt – chờ shop xác nhận',
  CONFIRMED: 'Shop đã xác nhận',
  PACKING: 'Shop đang đóng gói hàng',
  SHIPPING: 'Đang giao hàng',
  READY_PICKUP: 'Hàng sẵn sàng, mời bạn đến shop nhận',
  COMPLETED: 'Hoàn tất',
  CANCELLED: 'Đã hủy',
  RETURNED: 'Đã trả hàng',
}
export const PAYMENT_STATUS_TEXT: Record<string, string> = {
  UNPAID: 'Chưa thanh toán',
  PARTIAL: 'Đã thanh toán một phần',
  PAID: 'Đã thanh toán',
  REFUNDED: 'Đã hoàn tiền',
}
