import { http, HttpResponse, delay, type JsonBodyType } from 'msw'
import type { components } from '../schema'
import { fold, products } from './data'
import { API, problem, requireAuth } from './util'

type S = components['schemas']
type Status = NonNullable<S['Order']['status']>
type MockItem = NonNullable<S['Order']['items']>[number] & { returned_qty: number }
export type MockOrder = Omit<S['Order'], 'items'> & { items: MockItem[]; customer_id?: number | null; note?: string }

/** Mock đơn hàng (F-05, F-03b): kanban đơn web, chi tiết, state machine, đổi trả, CK chưa gán. */

const NOW = Date.now()
const ago = (h: number) => new Date(NOW - h * 3600_000).toISOString()

const TRANSITIONS: Record<string, Status[]> = {
  NEW: ['CONFIRMED', 'CANCELLED'],
  CONFIRMED: ['PACKING', 'CANCELLED'],
  PACKING: ['SHIPPING', 'READY_PICKUP'],
  SHIPPING: ['COMPLETED'],
  READY_PICKUP: ['COMPLETED'],
}

interface Line { name: string; unit: string; qty: number; price: number; batch: string; exp: string | null; base?: number }
const exp = (d: number) => new Date(NOW + d * 86400_000).toISOString().slice(0, 10)

function build(
  id: number, channel: 'POS' | 'WEB', status: Status, hoursAgo: number, cust: { id: number; name: string; phone: string } | null,
  lines: Line[], extra: Partial<MockOrder> = {},
): MockOrder {
  const items: MockItem[] = lines.map((l, i) => ({
    id: id * 10 + i + 1, product_name: l.name, unit_name: l.unit, qty: l.qty, unit_price: l.price, discount_amount: 0,
    line_total: l.qty * l.price, returned_qty: 0,
    batches: [{ batch_code: l.batch, expiry_date: l.exp, base_qty: l.base ?? l.qty }],
  }))
  const subtotal = items.reduce((s, i) => s + (i.line_total ?? 0), 0)
  const shipping_fee = extra.shipping_fee ?? 0 as const /* BR-25: không thu phí ship */
  const total = subtotal + shipping_fee
  const d = new Date(NOW - hoursAgo * 3600_000)
  const code = `SM${String(d.getFullYear()).slice(2)}${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}${String(id).padStart(4, '0')}`
  const paid = status === 'CANCELLED' ? 0 : channel === 'POS' ? total : (extra.payment_status === 'PAID' ? total : 0)
  return {
    id, code, channel, status,
    payment_status: paid >= total ? 'PAID' : 'UNPAID',
    fulfillment: channel === 'POS' ? 'IN_STORE' : 'DELIVERY',
    customer: cust, customer_id: cust?.id ?? null,
    shipping_address: channel === 'WEB' ? '12 Lê Lợi, Q.1, TP.HCM' : null,
    items, subtotal, discount_amount: 0, shipping_fee, total, paid_amount: paid, change_amount: 0,
    voucher_discount: 0, points_redeemed: 0, points_discount: 0, points_earned: Math.floor(total / 10000),
    payments: paid ? [{ method: channel === 'POS' ? 'CASH' : 'BANK_TRANSFER', amount: paid }] : [],
    created_at: ago(hoursAgo), updated_at: ago(Math.max(hoursAgo - 0.5, 0)),
    ...extra,
  }
}

const hoa = { id: 152, name: 'Chị Hoa', phone: '0912345678' }
const minh = { id: 153, name: 'Anh Minh', phone: '0987654321' }
const thao = { id: 154, name: 'Chị Thảo', phone: '0365111222' }
const lan = { id: 155, name: 'Chị Lan', phone: '0933222111' }
const nam = { id: 156, name: 'Anh Nam', phone: '0977888999' }

