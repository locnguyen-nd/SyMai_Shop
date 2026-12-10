import { http, HttpResponse, delay } from 'msw'
import type { AnnounceInput, Campaign, CampaignInput, NumberRow, PrizeInput, PrizeLookupItem, SpinResult } from '../campaigns'
import type { components } from '../schema'
import {
  CONDITION_FIELDS, activationErrors, campaigns, expectedCostPerSpin, findCampaign, idempotent, isPublic, maskName, maskPhone, newCampaign, nextPid,
  normPhone, numberText, numbers, prizeFromInput, scriptedSpin, spins, spunPhones, stripUndef, toPublic,
} from './campaigns-data'
import { API, problem, requireAuth } from './util'

type S = components['schemas']
// Mã lỗi chương trình A/B chưa có trong enum ProblemCode của schema.d.ts → ép kiểu.
const prob = (status: number, code: string, title: string, extra: Partial<S['Problem']> = {}) => problem(status, code as S['Problem']['code'], title, extra)
const phoneErr = () => prob(422, 'VALIDATION_ERROR', 'Số điện thoại không hợp lệ', { errors: [{ field: 'phone', message: 'Nhập số điện thoại 10 số' }] })
const idOf = (p: unknown) => Number(p)
const notFound = () => prob(404, 'NOT_FOUND', 'Không tìm thấy chương trình')

function clone<T>(x: T): T {
  return JSON.parse(JSON.stringify(x)) as T
}
const withoutPrizes = (c: Campaign): Campaign => {
  const { prizes: _p, ...rest } = clone(c)
  return rest as Campaign
}

function validateInput(b: CampaignInput, creating: boolean) {
  const errors: { field: string; message: string }[] = []
  if (creating && !b.kind) errors.push({ field: 'kind', message: 'Chọn loại chương trình' })
  if ((creating || b.name !== undefined) && !b.name?.trim()) errors.push({ field: 'name', message: 'Nhập tên chương trình' })
  if (creating && (!b.starts_at || !b.ends_at)) errors.push({ field: 'starts_at', message: 'Nhập thời gian bắt đầu và kết thúc' })
  if (b.starts_at && b.ends_at && Date.parse(b.ends_at) <= Date.parse(b.starts_at)) errors.push({ field: 'ends_at', message: 'Kết thúc phải sau bắt đầu' })
  if (b.number_min != null && b.number_max != null && b.number_max - b.number_min + 1 > 1_000_000) errors.push({ field: 'number_max', message: 'Dải số tối đa 1.000.000' })
  return errors
}

function pickWeighted(c: Campaign) {
  const ps = (c.prizes ?? []).filter((p) => p.weight > 0 && (p.stock == null || p.used < p.stock))
  const total = ps.reduce((s, p) => s + p.weight, 0)
  let r = Math.random() * total
  for (const p of ps) if ((r -= p.weight) < 0) return p
  return ps[0] ?? (c.prizes ?? []).find((p) => p.kind === 'NONE')!
}

const code8 = () => Array.from({ length: 8 }, () => 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'[Math.floor(Math.random() * 32)]).join('')

const fmtDate = (iso: string) => new Date(iso).toLocaleString('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh' })

