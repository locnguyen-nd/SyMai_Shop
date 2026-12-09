import { http, HttpResponse } from 'msw'
import { API, problem, requireAuth } from './util'

/**
 * MOCK — O-13 sổ quỹ. Backend chưa có; hình dạng response ngoài CashEntry/CashEntryInput/RecurringExpenseInput
 * (spec chưa khai schema) do mock tự định nghĩa, ghi ở frontend/pos/src/features/cashbook/types.ts.
 * Chỉ OWNER.
 */
const OWNER = ['OWNER']
const dayMs = 86_400_000
const dateIn = (d: number) => new Date(Date.now() + d * dayMs + 7 * 3_600_000).toISOString().slice(0, 10)
const monthStart = (offset: number) => {
  const d = new Date(Date.now() + 7 * 3_600_000)
  return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + offset, 1)).toISOString().slice(0, 10)
}

interface Cat { id: number; name: string; direction: 'IN' | 'OUT'; kind: 'RECURRING' | 'VARIABLE'; is_opex: boolean; is_active: boolean }
interface Entry {
  id: number; entry_date: string; direction: 'IN' | 'OUT'; category_id: number; amount: number; account: 'CASH' | 'BANK'
  status: 'POSTED' | 'PENDING' | 'CANCELLED'; note?: string; recurring_id: number | null
}
interface Rec {
  id: number; category_id: number; name: string; amount: number; account: 'CASH' | 'BANK'; frequency: 'MONTHLY' | 'WEEKLY'
  day_of_month?: number; weekday?: number; auto_post: boolean; next_run_date: string; is_active: boolean
}

const cats: Cat[] = [
  ['Tiền thuê mặt bằng', 'OUT', 'RECURRING', true], ['Tiền điện', 'OUT', 'RECURRING', true], ['Tiền nước', 'OUT', 'RECURRING', true],
  ['Internet/điện thoại', 'OUT', 'RECURRING', true], ['Lương nhân viên', 'OUT', 'RECURRING', true],
  ['Phí ship/vận chuyển', 'OUT', 'VARIABLE', true], ['Marketing/quảng cáo', 'OUT', 'VARIABLE', true], ['Bao bì/văn phòng phẩm', 'OUT', 'VARIABLE', true],
  ['Sửa chữa/bảo trì', 'OUT', 'VARIABLE', true], ['Chi khác', 'OUT', 'VARIABLE', true],
  ['Thu khác', 'IN', 'VARIABLE', true], ['Chủ shop rút tiền/bổ sung vốn', 'OUT', 'VARIABLE', false],
].map(([name, direction, kind, is_opex], i) => ({ id: i + 1, name, direction, kind, is_opex, is_active: true }) as unknown as Cat)

const entries: Entry[] = [
  { id: 1, entry_date: dateIn(-12), direction: 'OUT', category_id: 1, amount: 3_500_000, account: 'BANK', status: 'POSTED', recurring_id: 1 },
  { id: 2, entry_date: dateIn(-9), direction: 'OUT', category_id: 6, amount: 120_000, account: 'CASH', status: 'POSTED', note: 'Ship đơn web', recurring_id: null },
  { id: 3, entry_date: dateIn(-5), direction: 'IN', category_id: 11, amount: 200_000, account: 'CASH', status: 'POSTED', note: 'Bán phế liệu thùng carton', recurring_id: null },
  { id: 4, entry_date: dateIn(-2), direction: 'OUT', category_id: 2, amount: 900_000, account: 'BANK', status: 'PENDING', note: 'Dự kiến, chờ số thật', recurring_id: 2 },
  { id: 5, entry_date: dateIn(-1), direction: 'OUT', category_id: 7, amount: 450_000, account: 'BANK', status: 'POSTED', note: 'Quảng cáo Facebook', recurring_id: null },
]
const recurring: Rec[] = [
  { id: 1, category_id: 1, name: 'Tiền thuê mặt bằng', amount: 3_500_000, account: 'BANK', frequency: 'MONTHLY', day_of_month: 5, auto_post: true, next_run_date: dateIn(18), is_active: true },
  { id: 2, category_id: 2, name: 'Tiền điện', amount: 900_000, account: 'BANK', frequency: 'MONTHLY', day_of_month: 10, auto_post: false, next_run_date: dateIn(25), is_active: true },
]
let entrySeq = 100
let catSeq = 100
let recSeq = 100

