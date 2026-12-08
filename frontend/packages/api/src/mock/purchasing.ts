import { http, HttpResponse } from 'msw'
import { products } from './data'
import { suppliers } from './catalog'
import { API, problem, requireAuth } from './util'

/**
 * MOCK — O-15 đặt hàng NCC. Backend chưa có; response list/detail ngoài PurchaseOrderInput do mock tự định nghĩa
 * (xem frontend/pos/src/features/purchasing/types.ts). Chỉ OWNER.
 */
const OWNER = ['OWNER']
type Status = 'DRAFT' | 'SENT' | 'PARTIAL' | 'RECEIVED' | 'CANCELLED'
interface Item { id: number; product_id: number; product_name: string; unit_id: number; unit_name: string; factor: number; qty: number; base_qty: number; est_unit_cost: number | null; received_base_qty: number; on_hand?: number; sold_30d?: number; on_order?: number }
interface PO { id: number; code: string; supplier_id: number; supplier_name: string; status: Status; expected_date: string | null; note: string | null; sent_at: string | null; created_at: string; items: Item[] }

const dateIn = (d: number) => new Date(Date.now() + d * 86_400_000 + 7 * 3_600_000).toISOString().slice(0, 10)
const supplierName = (id: number) => suppliers.find((s) => s.id === id)?.name ?? `NCC #${id}`

function mkItem(id: number, productId: number, unitId: number | string | undefined, qty: number, cost: number | null): Item {
  const p = products.find((x) => x.id === productId)!
  const u = p.units?.find((x) => x.id === unitId || x.name === unitId) ?? p.units![0]
  return { id, product_id: productId, product_name: p.name!, unit_id: u.id!, unit_name: u.name!, factor: u.factor ?? 1, qty, base_qty: qty * (u.factor ?? 1), est_unit_cost: cost, received_base_qty: 0 }
}

let poSeq = 3
let itemSeq = 100
const pos: PO[] = [
  { id: 1, code: 'DH2612010001', supplier_id: 1, supplier_name: supplierName(1), status: 'SENT', expected_date: dateIn(3), note: null, sent_at: new Date(Date.now() - 86_400_000).toISOString(), created_at: new Date(Date.now() - 2 * 86_400_000).toISOString(), items: [mkItem(1, 1, 'Thùng', 4, 2_700_000), mkItem(2, 2, 'Thùng', 2, 2_600_000)] },
  { id: 2, code: 'DH2612050002', supplier_id: 2, supplier_name: supplierName(2), status: 'DRAFT', expected_date: null, note: 'Hỏi thêm giá combo', sent_at: null, created_at: new Date().toISOString(), items: [mkItem(3, 5, 'Bịch', 10, 440_000)] },
]
const bad = (field: string, message: string) => problem(422, 'VALIDATION_ERROR', message, { errors: [{ field, message }] })

interface Input { supplier_id?: number; expected_date?: string; note?: string; items?: { product_id: number; unit_id: number; qty: number; est_unit_cost?: number }[] }
function buildItems(input: NonNullable<Input['items']>): Item[] {
  return input.map((i) => {
    const it = mkItem(++itemSeq, i.product_id, i.unit_id, i.qty, i.est_unit_cost ?? null)
    return it
  })
}
function validate(b: Input, requireSupplier: boolean) {
  if (requireSupplier && !b.supplier_id) return bad('supplier_id', 'Chọn nhà cung cấp')
  if (b.items && b.items.some((i) => !Number.isInteger(i.qty) || i.qty < 1)) return bad('items', 'Số lượng phải là số nguyên ≥ 1')
  return null
}
const code = (id: number) => `DH${new Date().toISOString().slice(2, 10).replace(/-/g, '')}${String(id).padStart(4, '0')}`

/** BR-22: tốc độ bán 30 ngày × cover_days − tồn − đang đặt (mock; mirror ở pos/features/purchasing/poLogic.ts). */
function suggest(sold30: number, cover: number, onHand: number, onOrder: number) {
  return Math.max(0, Math.ceil((sold30 / 30) * cover) - onHand - onOrder)
}

