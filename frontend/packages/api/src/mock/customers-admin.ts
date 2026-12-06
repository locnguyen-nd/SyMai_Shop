import { http, HttpResponse, delay, type JsonBodyType } from 'msw'
import type { components } from '../schema'
import { customers as seed, fold } from './data'
import { hooks, orders } from './orders'
import { API, page, problem, requireAuth } from './util'

type S = components['schemas']
type Entry = { id: number; type: 'OPENING' | 'SALE_ON_CREDIT' | 'PAYMENT' | 'RETURN' | 'ADJUST'; amount: number; order_code: string | null; created_at: string }
type Tier = NonNullable<S['LoyaltyAccount']['tier']>

/** Mock khách hàng + sổ nợ + điểm/hạng (F-05). Amount sổ nợ: dương = tăng nợ, âm = giảm nợ (giả định). */

const day = (n: number) => new Date(Date.now() - n * 86400_000).toISOString()

export const customers: S['Customer'][] = [
  ...seed.map((c) => ({ ...c })),
  { id: 155, code: 'KH000155', name: 'Chị Lan', phone: '0933222111', address: '8 Hai Bà Trưng', debt_balance: 480000, debt_limit: 1000000, total_spent: 6200000 },
  { id: 156, code: 'KH000156', name: 'Anh Nam', phone: '0977888999', address: null, debt_balance: 0, debt_limit: 500000, total_spent: 41500000 },
  { id: 157, code: 'KH000157', name: 'Chị Mai', phone: '0901000111', address: '3 Nguyễn Huệ', debt_balance: 0, debt_limit: 0, total_spent: 1040000 },
]

const ledgers = new Map<number, Entry[]>()
let entrySeq = 1000
for (const c of customers) {
  const d = c.debt_balance ?? 0
  const list: Entry[] = []
  if (d > 0) {
    const open = Math.round(d / 2 / 1000) * 1000
    list.push({ id: ++entrySeq, type: 'OPENING', amount: open, order_code: null, created_at: day(60) })
    list.push({ id: ++entrySeq, type: 'SALE_ON_CREDIT', amount: d - open + 100000, order_code: c.id === 154 ? 'SM2612010113' : 'SM2611280099', created_at: day(20) })
    list.push({ id: ++entrySeq, type: 'PAYMENT', amount: -100000, order_code: null, created_at: day(8) })
  }
  ledgers.set(c.id!, list)
}

const points = new Map<number, number>([[152, 1845], [153, 235], [154, 980], [155, 620], [156, 4150], [157, 104]])
const pointLog = new Map<number, NonNullable<S['LoyaltyAccount']['recent']>>()

const TIERS: { min: number; tier: Tier }[] = [
  { min: 0, tier: { code: 'MEMBER', name: 'Thành viên', earn_multiplier: 1 } },
  { min: 5_000_000, tier: { code: 'SILVER', name: 'Bạc', earn_multiplier: 1.2 } },
  { min: 15_000_000, tier: { code: 'GOLD', name: 'Vàng', earn_multiplier: 1.5 } },
  { min: 40_000_000, tier: { code: 'DIAMOND', name: 'Kim cương', earn_multiplier: 2 } },
]

function loyalty(c: S['Customer']): S['LoyaltyAccount'] {
  const spend = c.total_spent ?? 0
  const idx = TIERS.reduce((acc, t, i) => (spend >= t.min ? i : acc), 0)
  const next = TIERS[idx + 1]
  const bal = points.get(c.id!) ?? 0
  return {
    customer_id: c.id, name: c.name, tier: TIERS[idx].tier, points_balance: bal, points_value: bal * 100, spend_12m: spend,
    next_tier: next ? { name: next.tier.name, remaining_spend: next.min - spend } : null,
    expiring_soon: bal > 500 ? { points: 120, date: new Date(Date.now() + 25 * 86400_000).toISOString().slice(0, 10) } : null,
    recent: [
      ...(pointLog.get(c.id!) ?? []),
      { type: 'EARN', points: 38, order_code: 'SM2612010111', created_at: day(3) },
      { type: 'EARN', points: 52, order_code: 'SM2611250064', created_at: day(15) },
      { type: 'REDEEM', points: -200, order_code: 'SM2611100031', created_at: day(30) },
    ],
  }
}

function applyDebtPayment(c: S['Customer'], amount: number, note: string) {
  c.debt_balance = (c.debt_balance ?? 0) - amount
  ledgers.get(c.id!)?.push({ id: ++entrySeq, type: 'PAYMENT', amount: -amount, order_code: note ? null : null, created_at: new Date().toISOString() })
}
hooks.onAssignCustomer = (id, amount) => {
  const c = customers.find((x) => x.id === id)
  if (c) applyDebtPayment(c, Math.min(amount, c.debt_balance ?? 0), '')
}

const phoneOk = (p: string) => /^0\d{9}$/.test(p)
const replay = new Map<string, { sig: string; body: JsonBodyType }>()

function validate(body: Partial<S['CustomerInput']>, selfId?: number) {
  const errors: { field: string; message: string }[] = []
  if (!body.name?.trim()) errors.push({ field: 'name', message: 'Nhập tên khách' })
  if (!phoneOk((body.phone ?? '').trim())) errors.push({ field: 'phone', message: 'SĐT gồm 10 số, bắt đầu bằng 0' })
  if (errors.length) return problem(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })
  if (customers.some((c) => c.phone === body.phone!.trim() && c.id !== selfId))
    return problem(409, 'PHONE_EXISTS', 'SĐT đã tồn tại', { errors: [{ field: 'phone', message: 'SĐT này đã có khách khác' }] })
  return null
}

