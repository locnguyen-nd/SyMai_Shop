import { http, HttpResponse, delay } from 'msw'
import type { components } from '../schema'
import { campaigns } from './campaigns-data'
import { API, requireAuth } from './util'

type S = components['schemas']
type Row = S['HubRow']
type Kind = Row['kind']
type Status = Row['status']

const KINDS: Kind[] = ['wheel', 'gift', 'promo', 'flash', 'voucher']
const STATUSES: Status[] = ['running', 'upcoming', 'ended', 'paused', 'draft']
const DAY = 86_400_000
const at = (days: number) => new Date(Date.now() + days * DAY).toISOString()
const pct = (v: number, t: number | null) => (t && t > 0 ? Math.min(100, Math.floor((v * 100) / t)) : null)

function wheelStatus(c: (typeof campaigns)[number]): Status {
  if (c.status === 'DRAFT') return 'draft'
  if (c.status === 'PAUSED') return 'paused'
  if (c.status === 'ENDED' || Date.parse(c.ends_at) <= Date.now()) return 'ended'
  return Date.parse(c.starts_at) > Date.now() ? 'upcoming' : 'running'
}

/** Dữ liệu mẫu cho 4 loại còn lại (loại vòng quay lấy từ mock campaigns). */
const fixed: Row[] = [
  { kind: 'gift', id: 1, name: 'Mua 2 lon sữa tặng khăn ướt', status: 'running', starts_at: at(-5), ends_at: at(25), headline_metric: { label: 'gifts', value: 12, total: 50 }, progress_pct: 24 },
  { kind: 'promo', id: 1, name: 'Giảm giá bỉm Bobby tháng 12', status: 'running', starts_at: at(-3), ends_at: at(2), headline_metric: { label: 'items', value: 4, total: null }, progress_pct: null },
  { kind: 'flash', id: 1, name: 'Flash sale 20h', status: 'upcoming', starts_at: at(1), ends_at: at(2), headline_metric: { label: 'slots', value: 0, total: 30 }, progress_pct: 0 },
  { kind: 'voucher', id: 1, name: 'MOI50 · Khách mới giảm 50k', status: 'running', starts_at: at(-10), ends_at: at(20), headline_metric: { label: 'uses', value: 25, total: 100 }, progress_pct: 25 },
  { kind: 'voucher', id: 2, name: 'HE2025 · Hè 2025', status: 'ended', starts_at: at(-120), ends_at: at(-60), headline_metric: { label: 'uses', value: 80, total: 100 }, progress_pct: 80 },
]

function allRows(): Row[] {
  const wheels: Row[] = campaigns.map((c) => {
    const isWheel = c.kind === 'WHEEL'
    const value = isWheel ? c.spent_budget : 0
    const total = isWheel ? c.total_budget || null : c.number_min != null && c.number_max != null ? c.number_max - c.number_min + 1 : null
    return {
      kind: 'wheel', id: c.id, name: c.name, status: wheelStatus(c), starts_at: c.starts_at, ends_at: c.ends_at,
      headline_metric: { label: isWheel ? 'budget' : 'numbers', value, total }, progress_pct: pct(value, total),
    }
  })
  const rank: Record<Status, number> = { running: 0, upcoming: 1, paused: 2, draft: 3, ended: 4 }
  return [...wheels, ...fixed].sort((a, b) => rank[a.status] - rank[b.status] || (a.status === 'ended' ? Date.parse(b.ends_at) - Date.parse(a.ends_at) : Date.parse(a.ends_at) - Date.parse(b.ends_at)))
}

export const hubHandlers = [
  // Đặt TRƯỚC campaignsHandlers: /admin/campaigns/:id sẽ nuốt "overview"/"unified".
  http.get(`${API}/admin/campaigns/overview`, async ({ request }) => {
    const auth = requireAuth(request, ['OWNER', 'STAFF'])
    if ('error' in auth) return auth.error
    await delay(60)
    const rows = allRows()
    const counts = Object.fromEntries(STATUSES.map((s) => [s, 0])) as Record<string, number>
    const byKind = Object.fromEntries(KINDS.map((k) => [k, Object.fromEntries(STATUSES.map((s) => [s, 0]))])) as Record<string, Record<string, number>>
    for (const r of rows) {
      counts[r.status]++
      byKind[r.kind][r.status]++
    }
    const ending = rows.filter((r) => r.status === 'running' && Date.parse(r.ends_at) - Date.now() <= 3 * DAY)
    const budgetRemaining = campaigns.filter((c) => c.kind === 'WHEEL' && wheelStatus(c) === 'running').reduce((s, c) => s + Math.max(0, c.total_budget - c.spent_budget), 0)
    const body: S['HubOverview'] = {
      counts, by_kind: byKind,
      kpis: { participations: 137, revenue_30d: 18_450_000, budget_remaining: budgetRemaining, expiring_soon: ending.length },
      ending_soon: ending.slice(0, 5).map((r) => ({ kind: r.kind, id: r.id, name: r.name, ends_at: r.ends_at })),
    }
    return HttpResponse.json(body)
  }),
  http.get(`${API}/admin/campaigns/unified`, async ({ request }) => {
    const auth = requireAuth(request, ['OWNER', 'STAFF'])
    if ('error' in auth) return auth.error
    await delay(60)
    const u = new URL(request.url).searchParams
    const status = u.get('status'), kind = u.get('kind'), q = (u.get('q') ?? '').toLowerCase()
    const limit = Number(u.get('limit') ?? 50) || 50
    const offset = u.get('cursor') ? Number(atob(u.get('cursor')!)) || 0 : 0
    const rows = allRows().filter((r) => (!status || r.status === status) && (!kind || r.kind === kind) && (!q || r.name.toLowerCase().includes(q)))
    const items = rows.slice(offset, offset + limit)
    const more = offset + limit < rows.length
    return HttpResponse.json({ items, next_cursor: more ? btoa(String(offset + limit)) : null })
  }),
]
