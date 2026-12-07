import { http, HttpResponse, delay } from 'msw'
import type { components } from '../schema'
import { batches, customers, daysLeft, fold, products } from './data'
import { API, problem, requireAuth } from './util'

type S = components['schemas']
type Input = S['PosOrderInput']

/** Mock POS: tạo đơn FEFO giả (trừ lô HSD gần nhất trong mockData.batches), idempotency theo key, VietQR giả. */

const MOCK_PIN_TOKEN_PREFIX = 'appr.'
const MOCK_BANK = { bank_bin: '970436', account_no: '0123456789', account_name: 'SY MAI SHOP' }

const replay = new Map<string, { sig: string; order: S['Order'] }>()
let seq = 11

const todayStr = () => new Date().toISOString().slice(0, 10)

function orderCode(): string {
  const d = new Date()
  const yy = String(d.getFullYear()).slice(2)
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const dd = String(d.getDate()).padStart(2, '0')
  return `SM${yy}${mm}${dd}${String(++seq).padStart(4, '0')}`
}

function crc16(s: string): string {
  let crc = 0xffff
  for (let i = 0; i < s.length; i++) {
    crc ^= s.charCodeAt(i) << 8
    for (let b = 0; b < 8; b++) crc = crc & 0x8000 ? ((crc << 1) ^ 0x1021) & 0xffff : (crc << 1) & 0xffff
  }
  return crc.toString(16).toUpperCase().padStart(4, '0')
}

/** Payload giống cấu trúc EMVCo VietQR (đủ để quét thử, không dùng thật). */
function emvPayload(amount: number, content: string): string {
  const tlv = (id: string, v: string) => id + String(v.length).padStart(2, '0') + v
  const acct = tlv('00', 'A000000727') + tlv('01', tlv('00', MOCK_BANK.bank_bin) + tlv('01', MOCK_BANK.account_no)) + tlv('02', 'QRIBFTTA')
  const body =
    tlv('00', '01') + tlv('01', '12') + tlv('38', acct) + tlv('53', '704') + tlv('54', String(amount)) +
    tlv('58', 'VN') + tlv('62', tlv('08', content)) + '6304'
  return body + crc16(body)
}

function fefoPlan(productId: number, baseQty: number) {
  const p = products.find((x) => x.id === productId)!
  if (!p.track_expiry) {
    return (p.stock?.on_hand ?? 0) >= baseQty ? { ok: true as const, takes: [] as { batch: S['Batch']; qty: number }[] } : { ok: false as const, available: p.stock?.on_hand ?? 0 }
  }
  const pool = batches
    .filter((b) => b.product_id === productId && !b.is_blocked && (b.qty_on_hand ?? 0) > 0 && (b.expiry_date ?? '9999') >= todayStr())
    .sort((a, b) => (a.expiry_date ?? '').localeCompare(b.expiry_date ?? '') || (a.id ?? 0) - (b.id ?? 0))
  const available = pool.reduce((s, b) => s + (b.qty_on_hand ?? 0), 0)
  if (available < baseQty) return { ok: false as const, available }
  let need = baseQty
  const takes: { batch: S['Batch']; qty: number }[] = []
  for (const b of pool) {
    if (need <= 0) break
    const q = Math.min(need, b.qty_on_hand ?? 0)
    takes.push({ batch: b, qty: q })
    need -= q
  }
  return { ok: true as const, takes }
}

/** Điểm khớp 1 token với chuỗi đã bỏ dấu: đầu từ 3 > chứa 2 > viết tắt (chuỗi con rời rạc) 1; 0 = không khớp. */
function tokenScore(hay: string, token: string): number {
  if (hay.split(/\s+/).some((w) => w.startsWith(token))) return 3
  if (hay.includes(token)) return 2
  let i = 0
  for (const ch of hay) if (ch === token[i] && ++i === token.length) return 1
  return 0
}

function nearestExpiry(productId: number): string | null {
  return (
    batches
      .filter((b) => b.product_id === productId && !b.is_blocked && (b.qty_on_hand ?? 0) > 0 && (daysLeft(b.expiry_date) ?? 0) >= 0)
      .map((b) => b.expiry_date as string)
      .sort()[0] ?? null
  )
}

let refSeq = 0