export const purchasingHandlers = [
  http.get(`${API}/purchase-orders`, ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const status = new URL(request.url).searchParams.get('status')
    const rows = pos.filter((p) => !status || p.status === status).sort((x, y) => y.id - x.id)
    return HttpResponse.json({ items: rows })
  }),
  http.post(`${API}/purchase-orders`, async ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const b = (await request.json()) as Input
    const e = validate(b, true)
    if (e) return e
    if (!b.items?.length) return bad('items', 'Đơn cần ít nhất 1 dòng')
    const id = ++poSeq
    const po: PO = { id, code: code(id), supplier_id: b.supplier_id!, supplier_name: supplierName(b.supplier_id!), status: 'DRAFT', expected_date: b.expected_date ?? null, note: b.note ?? null, sent_at: null, created_at: new Date().toISOString(), items: buildItems(b.items) }
    pos.push(po)
    return HttpResponse.json(po, { status: 201 })
  }),
  http.post(`${API}/purchase-orders/from-low-stock`, async ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const b = (await request.json().catch(() => ({}))) as { product_ids?: number[]; cover_days?: number }
    const cover = b.cover_days ?? 14
    const low = products.filter((p) => (b.product_ids?.length ? b.product_ids.includes(p.id!) : (p.stock?.on_hand ?? 0) < (p.min_stock ?? 0)))
    const bySupplier = new Map<number, Item[]>()
    for (const p of low) {
      const sold30 = ((p.id ?? 1) * 7) % 40 + 10 // số bán 30 ngày giả
      const onOrder = pos.filter((x) => x.status === 'SENT' || x.status === 'PARTIAL').flatMap((x) => x.items).filter((i) => i.product_id === p.id).reduce((s, i) => s + i.base_qty - i.received_base_qty, 0)
      const onHand = p.stock?.on_hand ?? 0
      const baseQty = suggest(sold30, cover, onHand, onOrder)
      if (baseQty < 1) continue
      const supplierId = suppliers[((p.id ?? 1) - 1) % suppliers.length].id!
      const it = mkItem(++itemSeq, p.id!, p.units![0].id, baseQty, null)
      Object.assign(it, { on_hand: onHand, sold_30d: sold30, on_order: onOrder })
      bySupplier.set(supplierId, [...(bySupplier.get(supplierId) ?? []), it])
    }
    const created: PO[] = []
    for (const [supplierId, items] of bySupplier) {
      const id = ++poSeq
      const po: PO = { id, code: code(id), supplier_id: supplierId, supplier_name: supplierName(supplierId), status: 'DRAFT', expected_date: null, note: `Gợi ý từ hàng sắp hết (đủ ${cover} ngày)`, sent_at: null, created_at: new Date().toISOString(), items }
      pos.push(po)
      created.push(po)
    }
    return HttpResponse.json({ orders: created, unassigned: [] }, { status: 201 })
  }),
  http.get(`${API}/purchase-orders/:id`, ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const po = pos.find((x) => String(x.id) === params.id)
    return po ? HttpResponse.json(po) : problem(404, 'NOT_FOUND', 'Không tìm thấy đơn đặt hàng')
  }),
  http.patch(`${API}/purchase-orders/:id`, async ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const po = pos.find((x) => String(x.id) === params.id)
    if (!po) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn đặt hàng')
    if (po.status !== 'DRAFT') return problem(409, 'CONFLICT', 'Chỉ sửa được đơn nháp')
    const b = (await request.json()) as Input
    const e = validate(b, false)
    if (e) return e
    if (b.items && !b.items.length) return bad('items', 'Đơn cần ít nhất 1 dòng')
    if (b.supplier_id) { po.supplier_id = b.supplier_id; po.supplier_name = supplierName(b.supplier_id) }
    if (b.expected_date !== undefined) po.expected_date = b.expected_date || null
    if (b.note !== undefined) po.note = b.note || null
    if (b.items) po.items = buildItems(b.items)
    return HttpResponse.json(po)
  }),
  http.post(`${API}/purchase-orders/:id/send`, ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const po = pos.find((x) => String(x.id) === params.id)
    if (!po) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn đặt hàng')
    if (po.status !== 'DRAFT' && po.status !== 'SENT') return problem(409, 'CONFLICT', 'Đơn không ở trạng thái gửi được')
    if (po.status === 'DRAFT') { po.status = 'SENT'; po.sent_at = new Date().toISOString() }
    const lines = po.items.map((i, n) => `${n + 1}. ${i.product_name}: ${i.qty} ${i.unit_name}`).join('\n')
    const text = `Chào ${po.supplier_name}, Sỹ Mai Shop đặt hàng ${po.code}:\n${lines}\n${po.expected_date ? `Cần hàng trước ${po.expected_date}.\n` : ''}Cảm ơn!`
    return HttpResponse.json({ text, pdf_url: null, status: po.status })
  }),
  http.post(`${API}/purchase-orders/:id/cancel`, ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const po = pos.find((x) => String(x.id) === params.id)
    if (!po) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn đặt hàng')
    if (po.status === 'RECEIVED' || po.status === 'CANCELLED') return problem(409, 'CONFLICT', 'Đơn không hủy được')
    po.status = 'CANCELLED'
    return HttpResponse.json(po)
  }),
  http.post(`${API}/purchase-orders/:id/receive`, ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const po = pos.find((x) => String(x.id) === params.id)
    if (!po) return problem(404, 'NOT_FOUND', 'Không tìm thấy đơn đặt hàng')
    if (po.status !== 'SENT' && po.status !== 'PARTIAL') return problem(409, 'CONFLICT', 'Chỉ nhận hàng cho đơn đã gửi')
    return HttpResponse.json({ id: 900 + po.id, code: `PN${po.id}`, status: 'DRAFT', po_id: po.id, supplier_id: po.supplier_id, items: po.items.map((i) => ({ po_item_id: i.id, unit_id: i.unit_id, qty: i.qty })) }, { status: 201 })
  }),
]
