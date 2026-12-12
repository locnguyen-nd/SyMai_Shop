import { http, HttpResponse, delay } from 'msw'
import type { components } from '../schema'
import { API, problem, requireAuth } from './util'

type S = components['schemas']
type Inv = NonNullable<S['Einvoice']> & { _issueAt?: number; _by?: string }

/** Mock hóa đơn điện tử (TASK-F-31/F-32): đơn mới → PENDING, ~1,5s sau thành ISSUED. */
const ago = (h: number) => new Date(Date.now() - h * 3600_000).toISOString()
let seq = 100
let noSeq = 12
const list: Inv[] = [
  { id: 1, order_id: 9001, order_code: 'SM2612100001', kind: 'ISSUE', status: 'ISSUED', reference_code: 'SM2612100001', invoice_no: '10', series: 'C26TYY', lookup_url: 'https://tracuu.example/abc10', pdf_available: true, total_amount: 480000, buyer: { name: 'Bán cho người tiêu dùng' }, last_error: null, last_error_code: null, issued_at: ago(5), created_at: ago(5) },
  { id: 2, order_id: 9002, order_code: 'SM2612100002', kind: 'ISSUE', status: 'ISSUED', reference_code: 'SM2612100002', invoice_no: '11', series: 'C26TYY', lookup_url: 'https://tracuu.example/abc11', pdf_available: true, total_amount: 1250000, buyer: { name: 'Công ty TNHH An Phát', tax_code: '0312345678', address: 'Q.1, TP.HCM' }, last_error: null, last_error_code: null, issued_at: ago(3), created_at: ago(3) },
  { id: 3, order_id: 9003, order_code: 'SM2612100003', kind: 'ISSUE', status: 'NEEDS_ACTION', reference_code: 'SM2612100003', invoice_no: null, series: null, lookup_url: null, pdf_available: false, total_amount: 320000, buyer: { name: 'Cty Bình Minh', tax_code: '0100109106' }, last_error: 'Mã số thuế người mua không hợp lệ', last_error_code: 'INVALID_BUYER_TAX_CODE', issued_at: null, created_at: ago(2) },
  { id: 4, order_id: 9004, order_code: 'SM2612100004', kind: 'ISSUE', status: 'FAILED', reference_code: 'SM2612100004', invoice_no: null, series: null, lookup_url: null, pdf_available: false, total_amount: 95000, buyer: { name: 'Bán cho người tiêu dùng' }, last_error: 'Nhà cung cấp tạm thời không phản hồi', last_error_code: 'PROVIDER_UNAVAILABLE', issued_at: null, created_at: ago(1) },
]
const view = (i: Inv): S['Einvoice'] => {
  if (i.status === 'PENDING' && i._issueAt && Date.now() >= i._issueAt) {
    i.status = 'ISSUED'
    i.invoice_no = String(noSeq++)
    i.series = 'C27TYY'
    i.lookup_url = `https://tracuu.example/${i.reference_code}`
    i.pdf_available = true
    i.issued_at = new Date().toISOString()
  }
  const { _issueAt, _by, ...rest } = i
  void _issueAt
  void _by
  return rest
}

/** Gọi từ mock POS khi tạo đơn: tạo hóa đơn nếu chế độ bật. */
export function mockOnOrderCreated(order: { id?: number; code?: string; total?: number }, mode: string, req?: { wanted?: boolean; buyer_name?: string; tax_code?: string; address?: string; email?: string }) {
  if (mode === 'OFF' || (mode === 'ON_REQUEST' && !req?.wanted)) return
  list.unshift({
    id: ++seq, order_id: order.id, order_code: order.code, kind: 'ISSUE', status: 'PENDING', reference_code: order.code, invoice_no: null, series: null, lookup_url: null, pdf_available: false,
    total_amount: order.total ?? 0, buyer: { name: req?.buyer_name || 'Bán cho người tiêu dùng', tax_code: req?.tax_code, address: req?.address, email: req?.email },
    last_error: null, last_error_code: null, issued_at: null, created_at: new Date().toISOString(), _issueAt: Date.now() + 1500,
  })
}