/** Dòng bán hàng/trả NCC giả để sổ quỹ có dữ liệu (nguồn v_cashbook). */
const synthetic = [
  { date: dateIn(-20), account: 'CASH', direction: 'IN', amount: 4_800_000, source: 'SALE', ref_id: 11 },
  { date: dateIn(-14), account: 'BANK', direction: 'IN', amount: 7_250_000, source: 'SALE', ref_id: 14 },
  { date: dateIn(-10), account: 'BANK', direction: 'OUT', amount: 1_500_000, source: 'SUPPLIER_PAYMENT', ref_id: 3 },
  { date: dateIn(-8), account: 'CASH', direction: 'IN', amount: 3_150_000, source: 'SALE', ref_id: 21 },
  { date: dateIn(-4), account: 'CASH', direction: 'IN', amount: 350_000, source: 'DEBT_PAYMENT', ref_id: 5 },
  { date: dateIn(-3), account: 'BANK', direction: 'IN', amount: 2_900_000, source: 'SALE', ref_id: 25 },
  { date: dateIn(0), account: 'CASH', direction: 'IN', amount: 1_260_000, source: 'SALE', ref_id: 30 },
] as const
const BASE = { CASH: 5_000_000, BANK: 20_000_000 }

function ledger(account: 'CASH' | 'BANK') {
  const rows = [
    ...synthetic.filter((s) => s.account === account).map((s) => ({ at: s.date, account, direction: s.direction as 'IN' | 'OUT', amount: s.amount, source: s.source as string, ref_id: s.ref_id })),
    ...entries.filter((e) => e.status === 'POSTED' && e.account === account).map((e) => ({ at: e.entry_date, account, direction: e.direction, amount: e.amount, source: 'CASH_ENTRY', ref_id: e.id })),
  ]
  return rows.sort((a, b) => a.at.localeCompare(b.at))
}
const signed = (r: { direction: 'IN' | 'OUT'; amount: number }) => (r.direction === 'IN' ? r.amount : -r.amount)

const bad = (field: string, message: string) => problem(422, 'VALIDATION_ERROR', message, { errors: [{ field, message }] })
const idemSeen = new Map<string, Entry>()

