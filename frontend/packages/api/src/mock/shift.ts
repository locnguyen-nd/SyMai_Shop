import { http, HttpResponse } from 'msw'
import { API, problem, requireAuth } from './util'

/** Ca làm việc (B-19): mỗi user một ca mở; chốt ca tính chênh lệch với số dự kiến. */
interface MockShift {
  id: number; user_id: number; opening_cash: number; closing_cash: number | null; expected_cash: number
  variance: number | null; variance_reason: string | null; opened_at: string; closed_at: string | null; note: string | null
}
const shifts: MockShift[] = []
let seq = 1

export const shiftHandlers = [
  http.post(`${API}/pos/shifts/open`, async ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    if (shifts.some((s) => s.user_id === a.user.id && !s.closed_at)) return problem(409, 'SHIFT_ALREADY_OPEN' as never, 'Đã có ca đang mở')
    const b = (await request.json()) as { opening_cash?: number; note?: string }
    const s: MockShift = { id: seq++, user_id: a.user.id!, opening_cash: b.opening_cash ?? 0, closing_cash: null, expected_cash: b.opening_cash ?? 0, variance: null, variance_reason: null, opened_at: new Date().toISOString(), closed_at: null, note: b.note ?? null }
    shifts.unshift(s)
    return HttpResponse.json(s, { status: 201 })
  }),
  http.get(`${API}/pos/shifts/current`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const s = shifts.find((x) => x.user_id === a.user.id && !x.closed_at)
    return s ? HttpResponse.json(s) : problem(404, 'NOT_FOUND', 'Chưa mở ca')
  }),
  http.get(`${API}/pos/shifts`, ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    return HttpResponse.json(shifts.filter((s) => a.user.role === 'OWNER' || s.user_id === a.user.id))
  }),
  http.post(`${API}/pos/shifts/:id/close`, async ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const s = shifts.find((x) => x.id === Number(params.id))
    if (!s) return problem(404, 'NOT_FOUND', 'Không thấy ca')
    if (s.closed_at) return problem(409, 'SHIFT_CLOSED' as never, 'Ca đã đóng')
    const b = (await request.json()) as { closing_cash: number; variance_reason?: string }
    s.closing_cash = b.closing_cash
    s.variance = b.closing_cash - s.expected_cash
    s.variance_reason = b.variance_reason ?? null
    s.closed_at = new Date().toISOString()
    return HttpResponse.json({ ...s, diff: s.variance })
  }),
]