const MEIJI0: Omit<Line, 'qty'> = { name: 'Sữa Meiji số 0 800g', unit: 'Lon', price: 520000, batch: 'MJ2411C', exp: exp(380) }
const MEIJI9: Omit<Line, 'qty'> = { name: 'Sữa Meiji số 9 800g', unit: 'Lon', price: 495000, batch: 'MJ9-2506', exp: exp(520) }
const APTA: Omit<Line, 'qty'> = { name: 'Sữa Aptamil Profutura 1 800g', unit: 'Lon', price: 690000, batch: 'AP2311', exp: exp(40) }
const ML: Omit<Line, 'qty'> = { name: 'Sữa nước Meiji 180ml', unit: 'Lốc 4', price: 52000, batch: 'ML2601', exp: exp(75), base: 4 }

export const orders: MockOrder[] = [
  build(101, 'WEB', 'NEW', 0.3, { id: 157, name: 'Chị Mai', phone: '0901000111' }, [{ ...MEIJI0, qty: 2 }], { payment_status: 'UNPAID' }),
  build(102, 'WEB', 'NEW', 1.2, lan, [{ ...APTA, qty: 1 }, { ...ML, qty: 3 }], { payment_status: 'PAID' }),
  build(103, 'WEB', 'NEW', 2.5, nam, [{ ...MEIJI9, qty: 1 }], { fulfillment: 'PICKUP', shipping_address: null, shipping_fee: 0 }),
  build(104, 'WEB', 'CONFIRMED', 5, hoa, [{ ...MEIJI0, qty: 1 }, { ...ML, qty: 2 }], { payment_status: 'PAID' }),
  build(105, 'WEB', 'PACKING', 20, thao, [{ ...APTA, qty: 2 }], { payment_status: 'PAID' }),
  build(106, 'WEB', 'PACKING', 26, minh, [{ ...ML, qty: 5 }]),
  build(107, 'WEB', 'SHIPPING', 30, lan, [{ ...MEIJI9, qty: 2 }], { payment_status: 'PAID' }),
  build(108, 'WEB', 'READY_PICKUP', 28, nam, [{ ...MEIJI0, qty: 1 }], { fulfillment: 'PICKUP', shipping_address: null, shipping_fee: 0 }),
  build(109, 'WEB', 'COMPLETED', 80, hoa, [{ ...ML, qty: 4 }], { payment_status: 'PAID' }),
  build(110, 'WEB', 'CANCELLED', 90, minh, [{ ...APTA, qty: 1 }]),
  build(111, 'POS', 'COMPLETED', 3, hoa, [{ ...MEIJI0, qty: 1 }, { ...ML, qty: 2 }]),
  build(112, 'POS', 'COMPLETED', 6, null, [{ ...ML, qty: 6 }]),
  build(113, 'POS', 'COMPLETED', 30, thao, [{ ...APTA, qty: 1 }], { payment_status: 'PAID' }),
  build(114, 'POS', 'COMPLETED', 24 * 12, lan, [{ ...MEIJI9, qty: 2 }]),
  // Đơn cũ 45 ngày: quá hạn đổi trả (30 ngày) → cần PIN OWNER
  build(115, 'POS', 'COMPLETED', 24 * 45, nam, [{ ...MEIJI0, qty: 1 }, { ...MEIJI9, qty: 1 }]),
  build(116, 'POS', 'COMPLETED', 24 * 2, minh, [{ ...APTA, qty: 1 }, { ...ML, qty: 1 }]),
]
// Đơn 117: mua 2 lon Meiji số 0 → tự tặng 1 hộp sữa nước Meiji (KM tặng quà #1) — để thử trả hàng GIFT_RETURN_REQUIRED.
const o117 = build(117, 'POS', 'COMPLETED', 5, hoa, [{ ...MEIJI0, qty: 2 }])
o117.items.push({
  id: 1173, product_name: 'Sữa nước Meiji 180ml', unit_name: 'Hộp', qty: 1, unit_price: 0, discount_amount: 0, line_total: 0, returned_qty: 0,
  batches: [{ batch_code: 'ML2601', expiry_date: exp(75), base_qty: 1 }], is_gift: true, promotion_id: 1,
} as MockItem)
orders.push(o117)
// đơn 113 ghi nợ một phần để có sổ công nợ
const o113 = orders.find((o) => o.id === 113)!
o113.paid_amount = 400000
o113.payments = [{ method: 'CASH', amount: 400000 }, { method: 'DEBT', amount: (o113.total ?? 0) - 400000 }]