export const cashHandlers = [
  http.get(`${API}/cash/categories`, ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    return HttpResponse.json({ items: cats })
  }),
  http.post(`${API}/cash/categories`, async ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const b = (await request.json()) as Partial<Cat>
    if (!b.name?.trim()) return bad('name', 'Thiếu tên danh mục')
    if (cats.some((c) => c.name.toLowerCase() === b.name!.trim().toLowerCase())) return problem(409, 'CONFLICT', 'Tên danh mục đã tồn tại')
    const c: Cat = { id: ++catSeq, name: b.name.trim(), direction: b.direction ?? 'OUT', kind: b.kind ?? 'VARIABLE', is_opex: b.is_opex ?? true, is_active: true }
    cats.push(c)
    return HttpResponse.json(c, { status: 201 })
  }),
  http.get(`${API}/cash/entries`, ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const u = new URL(request.url)
    const from = u.searchParams.get('from')
    const to = u.searchParams.get('to')
    const status = u.searchParams.get('status')
    const rows = entries
      .filter((e) => (!from || e.entry_date >= from) && (!to || e.entry_date <= to) && (!status || e.status === status))
      .sort((x, y) => y.entry_date.localeCompare(x.entry_date) || y.id - x.id)
    return HttpResponse.json(rows) // spec: mảng trần
  }),
  http.post(`${API}/cash/entries`, async ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const key = request.headers.get('Idempotency-Key')
    if (!key) return bad('Idempotency-Key', 'Thiếu Idempotency-Key')
    const seen = idemSeen.get(key)
    if (seen) return HttpResponse.json(seen, { status: 201 })
    const b = (await request.json()) as Partial<Entry>
    if (!b.amount || b.amount < 1) return bad('amount', 'Số tiền phải > 0')
    const cat = cats.find((c) => c.id === b.category_id)
    if (!cat) return bad('category_id', 'Chọn danh mục')
    if (cat.direction !== b.direction) return bad('direction', 'Danh mục không đúng chiều thu/chi')
    const e: Entry = { id: ++entrySeq, entry_date: b.entry_date ?? dateIn(0), direction: b.direction!, category_id: b.category_id!, amount: b.amount, account: b.account ?? 'CASH', status: 'POSTED', note: b.note, recurring_id: null }
    entries.push(e)
    idemSeen.set(key, e)
    return HttpResponse.json(e, { status: 201 })
  }),
  http.post(`${API}/cash/entries/:id/cancel`, ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const e = entries.find((x) => x.id === Number(params.id))
    if (!e) return problem(404, 'NOT_FOUND', 'Không có phiếu')
    if (e.status === 'CANCELLED') return problem(409, 'CONFLICT', 'Phiếu đã hủy')
    e.status = 'CANCELLED'
    return HttpResponse.json(e)
  }),
  http.patch(`${API}/cash/categories/:id`, async ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const c = cats.find((x) => x.id === Number(params.id))
    if (!c) return problem(404, 'NOT_FOUND', 'Không có danh mục')
    Object.assign(c, (await request.json()) as Partial<Cat>)
    return HttpResponse.json(c)
  }),
  http.delete(`${API}/cash/categories/:id`, ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const id = Number(params.id)
    if (entries.some((e) => e.category_id === id) || recurring.some((r) => r.category_id === id)) return problem(409, 'CATEGORY_IN_USE' as never, 'Danh mục đã được dùng')
    const i = cats.findIndex((x) => x.id === id)
    if (i < 0) return problem(404, 'NOT_FOUND', 'Không có danh mục')
    cats.splice(i, 1)
    return new HttpResponse(null, { status: 204 })
  }),
  http.post(`${API}/cash/entries/:id/confirm`, async ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const e = entries.find((x) => String(x.id) === params.id)
    if (!e) return problem(404, 'NOT_FOUND', 'Không tìm thấy phiếu')
    const b = (await request.json()) as { amount?: number; note?: string }
    if (!b.amount || b.amount < 1) return bad('amount', 'Số tiền phải > 0')
    if (e.status === 'PENDING') {
      e.status = 'POSTED'
      e.amount = b.amount
      if (b.note !== undefined) e.note = b.note
    } else if (e.status === 'CANCELLED') return problem(409, 'CONFLICT', 'Phiếu đã hủy')
    return HttpResponse.json(e) // đã POSTED: idempotent
  }),
  http.get(`${API}/cash/recurring`, ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    return HttpResponse.json({ items: recurring })
  }),
  http.post(`${API}/cash/recurring`, async ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const b = (await request.json()) as Partial<Rec>
    if (!b.name?.trim()) return bad('name', 'Thiếu tên')
    if (!b.amount || b.amount < 1) return bad('amount', 'Số tiền phải > 0')
    if (!b.category_id || !cats.some((c) => c.id === b.category_id)) return bad('category_id', 'Chọn danh mục')
    const r: Rec = {
      id: ++recSeq, category_id: b.category_id, name: b.name.trim(), amount: b.amount, account: b.account ?? 'BANK', frequency: b.frequency ?? 'MONTHLY',
      day_of_month: b.day_of_month, weekday: b.weekday, auto_post: b.auto_post ?? false, next_run_date: dateIn(7), is_active: b.is_active ?? true,
    }
    recurring.push(r)
    return HttpResponse.json(r, { status: 201 })
  }),
  http.patch(`${API}/cash/recurring/:id`, async ({ request, params }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const r = recurring.find((x) => String(x.id) === params.id)
    if (!r) return problem(404, 'NOT_FOUND', 'Không tìm thấy chi định kỳ')
    Object.assign(r, (await request.json()) as Partial<Rec>)
    return HttpResponse.json(r)
  }),
  http.get(`${API}/reports/cashbook`, ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const u = new URL(request.url)
    const from = u.searchParams.get('from')
    const to = u.searchParams.get('to')
    if (!from || !to) return bad('from', 'Thiếu from/to')
    const only = u.searchParams.get('account') as 'CASH' | 'BANK' | null
    const accounts = (['CASH', 'BANK'] as const).filter((x) => !only || x === only).map((acc) => {
      const all = ledger(acc)
      const opening = BASE[acc] + all.filter((r) => r.at < from).reduce((s, r) => s + signed(r), 0)
      const rows = all.filter((r) => r.at >= from && r.at <= to)
      const total_in = rows.filter((r) => r.direction === 'IN').reduce((s, r) => s + r.amount, 0)
      const total_out = rows.filter((r) => r.direction === 'OUT').reduce((s, r) => s + r.amount, 0)
      return { account: acc, opening, total_in, total_out, closing: opening + total_in - total_out }
    })
    const bySrc = new Map<string, { source: string; total_in: number; total_out: number }>()
    for (const acc of (['CASH', 'BANK'] as const).filter((x) => !only || x === only)) {
      for (const r of ledger(acc).filter((x) => x.at >= from && x.at <= to)) {
        const t = bySrc.get(r.source) ?? { source: r.source, total_in: 0, total_out: 0 }
        if (r.direction === 'IN') t.total_in += r.amount
        else t.total_out += r.amount
        bySrc.set(r.source, t)
      }
    }
    return HttpResponse.json({ from, to, accounts, by_source: [...bySrc.values()] })
  }),
  http.get(`${API}/reports/net-profit`, ({ request }) => {
    const a = requireAuth(request, OWNER)
    if (a.error) return a.error
    const gross = [6_400_000, 7_900_000, 8_150_000]
    const items = [-2, -1, 0].map((off, i) => {
      const m = monthStart(off)
      const inMonth = entries.filter((e) => e.status === 'POSTED' && e.entry_date.startsWith(m.slice(0, 7)) && cats.find((c) => c.id === e.category_id)?.is_opex)
      const opex = inMonth.filter((e) => e.direction === 'OUT').reduce((s, e) => s + e.amount, 0) + (off === 0 ? 0 : 4_200_000)
      const other = inMonth.filter((e) => e.direction === 'IN').reduce((s, e) => s + e.amount, 0)
      return { month: m, gross_profit: gross[i], other_income: other, opex, net_profit: gross[i] + other - opex }
    })
    return HttpResponse.json({ items })
  }),
]