export const einvoiceHandlers = [
  http.get(`${API}/orders/:id/einvoice`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const rows = list.filter((i) => i.order_id === Number(params.id))
    if (!rows.length) return problem(404, 'NOT_FOUND', 'Đơn chưa có hóa đơn')
    return HttpResponse.json({ current: view(rows[0]), history: rows.slice(1).map(view) })
  }),
  http.post(`${API}/orders/:id/einvoice`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const b = (await request.json().catch(() => ({}))) as { buyer?: { name?: string; tax_code?: string; address?: string; email?: string } }
    if (b.buyer?.tax_code && !/^(\d{10}|\d{13})$/.test(b.buyer.tax_code)) return problem(422, 'VALIDATION_ERROR', 'MST không hợp lệ', { errors: [{ field: 'buyer.tax_code', message: 'MST gồm 10 hoặc 13 số' }] })
    if (list.some((i) => i.order_id === Number(params.id) && i.status === 'ISSUED')) return problem(409, 'CONFLICT', 'Đơn đã có hóa đơn, dùng Thay thế')
    mockOnOrderCreated({ id: Number(params.id), code: `SM${params.id}`, total: 0 }, 'ALL', { wanted: true, buyer_name: b.buyer?.name, tax_code: b.buyer?.tax_code, address: b.buyer?.address, email: b.buyer?.email })
    return HttpResponse.json(view(list[0]), { status: 202 })
  }),
  http.get(`${API}/einvoices`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(100)
    const u = new URL(request.url)
    const st = u.searchParams.get('status')
    const q = (u.searchParams.get('q') ?? '').trim().toLowerCase()
    let rows = list.map(view)
    if (st) rows = rows.filter((r) => r.status === st)
    if (q) rows = rows.filter((r) => (r.order_code ?? '').toLowerCase().includes(q) || (r.invoice_no ?? '') === q)
    return HttpResponse.json({ items: rows, next_cursor: null })
  }),
  http.post(`${API}/einvoices/:id/retry`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const i = list.find((x) => x.id === Number(params.id))
    if (!i) return problem(404, 'NOT_FOUND', 'Không có hóa đơn')
    if (i.status !== 'FAILED' && i.status !== 'NEEDS_ACTION') return problem(409, 'CONFLICT', 'Chỉ thử lại hóa đơn lỗi')
    i.status = 'PENDING'
    i.last_error = null
    i.last_error_code = null
    i._issueAt = Date.now() + 1500
    return HttpResponse.json(view(i), { status: 202 })
  }),
  http.post(`${API}/einvoices/:id/replace`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as { reason?: string; buyer?: { name?: string; tax_code?: string } }
    if (!b.reason?.trim()) return problem(422, 'VALIDATION_ERROR', 'Cần nhập lý do', { errors: [{ field: 'reason', message: 'Bắt buộc' }] })
    if (b.buyer?.tax_code && !/^(\d{10}|\d{13})$/.test(b.buyer.tax_code)) return problem(422, 'VALIDATION_ERROR', 'MST không hợp lệ', { errors: [{ field: 'buyer.tax_code', message: 'MST gồm 10 hoặc 13 số' }] })
    const i = list.find((x) => x.id === Number(params.id))
    if (!i) return problem(404, 'NOT_FOUND', 'Không có hóa đơn')
    if (i.status !== 'ISSUED') return problem(409, 'CONFLICT', 'Chỉ thay thế hóa đơn đã xuất')
    const n: Inv = { ...i, id: ++seq, kind: 'REPLACE', status: 'PENDING', reference_code: `${i.reference_code}-R1`, invoice_no: null, lookup_url: null, pdf_available: false, buyer: { ...i.buyer, ...b.buyer }, _issueAt: Date.now() + 1500, created_at: new Date().toISOString() }
    i.status = 'CANCELLED'
    list.unshift(n)
    return HttpResponse.json(view(n), { status: 202 })
  }),
  http.post(`${API}/einvoices/test-connection`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json({ ok: true, provider: 'mock', env: 'sandbox', quota_remaining: 300 })
  }),
  http.get(`${API}/reports/einvoice`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const by: Record<string, number> = {}
    for (const i of list) by[i.status!] = (by[i.status!] ?? 0) + 1
    return HttpResponse.json({ by_status: by, issued_by_day: [], mode: 'ON_REQUEST', enabled: true, quota_remaining: 300 })
  }),
]