const replay = new Map<string, { sig: string; body: JsonBodyType }>()
let returnSeq = 0

/** Giá bán lẻ 1 đơn vị của dòng quà (tra theo tên SP + ĐVT; để trừ vào tiền hoàn). */
function retailOf(it: { product_name?: string; unit_name?: string }): number {
  return products.find((p) => p.name === it.product_name)?.units?.find((u) => u.name === it.unit_name)?.price ?? 0
}

export interface ReturnLineIn { order_item_id: number; qty: number }

/** Bank transactions (CK chưa gán). */
export const bankTxns: (S['BankTransaction'] & { assigned?: boolean })[] = [
  { id: 901, provider: 'sepay', amount: 1040000, content: 'CHI HOA CK TIEN SUA', txn_time: ago(1), matched_order_id: null },
  { id: 902, provider: 'sepay', amount: 52000, content: 'SM2612 0106', txn_time: ago(4), matched_order_id: null },
  { id: 903, provider: 'casso', amount: 500000, content: 'THAO TRA NO', txn_time: ago(22), matched_order_id: null },
  { id: 904, provider: 'casso', amount: 690000, content: 'NGUYEN VAN A CHUYEN', txn_time: ago(48), matched_order_id: null },
]

/** Hàm cho customers-admin: khi gán CK vào khách → giảm nợ. */
export const hooks: { onAssignCustomer?: (customerId: number, amount: number) => void } = {}

const returnsByOrder = new Map<number, unknown[]>()