export const campaignsHandlers = [
  // ================================================================ storefront
  http.get(`${API}/store/campaigns/active`, async () => {
    await delay(80)
    return HttpResponse.json({ items: campaigns.filter(isPublic).map(toPublic) })
  }),

  http.post(`${API}/store/campaigns/:id/take-number`, async ({ request, params }) => {
    await delay(300)
    const c = findCampaign(idOf(params.id))
    if (!c || c.kind !== 'NUMBER') return notFound()
    const b = (await request.json()) as { full_name?: string; phone?: string; consent?: boolean }
    const errors: { field: string; message: string }[] = []
    const phone = normPhone(b.phone ?? '')
    if (!b.full_name?.trim()) errors.push({ field: 'full_name', message: 'Nhập họ tên' })
    if (!phone) errors.push({ field: 'phone', message: 'Nhập số điện thoại 10 số' })
    if (b.consent !== true) errors.push({ field: 'consent', message: 'Cần đồng ý thể lệ' })
    if (errors.length) return prob(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })
    const list = (numbers[c.id] ??= [])
    const old = list.find((n) => n.phone === phone)
    const max = c.number_max ?? 9999
    if (old) return HttpResponse.json({ number: old.number, number_text: old.number_text, announce_at: c.announce_at, already: true, message: 'Bạn đã lấy số rồi. Đây là số của bạn, hãy chụp màn hình lại.' })
    if (c.status !== 'ACTIVE') return prob(409, 'CAMPAIGN_NOT_ACTIVE', 'Chương trình hiện không mở')
    if (phone!.endsWith('9999')) return prob(409, 'NUMBERS_EXHAUSTED', 'Đã hết số')
    if (phone!.endsWith('8888')) return prob(429, 'RATE_LIMITED', 'Bạn thao tác quá nhanh, thử lại sau ít phút')
    const used = new Set(list.map((n) => n.number))
    let n = 0
    do n = (c.number_min ?? 1) + Math.floor(Math.random() * (max - (c.number_min ?? 1) + 1))
    while (used.has(n))
    const row: NumberRow = {
      id: list.length + 1, number: n, number_text: numberText(n, max), full_name: b.full_name!.trim(), phone: phone!, created_at: new Date().toISOString(),
      prize_id: null, prize_name: null, prize_rank: null, state: null, announced_at: null, fulfilled_at: null,
    }
    list.push(row)
    return HttpResponse.json({ number: n, number_text: row.number_text, announce_at: c.announce_at, already: false, message: 'Đã cấp số cho bạn. Hãy chụp màn hình lại số này.' })
  }),

  http.get(`${API}/store/campaigns/:id/my-prize`, async ({ request, params }) => {
    await delay(120)
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    const phone = normPhone(new URL(request.url).searchParams.get('phone') ?? '')
    if (!phone) return phoneErr()
    if (c.kind === 'WHEEL') {
      const items = (spins[c.id] ?? []).filter((s) => s.phone === phone).map((s) => ({
        id: s.id, result: s.prize_kind === 'NONE' ? 'LOSE' : 'WIN', prize: { id: s.prize_id, kind: s.prize_kind, name: s.prize_name, image_url: null }, state: s.state,
        voucher_code: s.voucher_code, voucher_valid_until: s.voucher_code ? s.pickup_expires_at ?? new Date(Date.now() + 14 * 86_400_000).toISOString() : null,
        points: s.points_granted, pickup_code: s.pickup_code, pickup_expires_at: s.pickup_expires_at, created_at: s.created_at,
      }))
      return HttpResponse.json({ kind: 'WHEEL', spins: items })
    }
    const row = (numbers[c.id] ?? []).find((n) => n.phone === phone)
    const prize = row?.prize_id ? (c.prizes ?? []).find((p) => p.id === row.prize_id) : undefined
    return HttpResponse.json({
      number: row?.number ?? null, number_text: row?.number_text ?? null,
      prize: prize && row?.state !== 'VOID' ? { id: prize.id, kind: prize.kind, name: prize.name, rank: prize.rank, image_url: null } : null,
      state: prize && row?.state !== 'VOID' ? row?.state ?? null : null, announced: !!c.announced_at, announce_at: c.announce_at,
    })
  }),

  http.get(`${API}/store/campaigns/:id/winners`, async ({ params }) => {
    await delay(80)
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    const winners = (numbers[c.id] ?? [])
      .filter((n) => n.prize_id && n.state && n.state !== 'VOID')
      .sort((a, b) => (a.prize_rank ?? 99) - (b.prize_rank ?? 99))
      .map((n) => ({ rank: n.prize_rank, prize_name: n.prize_name ?? '', number_text: n.number_text, phone_masked: maskPhone(n.phone), full_name_masked: maskName(n.full_name) }))
    return HttpResponse.json({ announced: !!c.announced_at, winners })
  }),

  http.post(`${API}/store/campaigns/:id/check`, async ({ request, params }) => {
    await delay(300)
    const c = findCampaign(idOf(params.id))
    if (!c || c.kind !== 'WHEEL') return notFound()
    const phone = normPhone(((await request.json()) as { phone?: string }).phone ?? '')
    if (!phone) return phoneErr()
    if (phone.endsWith('8888')) return prob(429, 'RATE_LIMITED', 'Bạn thao tác quá nhanh, thử lại sau ít phút')
    const has = c.status === 'ACTIVE' && !phone.endsWith('0000') && !spunPhones.has(phone)
    return HttpResponse.json(
      has
        ? { spins_available: 1, window_ends_at: new Date(Date.now() + 20 * 3600_000).toISOString(), message: 'Bạn có 1 lượt quay. Chúc may mắn!' }
        : { spins_available: 0, window_ends_at: null, message: 'Hiện chưa có lượt quay phù hợp cho số điện thoại này.' },
    )
  }),

  http.post(`${API}/store/campaigns/:id/spin`, async ({ request, params }) => {
    await delay(250)
    const key = request.headers.get('Idempotency-Key')
    if (!key) return prob(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const cached = idempotent.get(key)
    if (cached) return HttpResponse.json(cached, { headers: { 'Idempotent-Replayed': 'true' } })
    const c = findCampaign(idOf(params.id))
    if (!c || c.kind !== 'WHEEL') return notFound()
    if (c.status !== 'ACTIVE') return prob(409, 'CAMPAIGN_NOT_ACTIVE', 'Chương trình hiện không mở')
    const phone = normPhone(((await request.json()) as { phone?: string }).phone ?? '')
    if (!phone) return phoneErr()
    if (phone.endsWith('0000') || spunPhones.has(phone)) return prob(409, 'NO_SPIN_AVAILABLE', 'Chưa có lượt quay phù hợp')
    const prizes = [...(c.prizes ?? [])].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id)
    const p = scriptedSpin(phone, prizes) ?? pickWeighted(c)
    spunPhones.add(phone)
    p.used += 1
    const win = p.kind !== 'NONE'
    const out: SpinResult = {
      result: win ? 'WIN' : 'LOSE', prize: { id: p.id, kind: p.kind, name: p.name, image_url: p.image_url ?? null }, wheel_index: prizes.findIndex((x) => x.id === p.id),
      message: win ? c.win_message || `Chúc mừng bạn trúng ${p.name}!` : c.lose_message || 'Chúc bạn may mắn lần sau!',
    }
    const now = new Date()
    const row = { id: (spins[c.id]?.length ?? 0) + 1, phone, order_id: 1000 + (spins[c.id]?.length ?? 0), order_code: 'SM2612080099', spin_no: 1, prize_id: p.id, prize_kind: p.kind, prize_name: p.name, value_vnd: p.value_vnd, state: win ? 'WON' : 'FULFILLED', voucher_code: null as string | null, points_granted: null as number | null, pickup_code: null as string | null, pickup_expires_at: null as string | null, fulfilled_at: null, created_at: now.toISOString() }
    if (p.kind === 'VOUCHER') {
      out.voucher_code = code8()
      out.voucher_valid_until = new Date(now.getTime() + (p.voucher_valid_days ?? 14) * 86_400_000).toISOString()
      row.voucher_code = out.voucher_code
    } else if (p.kind === 'POINTS') {
      out.points = p.points ?? 0
      row.points_granted = out.points
    } else if (p.kind === 'PHYSICAL') {
      out.pickup_code = code8()
      out.pickup_expires_at = new Date(now.getTime() + c.pickup_days * 86_400_000).toISOString()
      row.pickup_code = out.pickup_code
      row.pickup_expires_at = out.pickup_expires_at
      row.state = 'PENDING_PICKUP'
    }
    ;(spins[c.id] ??= []).unshift(row)
    c.spent_budget += p.value_vnd
    idempotent.set(key, out)
    return HttpResponse.json(out)
  }),

  // ================================================================ admin
  http.get(`${API}/admin/campaigns`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const u = new URL(request.url)
    const kind = u.searchParams.get('kind')
    const status = u.searchParams.get('status')
    const items = campaigns.filter((c) => (!kind || c.kind === kind) && (!status || c.status === status)).map(withoutPrizes).sort((x, y) => y.id - x.id)
    return HttpResponse.json({ items })
  }),
  http.post(`${API}/admin/campaigns`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(150)
    const b = (await request.json()) as CampaignInput
    const errors = validateInput(b, true)
    if (errors.length) return prob(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })
    if (b.slug && campaigns.some((c) => c.slug === b.slug)) return prob(409, 'CONFLICT', 'Slug đã tồn tại')
    const c = newCampaign(b)
    campaigns.push(c)
    return HttpResponse.json(clone(c), { status: 201 })
  }),
  http.get(`${API}/admin/campaigns/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const c = findCampaign(idOf(params.id))
    return c ? HttpResponse.json(clone(c)) : notFound()
  }),
  http.patch(`${API}/admin/campaigns/:id`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(150)
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    const b = (await request.json()) as CampaignInput
    if (c.status === 'ENDED') return prob(409, 'CONFLICT', 'Chương trình đã kết thúc, không sửa được')
    if (c.status === 'ACTIVE' && CONDITION_FIELDS.some((k) => b[k] !== undefined && JSON.stringify(b[k]) !== JSON.stringify((c as unknown as Record<string, unknown>)[k])))
      return prob(409, 'CONFLICT', 'Chương trình đang chạy: chỉ sửa tên, mô tả, banner, số văn bản, lời nhắn và ngày công bố')
    const errors = validateInput({ ...c, ...stripUndef(b) } as CampaignInput, false)
    if (errors.length) return prob(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })
    const patch = stripUndef(b) as Record<string, unknown>
    for (const k of ['intro', 'legal_ref', 'win_message', 'lose_message', 'banner_key', 'announce_at']) if (patch[k] === '') patch[k] = null
    Object.assign(c, patch)
    return HttpResponse.json(clone(c))
  }),
  http.post(`${API}/admin/campaigns/:id/activate`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(150)
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    if (c.status !== 'DRAFT' && c.status !== 'PAUSED') return prob(409, 'CONFLICT', 'Chỉ kích hoạt được chương trình Nháp hoặc Tạm dừng')
    const errors = activationErrors(c)
    if (errors.length) return prob(422, 'CAMPAIGN_INVALID', 'Chương trình chưa đủ điều kiện kích hoạt', { errors })
    const body = (await request.json().catch(() => ({}))) as { expected_spins?: number }
    c.status = 'ACTIVE'
    const out = clone(c)
    if (c.kind === 'WHEEL' && body.expected_spins && expectedCostPerSpin(c.prizes ?? []) * body.expected_spins > c.total_budget)
      out.warnings = [`Chi phí kỳ vọng ${(expectedCostPerSpin(c.prizes ?? []) * body.expected_spins).toLocaleString('vi-VN')}đ vượt ngân sách`]
    return HttpResponse.json(out)
  }),
  http.post(`${API}/admin/campaigns/:id/pause`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    if (c.status !== 'ACTIVE') return prob(409, 'CONFLICT', 'Chỉ tạm dừng được chương trình đang chạy')
    c.status = 'PAUSED'
    return HttpResponse.json(clone(c))
  }),
  http.post(`${API}/admin/campaigns/:id/end`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    if (c.status !== 'ACTIVE' && c.status !== 'PAUSED') return prob(409, 'CONFLICT', 'Chỉ kết thúc được chương trình đang chạy hoặc tạm dừng')
    c.status = 'ENDED'
    return HttpResponse.json(clone(c))
  }),
  http.put(`${API}/admin/campaigns/:id/prizes`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(150)
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    if (c.status === 'ACTIVE' || c.status === 'ENDED') return prob(409, 'CONFLICT', 'Chỉ sửa giải khi chương trình Nháp hoặc Tạm dừng')
    const { prizes: list } = (await request.json()) as { prizes: PrizeInput[] }
    const errors: { field: string; message: string }[] = []
    list.forEach((p, i) => {
      if (!p.name?.trim()) errors.push({ field: `prizes[${i}].name`, message: 'Nhập tên giải' })
      if (c.kind === 'NUMBER' && (!p.rank || (p.winners ?? 0) < 1)) errors.push({ field: `prizes[${i}].rank`, message: 'Giải cần hạng và số người trúng ≥ 1' })
    })
    if (c.kind === 'NUMBER' && new Set(list.map((p) => p.rank)).size !== list.length) errors.push({ field: 'prizes', message: 'Hạng giải không được trùng' })
    if (errors.length) return prob(422, 'VALIDATION_ERROR', 'Dữ liệu không hợp lệ', { errors })
    const olds = c.prizes ?? []
    const keep = new Set(list.map((p) => p.id).filter(Boolean))
    if (olds.some((o) => !keep.has(o.id) && o.used > 0)) return prob(409, 'PRIZE_IN_USE', 'Giải đã có người trúng, không xóa được')
    c.prizes = list.map((p, i) => prizeFromInput(p, p.id ?? nextPid(), i, olds.find((o) => o.id === p.id)))
    return HttpResponse.json(clone(c))
  }),
  http.get(`${API}/admin/campaigns/:id/stats`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    if (c.kind === 'NUMBER') {
      const rows = numbers[c.id] ?? []
      const total = (c.number_max ?? 0) - (c.number_min ?? 0) + 1
      const count = (s: string) => rows.filter((r) => r.state === s).length
      return HttpResponse.json({
        numbers_issued: rows.length, numbers_total: total, numbers_remaining: total - rows.length, winners_announced: rows.filter((r) => r.prize_id).length,
        pending_pickup: count('PENDING_PICKUP'), fulfilled: count('FULFILLED'), expired: count('EXPIRED'), voided: count('VOID'), suspicious_ips: 0, prizes: clone(c.prizes ?? []),
      })
    }
    const rows = spins[c.id] ?? []
    const wins = rows.filter((r) => r.prize_kind !== 'NONE').length
    return HttpResponse.json({
      spins: rows.length, wins, distinct_phones: new Set(rows.map((r) => r.phone)).size, win_rate: rows.length ? wins / rows.length : 0,
      expected_cost_per_spin: expectedCostPerSpin(c.prizes ?? []), spent_budget: c.spent_budget, total_budget: c.total_budget, prizes: clone(c.prizes ?? []),
    })
  }),
  http.get(`${API}/admin/campaigns/:id/numbers`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    const u = new URL(request.url)
    const q = (u.searchParams.get('search') ?? '').trim().toLowerCase()
    const limit = Math.min(Number(u.searchParams.get('limit') ?? 50), 200)
    const cur = Number(u.searchParams.get('cursor') ?? 0)
    const digits = q.replace(/\D/g, '')
    const rows = (numbers[c.id] ?? []).filter(
      (n) => !q || n.full_name.toLowerCase().includes(q) || (digits && (String(n.number) === String(Number(digits)) || n.phone.endsWith(digits) || n.phone === (normPhone(q) ?? ''))),
    )
    const slice = rows.filter((n) => n.id > cur).slice(0, limit)
    return HttpResponse.json({ items: slice, next_cursor: slice.length === limit && rows.some((n) => n.id > slice[slice.length - 1].id) ? String(slice[slice.length - 1].id) : null })
  }),
  http.get(`${API}/admin/campaigns/:id/numbers.csv`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    const esc = (v: string) => (/^[=+\-@]/.test(v) ? `'${v}` : v).replace(/"/g, '""')
    const lines = ['number,full_name,phone,created_at,prize,state', ...(numbers[c.id] ?? []).map((n) => [n.number_text, n.full_name, n.phone, fmtDate(n.created_at), n.prize_name ?? '', n.state ?? ''].map((v) => `"${esc(String(v))}"`).join(','))]
    return new HttpResponse('﻿' + lines.join('\n'), { headers: { 'Content-Type': 'text/csv; charset=utf-8' } })
  }),
  http.post(`${API}/admin/campaigns/:id/announce`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    await delay(200)
    const c = findCampaign(idOf(params.id))
    if (!c || c.kind !== 'NUMBER') return notFound()
    const b = (await request.json()) as AnnounceInput
    const p = (c.prizes ?? []).find((x) => x.id === b.prize_id)
    if (!p) return prob(422, 'VALIDATION_ERROR', 'Giải không tồn tại')
    if (p.used >= p.winners) return prob(409, 'ALREADY_ANNOUNCED', 'Giải này đã được công bố')
    const rows = numbers[c.id] ?? []
    const need = p.winners
    let chosen: NumberRow[]
    if (b.numbers?.length) {
      if (b.numbers.length !== need) return prob(422, 'VALIDATION_ERROR', `Cần đúng ${need} số cho giải này`)
      chosen = []
      for (const n of b.numbers) {
        const r = rows.find((x) => x.number === n)
        if (!r) return prob(422, 'NUMBER_NOT_ISSUED', `Số ${n} chưa được cấp`)
        if (r.prize_id) return prob(409, 'ALREADY_ANNOUNCED', `Số ${r.number_text} đã trúng giải khác`)
        chosen.push(r)
      }
    } else {
      const pool = rows.filter((r) => !r.prize_id)
      if (pool.length < need) return prob(409, 'NUMBERS_EXHAUSTED', 'Không đủ số đã cấp để quay')
      chosen = [...pool].sort(() => Math.random() - 0.5).slice(0, need)
    }
    const now = new Date().toISOString()
    for (const r of chosen) Object.assign(r, { prize_id: p.id, prize_name: p.name, prize_rank: p.rank, state: 'PENDING_PICKUP', announced_at: now })
    p.used += chosen.length
    const done = (c.prizes ?? []).every((x) => x.used >= x.winners)
    if (done) c.announced_at = now
    return HttpResponse.json({
      prize_id: p.id, prize_name: p.name, rank: p.rank, campaign_announced: done,
      winners: chosen.map((r) => ({ id: r.id, number: r.number, number_text: r.number_text, phone_masked: maskPhone(r.phone), full_name_masked: maskName(r.full_name) })),
    })
  }),
  http.get(`${API}/admin/campaigns/:id/spins`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const c = findCampaign(idOf(params.id))
    if (!c) return notFound()
    const u = new URL(request.url)
    const phone = normPhone(u.searchParams.get('phone') ?? '')
    const state = u.searchParams.get('state')
    const rows = (spins[c.id] ?? []).filter((s) => (!u.searchParams.get('phone') || s.phone === phone) && (!state || s.state === state))
    return HttpResponse.json({ items: rows.slice(0, Number(u.searchParams.get('limit') ?? 50)), next_cursor: null })
  }),

  http.post(`${API}/admin/prizes/lookup`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    await delay(150)
    const b = (await request.json()) as { number?: number; phone?: string; code?: string; campaign_id?: number }
    if (!b.code && !b.phone) return prob(422, 'VALIDATION_ERROR', 'Nhập mã nhận quà hoặc số điện thoại')
    const phone = b.phone ? normPhone(b.phone) : null
    if (b.phone && !phone) return phoneErr()
    const items: PrizeLookupItem[] = []
    for (const c of campaigns) {
      if (b.campaign_id && c.id !== b.campaign_id) continue
      for (const n of numbers[c.id] ?? []) {
        if (!n.prize_id || (b.code) || (phone && n.phone !== phone) || (b.number != null && n.number !== b.number)) continue
        items.push({ kind: 'number', id: n.id, campaign_id: c.id, campaign_name: c.name, number: n.number, number_text: n.number_text, full_name: n.full_name, phone: n.phone, phone_masked: maskPhone(n.phone), prize_name: n.prize_name, prize_kind: 'PHYSICAL', pickup_code: null, state: n.state })
      }
      for (const s of spins[c.id] ?? []) {
        if (s.prize_kind === 'NONE' || (b.code && s.pickup_code !== b.code.trim().toUpperCase()) || (phone && s.phone !== phone) || b.number != null) continue
        if (!b.code && s.prize_kind !== 'PHYSICAL') continue
        items.push({ kind: 'spin', id: s.id, campaign_id: c.id, campaign_name: c.name, number: null, number_text: null, full_name: null, phone: s.phone, phone_masked: maskPhone(s.phone), prize_name: s.prize_name, prize_kind: s.prize_kind, pickup_code: s.pickup_code, state: s.state })
      }
    }
    if (!items.length) return prob(404, 'NOT_FOUND', 'Không tìm thấy quà phù hợp')
    return HttpResponse.json({ items })
  }),
  http.post(`${API}/admin/prizes/:kind/:id/fulfill`, ({ request, params }) => mutatePrize(request, params, 'FULFILLED')),
  http.post(`${API}/admin/prizes/:kind/:id/void`, ({ request, params }) => mutatePrize(request, params, 'VOID')),
]