export const customersAdminHandlers = [
  http.get(`${API}/customers`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const u = new URL(request.url)
    const q = fold(u.searchParams.get('q') ?? '').trim()
    let rows = customers
    if (q) rows = rows.filter((c) => fold(`${c.name} ${c.phone} ${c.code}`).includes(q))
    if (u.searchParams.get('has_debt') === 'true') rows = rows.filter((c) => (c.debt_balance ?? 0) > 0)
    return HttpResponse.json(page(rows, u))
  }),
  http.post(`${API}/customers`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(100)
    const body = (await request.json()) as S['CustomerInput']
    const bad = validate(body)
    if (bad) return bad
    const id = Math.max(...customers.map((c) => c.id ?? 0)) + 1
    const c: S['Customer'] = {
      id, code: `KH${String(id).padStart(6, '0')}`, name: body.name.trim(), phone: body.phone.trim(),
      address: body.address ?? null, debt_balance: 0, debt_limit: body.debt_limit ?? 0, total_spent: 0,
    }
    customers.push(c)
    ledgers.set(id, [])
    points.set(id, 0)
    return HttpResponse.json(c, { status: 201 })
  }),
  http.get(`${API}/customers/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const c = customers.find((x) => String(x.id) === params.id)
    return c ? HttpResponse.json(c) : problem(404, 'NOT_FOUND', 'Không tìm thấy khách hàng')
  }),
  http.put(`${API}/customers/:id`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(100)
    const c = customers.find((x) => String(x.id) === params.id)
    if (!c) return problem(404, 'NOT_FOUND', 'Không tìm thấy khách hàng')
    const body = (await request.json()) as S['CustomerInput']
    const bad = validate(body, c.id)
    if (bad) return bad
    // hạn mức nợ chỉ OWNER đổi
    Object.assign(c, { name: body.name.trim(), phone: body.phone.trim(), address: body.address ?? null })
    if (a.user.role === 'OWNER' && body.debt_limit != null) c.debt_limit = body.debt_limit
    return HttpResponse.json(c)
  }),
  http.get(`${API}/customers/:id/debt`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const c = customers.find((x) => String(x.id) === params.id)
    if (!c) return problem(404, 'NOT_FOUND', 'Không tìm thấy khách hàng')
    const entries = [...(ledgers.get(c.id!) ?? [])].sort((x, y) => y.created_at.localeCompare(x.created_at))
    return HttpResponse.json({ balance: c.debt_balance, debt_limit: c.debt_limit, entries })
  }),
  http.post(`${API}/customers/:id/debt-payments`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(120)
    const key = request.headers.get('Idempotency-Key')
    if (!key) return problem(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const c = customers.find((x) => String(x.id) === params.id)
    if (!c) return problem(404, 'NOT_FOUND', 'Không tìm thấy khách hàng')
    const raw = await request.text()
    const prev = replay.get(key)
    if (prev) return prev.sig === raw ? HttpResponse.json(prev.body, { status: 201 }) : problem(409, 'IDEMPOTENCY_CONFLICT', 'Idempotency-Key đã dùng cho khoản khác')
    const body = JSON.parse(raw) as { method?: string; amount?: number; note?: string }
    if (!body.amount || body.amount < 1 || !['CASH', 'BANK_TRANSFER'].includes(body.method ?? ''))
      return problem(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors: [{ field: 'amount', message: 'Nhập số tiền thu' }] })
    if (body.amount > (c.debt_balance ?? 0))
      return problem(422, 'AMOUNT_EXCEEDS_DEBT', 'Số tiền thu lớn hơn số nợ hiện tại', { errors: [{ field: 'amount', message: `Tối đa ${c.debt_balance}đ` }] })
    applyDebtPayment(c, body.amount, body.note ?? '')
    const res = { balance: c.debt_balance, amount: body.amount }
    replay.set(key, { sig: raw, body: res })
    return HttpResponse.json(res, { status: 201 })
  }),
  http.get(`${API}/customers/:id/history`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const rows = orders
      .filter((o) => String(o.customer_id) === params.id)
      .sort((x, y) => (y.created_at ?? '').localeCompare(x.created_at ?? ''))
    return HttpResponse.json(page(rows, new URL(request.url)))
  }),
  http.get(`${API}/customers/:id/loyalty`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const c = customers.find((x) => String(x.id) === params.id)
    return c ? HttpResponse.json(loyalty(c)) : problem(404, 'NOT_FOUND', 'Không tìm thấy khách hàng')
  }),
  http.post(`${API}/customers/:id/loyalty/adjust`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const c = customers.find((x) => String(x.id) === params.id)
    if (!c) return problem(404, 'NOT_FOUND', 'Không tìm thấy khách hàng')
    const body = (await request.json()) as { points?: number; note?: string }
    if (!body.points || !body.note?.trim())
      return problem(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors: [{ field: body.points ? 'note' : 'points', message: 'Bắt buộc nhập (điểm khác 0 và lý do)' }] })
    const bal = (points.get(c.id!) ?? 0) + body.points
    if (bal < 0) return problem(422, 'POINTS_INSUFFICIENT', 'Điểm sau điều chỉnh không được âm')
    points.set(c.id!, bal)
    pointLog.set(c.id!, [{ type: 'ADJUST', points: body.points, order_code: null, created_at: new Date().toISOString() }, ...(pointLog.get(c.id!) ?? [])])
    return HttpResponse.json(loyalty(c), { status: 201 })
  }),
]