export const ordersHandlers = [
  http.get(`${API}/orders`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const u = new URL(request.url)
    const ch = u.searchParams.get('channel')
    const st = u.searchParams.get('status')
    const from = u.searchParams.get('from')
    const to = u.searchParams.get('to')
    const q = fold(u.searchParams.get('q') ?? '').trim()
    let rows = orders.filter((o) => (!ch || o.channel === ch) && (!st || o.status === st))
    if (from) rows = rows.filter((o) => (o.created_at ?? '') >= from)
    if (to) rows = rows.filter((o) => (o.created_at ?? '').slice(0, 10) <= to)
    if (q) rows = rows.filter((o) => fold(`${o.code} ${o.customer?.name ?? ''} ${o.customer?.phone ?? ''}`).includes(q))
    rows = [...rows].sort((x, y) => (y.created_at ?? '').localeCompare(x.created_at ?? ''))
    const limit = Math.min(Number(u.searchParams.get('limit') ?? 50), 200)
    const start = Number(u.searchParams.get('cursor') ?? 0)
    return HttpResponse.json({
      items: rows.slice(start, start + limit),
      next_cursor: start + limit < rows.length ? String(start + limit) : null,
    })
  }),
  // phải đứng trước /orders/:id
  http.get(`${API}/orders/lookup`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const u = new URL(request.url)
    const q = fold(u.searchParams.get('q') ?? '').trim()
    const phone = (u.searchParams.get('phone') ?? '').replace(/\D/g, '')
    const date = u.searchParams.get('date')
    if (!q && !phone && !date) return HttpResponse.json([])
    const rows = orders.filter((o) => {
      if (o.status === 'CANCELLED' || o.status === 'NEW') return false
      if (q && !fold(o.code ?? '').includes(q)) return false
      if (phone && !(o.customer?.phone ?? '').includes(phone)) return false
      if (date) {
        const day = new Date(new Date(o.created_at ?? '').getTime() + 7 * 3600_000).toISOString().slice(0, 10)
        if (day !== date) return false
      }
      return true
    })
    return HttpResponse.json(rows.slice(0, 20))
  }),
  http.get(`${API}/orders/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const o = orders.find((x) => String(x.id) === params.id)
    return o ? HttpResponse.json(o) : problem(404, 'NOT_FOUND', 'Không tìm thấy đơn hàng')
  }),
  http.post(`${API}/orders/:id/transition`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(120)
    const o = orders.find((x) => String(x.id) === params.id)
    if (!o) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn hàng')
    const body = (await request.json()) as { to?: Status; shipping_fee?: number }
    const ifMatch = request.headers.get('If-Match')
    if (ifMatch && ifMatch !== o.updated_at) return problem(409, 'CONFLICT', 'Đơn đã được người khác cập nhật, tải lại trang')
    const to = body.to
    if (o.channel !== 'WEB' || !to || !(TRANSITIONS[o.status ?? ''] ?? []).includes(to))
      return problem(409, 'INVALID_TRANSITION', `Không thể chuyển đơn từ ${o.status} sang ${to ?? '?'}`)
    if (to === 'SHIPPING' && o.fulfillment === 'PICKUP')
      return problem(409, 'INVALID_TRANSITION', 'Đơn nhận tại cửa hàng không chuyển sang Đang giao')
    if (to === 'READY_PICKUP' && o.fulfillment !== 'PICKUP')
      return problem(409, 'INVALID_TRANSITION', 'Đơn giao hàng không chuyển sang Chờ nhận')
    o.status = to
    if (to === 'COMPLETED') {
      o.payment_status = 'PAID'
      o.paid_amount = o.total
    }
    o.updated_at = new Date().toISOString()
    return HttpResponse.json(o)
  }),

  http.get(`${API}/orders/:id/returns`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    return HttpResponse.json(returnsByOrder.get(Number(params.id)) ?? [])
  }),
  http.post(`${API}/orders/:id/returns`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(150)
    const key = request.headers.get('Idempotency-Key')
    if (!key) return problem(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const o = orders.find((x) => String(x.id) === params.id)
    if (!o) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn hàng')
    const raw = await request.text()
    const prev = replay.get(key)
    if (prev) {
      if (prev.sig !== raw) return problem(409, 'IDEMPOTENCY_CONFLICT', 'Idempotency-Key đã dùng cho yêu cầu khác')
      return HttpResponse.json(prev.body, { status: 201 })
    }
    const body = JSON.parse(raw) as { items?: ReturnLineIn[]; refund_method?: string; reason?: string; approval_token?: string; gift_not_returned?: number[] }
    const days = Math.floor((NOW - new Date(o.created_at ?? '').getTime()) / 86400_000)
    if (days > 30 && !body.approval_token) return problem(403, 'APPROVAL_REQUIRED', 'Đơn quá hạn đổi trả 30 ngày, cần PIN chủ shop')
    if (!body.items?.length) return problem(422, 'VALIDATION_ERROR', 'Chưa chọn dòng hàng trả')
    let refund = 0
    const lines: { order_item_id: number; qty: number; refund: number; batches: unknown }[] = []
    for (const l of body.items) {
      const it = o.items.find((i) => i.id === l.order_item_id)
      if (!it || !(l.qty > 0) || l.qty > (it.qty ?? 0) - it.returned_qty)
        return problem(422, 'VALIDATION_ERROR', 'Số lượng trả vượt số đã mua', { errors: [{ field: `items.${l.order_item_id}`, message: 'Vượt số lượng còn có thể trả' }] })
      const r = Math.round(((it.line_total ?? 0) * l.qty) / (it.qty ?? 1))
      refund += r
      lines.push({ order_item_id: l.order_item_id, qty: l.qty, refund: r, batches: it.batches })
    }
    // Chương trình C: trả hàng chính làm mất điều kiện quà → phải trả cả quà hoặc trừ giá bán lẻ quà vào tiền hoàn.
    const giftLines = o.items.filter((i) => (i as { is_gift?: boolean }).is_gift && (i.qty ?? 0) > i.returned_qty)
    const returnsMain = body.items.some((l) => !(o.items.find((i) => i.id === l.order_item_id) as { is_gift?: boolean }).is_gift)
    const pending = giftLines.filter((g) => !body.items!.some((l) => l.order_item_id === g.id) && !(body.gift_not_returned ?? []).includes(g.id!))
    if (returnsMain && pending.length)
      return problem(409, 'GIFT_RETURN_REQUIRED' as S['Problem']['code'], 'Đơn có quà tặng kèm: cần trả cả quà hoặc trừ giá bán lẻ quà vào tiền hoàn', {
        meta: { gifts: pending.map((g) => ({ order_item_id: g.id, product_name: g.product_name, unit_name: g.unit_name, qty: (g.qty ?? 0) - g.returned_qty, retail_price: retailOf(g) })) } as never,
      })
    if (returnsMain) for (const g of giftLines.filter((x) => (body.gift_not_returned ?? []).includes(x.id!))) refund = Math.max(0, refund - retailOf(g) * ((g.qty ?? 0) - g.returned_qty))
    for (const l of body.items) o.items.find((i) => i.id === l.order_item_id)!.returned_qty += l.qty
    if (o.items.every((i) => i.returned_qty >= (i.qty ?? 0))) o.status = 'RETURNED'
    o.updated_at = new Date().toISOString()
    const res = {
      id: ++returnSeq, code: `TH26120600${String(returnSeq).slice(-2).padStart(2, '0')}`, order_id: o.id, refund_method: body.refund_method ?? 'CASH', refund_amount: refund,
      points_reversed: 0, reason: body.reason ?? null, created_at: new Date().toISOString(),
      items: lines.map((l) => ({ order_item_id: l.order_item_id, qty: l.qty, refund_amount: l.refund, order_discount_share: 0 })),
    }
    const list = returnsByOrder.get(o.id!) ?? []
    list.push(res)
    returnsByOrder.set(o.id!, list)
    replay.set(key, { sig: raw, body: res })
    return HttpResponse.json(res, { status: 201 })
  }),

  // ---------- CK chưa gán ----------
  http.get(`${API}/bank-transactions/unmatched`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    return HttpResponse.json(bankTxns.filter((t) => !t.assigned && t.matched_order_id == null))
  }),
  http.post(`${API}/bank-transactions/:id/assign`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(120)
    const t = bankTxns.find((x) => String(x.id) === params.id)
    if (!t) return problem(404, 'NOT_FOUND', 'Không tìm thấy giao dịch')
    if (t.assigned || t.matched_order_id != null) return problem(409, 'CONFLICT', 'Giao dịch đã được gán trước đó')
    const body = (await request.json()) as { order_id?: number; customer_id?: number }
    if (body.order_id != null) {
      const o = orders.find((x) => x.id === body.order_id)
      if (!o) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn hàng')
      o.paid_amount = (o.paid_amount ?? 0) + (t.amount ?? 0)
      o.payment_status = (o.paid_amount ?? 0) >= (o.total ?? 0) ? 'PAID' : 'PARTIAL'
      o.payments = [...(o.payments ?? []), { method: 'BANK_TRANSFER', amount: t.amount }]
      t.matched_order_id = o.id
    } else if (body.customer_id != null) {
      hooks.onAssignCustomer?.(body.customer_id, t.amount ?? 0)
    } else return problem(422, 'VALIDATION_ERROR', 'Chọn đơn hàng hoặc khách để gán')
    t.assigned = true
    return HttpResponse.json({ ok: true })
  }),
]
