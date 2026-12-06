import { http, HttpResponse, delay } from 'msw'
import { suppliers } from './catalog'
import { batches } from './data'
import { API, problem, requireAuth } from './util'

/** F-12 NCC: ledger công nợ, trả nợ (Idempotency-Key), trả hàng NCC theo lô. Chỉ OWNER. */

type EntryType = 'OPENING' | 'RECEIPT' | 'PAYMENT' | 'RETURN' | 'ADJUST'
interface Entry {
  type: EntryType
  /** Dương = tăng nợ; âm = giảm nợ. */
  amount: number
  ref_code: string | null
  created_at: string
}

const DAY = 86_400_000
const ago = (d: number) => new Date(Date.now() - d * DAY).toISOString()

const ledger = new Map<number, Entry[]>([
  [1, [
    { type: 'OPENING', amount: 5_000_000, ref_code: null, created_at: ago(70) },
    { type: 'RECEIPT', amount: 9_000_000, ref_code: 'PN000012', created_at: ago(20) },
    { type: 'PAYMENT', amount: -1_500_000, ref_code: 'TT000003', created_at: ago(5) },
  ]],
  [2, [
    { type: 'RECEIPT', amount: 4_000_000, ref_code: 'PN000009', created_at: ago(30) },
    { type: 'PAYMENT', amount: -4_000_000, ref_code: 'TT000002', created_at: ago(10) },
  ]],
  [3, [{ type: 'RECEIPT', amount: 3_200_000, ref_code: 'PN000011', created_at: ago(40) }]],
])

/** Phân bổ số dư còn nợ vào các khoản nợ mới nhất trước (tuổi nợ). */
export function computeAging(entries: Entry[], balance: number, now = Date.now()) {
  const aging = { d0_30: 0, d31_60: 0, over_60: 0 }
  let left = balance
  const debts = entries.filter((e) => e.amount > 0).sort((a, b) => b.created_at.localeCompare(a.created_at))
  for (const e of debts) {
    if (left <= 0) break
    const take = Math.min(left, e.amount)
    const age = (now - new Date(e.created_at).getTime()) / DAY
    if (age <= 30) aging.d0_30 += take
    else if (age <= 60) aging.d31_60 += take
    else aging.over_60 += take
    left -= take
  }
  aging.over_60 += Math.max(left, 0)
  return aging
}

const keys = new Map<string, { sig: string; body: unknown }>()
let seq = 100

function idem(request: Request, scope: string, payload: unknown) {
  const key = request.headers.get('Idempotency-Key')
  if (!key) return { error: problem(400, 'VALIDATION_ERROR', 'Thiếu header Idempotency-Key') }
  const sig = JSON.stringify(payload)
  const prev = keys.get(`${scope}:${key}`)
  if (prev && prev.sig !== sig) return { error: problem(409, 'IDEMPOTENCY_CONFLICT', 'Idempotency-Key đã dùng cho nội dung khác') }
  return { key: `${scope}:${key}`, sig, prev: prev?.body }
}

const OWNER = ['OWNER']