export const posHandlers = [
  /** Tìm không dấu + viết tắt ("mej 0" → Meiji số 0) hoặc quét mã (mô phỏng pg_trgm + unaccent). */
  http.get(`${API}/pos/lookup`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const url = new URL(request.url)
    const barcode = url.searchParams.get('barcode')
    const tokens = fold(url.searchParams.get('q') ?? '').trim().split(/\s+/).filter(Boolean)
    const hits: { score: number; item: S['SellableUnit'] }[] = []
    for (const p of products) {
      if (!p.is_active) continue
      for (const u of p.units ?? []) {
        let score = 0
        if (barcode) score = u.barcodes?.includes(barcode) ? 1 : 0
        else if (tokens.length) {
          const hay = fold(`${p.name} ${p.sku} ${u.name}`)
          const s = tokens.map((t) => tokenScore(hay, t))
          score = s.every((x) => x > 0) ? s.reduce((x, y) => x + y, 0) : 0
        }
        if (score > 0)
          hits.push({
            score,
            item: {
              unit_id: u.id, product_id: p.id, product_name: p.name, unit_name: u.name, factor: u.factor, price: u.price,
              available_base_qty: p.stock?.on_hand ?? 0, nearest_expiry: nearestExpiry(p.id!), image_url: null,
            },
          })
      }
    }
    if (barcode && hits.length === 0) return problem(404, 'NOT_FOUND', 'Không tìm thấy mã vạch')
    hits.sort((x, y) => y.score - x.score)
    return HttpResponse.json({ items: hits.slice(0, 20).map((h) => h.item) })
  }),

  http.post(`${API}/pos/orders`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(120)
    const key = request.headers.get('Idempotency-Key')
    if (!key) return problem(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const body = (await request.json()) as Input
    const sig = JSON.stringify(body)
    const prev = replay.get(key)
    if (prev) {
      if (prev.sig !== sig) return problem(409, 'IDEMPOTENCY_CONFLICT', 'Idempotency-Key đã dùng cho đơn khác')
      return HttpResponse.json(prev.order, { status: 201 })
    }
    if (!body.items?.length) return problem(422, 'VALIDATION_ERROR', 'Giỏ hàng trống')

    // 1. Giá & đơn vị
    type Resolved = { p: S['Product']; u: S['Unit']; qty: number; discount: number }
    const rows: Resolved[] = []
    const changes: { unit_id: number; old_price: number; new_price: number }[] = []
    for (const it of body.items) {
      const p = products.find((x) => x.units?.some((u) => u.id === it.unit_id))
      const u = p?.units?.find((x) => x.id === it.unit_id)
      if (!p || !u || !(it.qty > 0)) return problem(422, 'VALIDATION_ERROR', 'Dòng hàng không hợp lệ')
      if (it.unit_price != null && it.unit_price !== u.price) changes.push({ unit_id: it.unit_id, old_price: it.unit_price, new_price: u.price ?? 0 })
      rows.push({ p, u, qty: it.qty, discount: it.discount_amount ?? 0 })
    }
    if (changes.length) return problem(409, 'PRICE_CHANGED', 'Giá đã thay đổi, vui lòng cập nhật giỏ hàng', { meta: { unit_id: changes[0].unit_id, price: changes[0].new_price } })

    // 2. Tồn kho (gộp theo sản phẩm vì nhiều ĐVT cùng trừ 1 kho gốc)
    const needByProduct = new Map<number, number>()
    for (const r of rows) needByProduct.set(r.p.id!, (needByProduct.get(r.p.id!) ?? 0) + r.qty * (r.u.factor ?? 1))
    const shortages: { product_id: number; unit_id: number; product_name: string; requested: number; available: number }[] = []
    for (const [pid, need] of needByProduct) {
      const plan = fefoPlan(pid, need)
      if (!plan.ok) {
        const r = rows.find((x) => x.p.id === pid)!
        shortages.push({ product_id: pid, unit_id: r.u.id!, product_name: r.p.name!, requested: need, available: plan.available })
      }
    }
    if (shortages.length) return problem(409, 'INSUFFICIENT_STOCK', 'Không đủ tồn kho', { meta: { product_id: shortages[0].product_id, requested: shortages[0].requested, available: shortages[0].available } })

    // 3. Tiền
    const subtotal = rows.reduce((s, r) => s + (r.u.price ?? 0) * r.qty, 0)
    const lineDiscount = rows.reduce((s, r) => s + Math.min(r.discount, (r.u.price ?? 0) * r.qty), 0)
    const orderDiscount = Math.min(body.order_discount ?? 0, subtotal - lineDiscount)
    const total = subtotal - lineDiscount - orderDiscount
    const max = a.user.max_discount_pct ?? 0
    const overLine = rows.some((r) => r.discount * 100 > max * (r.u.price ?? 0) * r.qty)
    const overOrder = orderDiscount * 100 > max * (subtotal - lineDiscount)
    const approved = !!body.approval_token?.startsWith(MOCK_PIN_TOKEN_PREFIX)
    if ((overLine || overOrder) && !approved) {
      return problem(403, 'APPROVAL_REQUIRED', 'Giảm giá vượt hạn mức, cần quản lý duyệt', { meta: { actions: ['DISCOUNT_OVER_LIMIT'] } })
    }
    const paid = body.payments.reduce((s, p) => s + p.amount, 0)
    if (paid !== total) return problem(422, 'VALIDATION_ERROR', `Tổng thanh toán (${paid}) khác tổng đơn (${total})`)
    const debt = body.payments.filter((p) => p.method === 'DEBT').reduce((s, p) => s + p.amount, 0)
    const customer = customers.find((c) => c.id === body.customer_id)
    if (debt > 0) {
      if (!customer?.phone) return problem(422, 'VALIDATION_ERROR', 'Ghi nợ chỉ dành cho khách có số điện thoại')
      const over = (customer.debt_balance ?? 0) + debt > (customer.debt_limit ?? 0)
      if (over && !approved && a.user.role === 'STAFF') {
        return problem(403, 'APPROVAL_REQUIRED', 'Vượt hạn mức nợ, cần quản lý duyệt', { meta: { actions: ['DEBT_OVER_LIMIT'] } })
      }
    }

    // 4. FEFO trừ kho
    const items: NonNullable<S['Order']['items']> = []
    let id = 1
    for (const r of rows) {
      const pid = r.p.id!
      const base = r.qty * (r.u.factor ?? 1)
      const plan = fefoPlan(pid, base) // tính lại sau các dòng trước đã trừ
      const taken: { batch_code?: string; expiry_date?: string | null; base_qty?: number }[] = []
      if (plan.ok) {
        for (const t of plan.takes) {
          t.batch.qty_on_hand = (t.batch.qty_on_hand ?? 0) - t.qty
          taken.push({ batch_code: t.batch.batch_code, expiry_date: t.batch.expiry_date, base_qty: t.qty })
        }
        if (r.p.stock) r.p.stock.on_hand = (r.p.stock.on_hand ?? 0) - base
      }
      const gross = (r.u.price ?? 0) * r.qty
      const disc = Math.min(r.discount, gross)
      items.push({ id: id++, product_name: r.p.name, unit_name: r.u.name, qty: r.qty, unit_price: r.u.price, discount_amount: disc, line_total: gross - disc, batches: taken })
    }

    const cashReceived = body.payments.filter((p) => p.method === 'CASH').reduce((s, p) => s + (p.cash_received ?? p.amount), 0)
    const cashAmount = body.payments.filter((p) => p.method === 'CASH').reduce((s, p) => s + p.amount, 0)
    const now = new Date().toISOString()
    const order: S['Order'] = {
      id: seq,
      code: orderCode(),
      channel: 'POS',
      status: 'COMPLETED',
      payment_status: debt > 0 ? (debt === total ? 'UNPAID' : 'PARTIAL') : 'PAID',
      fulfillment: 'IN_STORE',
      customer: customer ? { id: customer.id, name: customer.name, phone: customer.phone } : null,
      shipping_address: null,
      items,
      subtotal,
      discount_amount: lineDiscount + orderDiscount,
      shipping_fee: 0,
      total,
      paid_amount: total - debt,
      change_amount: Math.max(0, cashReceived - cashAmount),
      voucher_discount: 0,
      points_redeemed: 0,
      points_discount: 0,
      points_earned: customer ? Math.floor(total / 10000) : 0,
      payments: body.payments.map((p) => ({ method: p.method, amount: p.amount })),
      created_at: now,
      updated_at: now,
    }
    if (customer && debt > 0) customer.debt_balance = (customer.debt_balance ?? 0) + debt
    replay.set(key, { sig, order })
    return HttpResponse.json(order, { status: 201 })
  }),

  http.post(`${API}/pos/vietqr`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(80)
    const body = (await request.json()) as { amount: number; ref?: string }
    if (!(body.amount >= 1000)) return problem(422, 'VALIDATION_ERROR', 'amount không hợp lệ')
    const ref = body.ref || `SM261207${String(++refSeq).padStart(4, "0")}`
    const vietqr: S['VietQR'] = {
      ref,
      expires_at: new Date(Date.now() + 30 * 60_000).toISOString(),
      payload: emvPayload(body.amount, ref),
      image_url: `https://img.vietqr.io/image/${MOCK_BANK.bank_bin}-${MOCK_BANK.account_no}-compact2.png?amount=${body.amount}&addInfo=${encodeURIComponent(ref)}`,
      ...MOCK_BANK,
      amount: body.amount,
      content: ref,
    }
    return HttpResponse.json(vietqr)
  }),
]