function mutatePrize(request: Request, params: Record<string, unknown>, to: 'FULFILLED' | 'VOID') {
  const a = requireAuth(request, ['OWNER', 'STAFF'])
  if (a.error) return a.error
  const kind = String(params.kind)
  const id = idOf(params.id)
  const now = new Date().toISOString()
  if (kind === 'number') {
    for (const c of campaigns) {
      const row = (numbers[c.id] ?? []).find((n) => n.id === id)
      if (!row) continue
      if (row.state === 'FULFILLED') return prob(409, 'CONFLICT', 'Giải này đã được trao')
      if (to === 'FULFILLED' && row.state === 'EXPIRED') return prob(409, 'PRIZE_EXPIRED', 'Giải đã quá hạn nhận')
      row.state = to
      if (to === 'FULFILLED') row.fulfilled_at = now
      return HttpResponse.json({ kind, id, state: to })
    }
  } else {
    for (const c of campaigns) {
      const row = (spins[c.id] ?? []).find((s) => s.id === id)
      if (!row) continue
      if (row.state === 'FULFILLED') return prob(409, 'CONFLICT', 'Giải này đã được trao')
      if (to === 'FULFILLED' && row.pickup_expires_at && Date.parse(row.pickup_expires_at) < Date.now()) return prob(409, 'PRIZE_EXPIRED', 'Giải đã quá hạn nhận')
      row.state = to
      if (to === 'FULFILLED') row.fulfilled_at = now
      return HttpResponse.json({ kind, id, state: to })
    }
  }
  return prob(404, 'NOT_FOUND', 'Không tìm thấy giải')
}