export const suppliersHandlers = [
  http.get(`${API}/suppliers`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const url = new URL(request.url)
    const q = (url.searchParams.get('q') ?? '').toLowerCase()
    const hasDebt = url.searchParams.get('has_debt')
    let rows = suppliers
    if (q) rows = rows.filter((s) => `${s.name} ${s.code}`.toLowerCase().includes(q))
    if (hasDebt === 'true') rows = rows.filter((s) => (s.debt_balance ?? 0) > 0)
    // `aging` là mở rộng của mock (spec thiếu) để danh sách hiện tuổi nợ không phải gọi N lần.
    return HttpResponse.json({
      items: rows.map((s) => ({ ...s, aging: computeAging(ledger.get(s.id!) ?? [], s.debt_balance ?? 0) })),
    })
  }),
  http.post(`${API}/suppliers`, async ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const b = (await request.json()) as { name?: string; phone?: string; address?: string }
    if (!b.name?.trim()) return problem(422, 'VALIDATION_ERROR', 'Thiếu tên NCC', { errors: [{ field: 'name', message: 'Bắt buộc' }] })
    const id = suppliers.length + 1
    const s = { id, code: `NCC${String(id).padStart(3, '0')}`, name: b.name.trim(), phone: b.phone ?? null, address: b.address ?? null, debt_balance: 0 }
    suppliers.push(s)
    ledger.set(id, [])
    return HttpResponse.json(s, { status: 201 })
  }),
  http.get(`${API}/suppliers/:id/debt`, ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const s = suppliers.find((x) => String(x.id) === params.id)
    if (!s) return problem(404, 'NOT_FOUND', 'Không tìm thấy NCC')
    const entries = ledger.get(s.id!) ?? []
    return HttpResponse.json({
      supplier: s,
      balance: s.debt_balance,
      aging: computeAging(entries, s.debt_balance ?? 0),
      entries: [...entries].sort((x, y) => y.created_at.localeCompare(x.created_at)),
    })
  }),
  http.post(`${API}/suppliers/:id/payments`, async ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const body = (await request.json()) as { method?: string; amount?: number; note?: string }
    const k = idem(request, `sp${params.id}`, body)
    if (k.error) return k.error
    if (k.prev) return HttpResponse.json(k.prev, { status: 201 })
    const s = suppliers.find((x) => String(x.id) === params.id)
    if (!s) return problem(404, 'NOT_FOUND', 'Không tìm thấy NCC')
    const amount = body.amount ?? 0
    if (!Number.isInteger(amount) || amount < 1) return problem(422, 'VALIDATION_ERROR', 'Số tiền không hợp lệ', { errors: [{ field: 'amount', message: 'Phải là số nguyên ≥ 1' }] })
    if (amount > (s.debt_balance ?? 0)) return problem(422, 'AMOUNT_EXCEEDS_DEBT', 'Số tiền vượt quá công nợ')
    await delay(120)
    s.debt_balance = (s.debt_balance ?? 0) - amount
    const code = `TT${String(++seq).padStart(6, '0')}`
    ledger.get(s.id!)?.push({ type: 'PAYMENT', amount: -amount, ref_code: code, created_at: new Date().toISOString() })
    const res = { code, supplier_id: s.id, amount, method: body.method, balance: s.debt_balance }
    keys.set(k.key!, { sig: k.sig!, body: res })
    return HttpResponse.json(res, { status: 201 })
  }),
  http.post(`${API}/suppliers/returns`, async ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const body = (await request.json()) as {
      supplier_id?: number
      reason?: string
      items?: { batch_id: number; base_qty: number; unit_cost: number }[]
    }
    const k = idem(request, 'sr', body)
    if (k.error) return k.error
    if (k.prev) return HttpResponse.json(k.prev, { status: 201 })
    const s = suppliers.find((x) => x.id === body.supplier_id)
    if (!s) return problem(404, 'NOT_FOUND', 'Không tìm thấy NCC')
    const items = body.items ?? []
    if (items.length === 0) return problem(422, 'VALIDATION_ERROR', 'Cần ít nhất 1 lô', { errors: [{ field: 'items', message: 'Chọn ít nhất 1 lô' }] })
    // Khóa theo thứ tự lô như backend; kiểm đủ tồn trước khi trừ (tất cả hoặc không).
    const sorted = [...items].sort((x, y) => x.batch_id - y.batch_id)
    for (const it of sorted) {
      const b = batches.find((x) => x.id === it.batch_id)
      if (!b) return problem(404, 'NOT_FOUND', `Không thấy lô #${it.batch_id}`)
      if (!Number.isInteger(it.base_qty) || it.base_qty < 1 || it.base_qty > (b.qty_on_hand ?? 0))
        return problem(422, 'INSUFFICIENT_STOCK', `Lô ${b.batch_code} chỉ còn ${b.qty_on_hand}`)
    }
    await delay(150)
    let total = 0
    for (const it of sorted) {
      const b = batches.find((x) => x.id === it.batch_id)!
      b.qty_on_hand = (b.qty_on_hand ?? 0) - it.base_qty
      total += it.base_qty * it.unit_cost
    }
    s.debt_balance = (s.debt_balance ?? 0) - total
    const code = `TH${String(++seq).padStart(6, '0')}`
    ledger.get(s.id!)?.push({ type: 'RETURN', amount: -total, ref_code: code, created_at: new Date().toISOString() })
    const res = { code, supplier_id: s.id, total, balance: s.debt_balance }
    keys.set(k.key!, { sig: k.sig!, body: res })
    return HttpResponse.json(res, { status: 201 })
  }),
]
