import type { Campaign, CampaignChannel, CampaignInput, CampaignKind, CampaignPrize, CampaignStatus, PrizeInput, PrizeKind, PrizeState } from '@symai/api'
import { isoToLocalInput, localInputToIso } from '../admin/ui'

/** Logic thuần của màn hình Chương trình (vòng quay A, quay lấy số B): biểu mẫu, kiểm tra, chi phí kỳ vọng, trạng thái. */

export const KIND_LABEL: Record<CampaignKind, string> = { WHEEL: 'Vòng quay', NUMBER: 'Quay lấy số' }
export const STATUS_LABEL: Record<CampaignStatus, string> = { DRAFT: 'Nháp', ACTIVE: 'Đang chạy', PAUSED: 'Tạm dừng', ENDED: 'Đã kết thúc' }
export const STATUS_TONE = { DRAFT: 'neutral', ACTIVE: 'success', PAUSED: 'warning', ENDED: 'neutral' } as const
export const PRIZE_KIND_LABEL: Record<PrizeKind, string> = { NONE: 'Không trúng', VOUCHER: 'Voucher', POINTS: 'Điểm', PHYSICAL: 'Hiện vật' }
export const STATE_LABEL: Record<PrizeState, string> = { WON: 'Đã trúng', PENDING_PICKUP: 'Chờ nhận', FULFILLED: 'Đã trao', EXPIRED: 'Hết hạn', VOID: 'Đã hủy' }
export const STATE_TONE = { WON: 'brand', PENDING_PICKUP: 'warning', FULFILLED: 'success', EXPIRED: 'danger', VOID: 'neutral' } as const

/** 1 điểm tích lũy = 100đ (docs loyalty). */
export const POINT_VALUE_VND = 100

/** Điều kiện (ngày, dải số, tỉ lệ…) chỉ sửa khi Nháp/Tạm dừng; đang chạy chỉ sửa lời nhắn, tên… */
export const canEditConditions = (s: CampaignStatus) => s === 'DRAFT' || s === 'PAUSED'
export const canEditAnything = (s: CampaignStatus) => s !== 'ENDED'

export function nextActions(s: CampaignStatus): ('activate' | 'pause' | 'end')[] {
  if (s === 'DRAFT') return ['activate']
  if (s === 'ACTIVE') return ['pause', 'end']
  if (s === 'PAUSED') return ['activate', 'end']
  return []
}

export interface PrizeDraft {
  key: string
  id?: number
  kind: PrizeKind
  name: string
  rank: string
  weight: string
  winners: string
  stock: string
  value_vnd: string
  voucher_kind: 'AMOUNT' | 'PERCENT'
  voucher_value: string
  voucher_min_order: string
  voucher_valid_days: string
  points: string
  used: number
}

export interface Draft {
  id?: number
  status?: CampaignStatus
  kind: CampaignKind
  name: string
  intro: string
  rules_text: string
  legal_ref: string
  starts_at: string
  ends_at: string
  // WHEEL
  order_window_hours: string
  channels: CampaignChannel[]
  tiers: { key: string; min_order: string; spins: string }[]
  max_spins_per_phone: string
  max_spins_per_phone_day: string
  total_budget: string
  daily_budget: string
  win_message: string
  lose_message: string
  // NUMBER
  number_min: string
  number_max: string
  announce_at: string
  pickup_days: string
  prizes: PrizeDraft[]
}

let seq = 0
export const newKey = () => `k${++seq}`

export function newPrize(kind: PrizeKind = 'PHYSICAL'): PrizeDraft {
  return { key: newKey(), kind, name: '', rank: '', weight: '', winners: '1', stock: '', value_vnd: '', voucher_kind: 'AMOUNT', voucher_value: '', voucher_min_order: '', voucher_valid_days: '14', points: '', used: 0 }
}

export function emptyDraft(kind: CampaignKind = 'NUMBER'): Draft {
  return {
    kind, name: '', intro: '', rules_text: '', legal_ref: '', starts_at: '', ends_at: '',
    order_window_hours: '24', channels: ['WEB', 'POS'], tiers: [{ key: newKey(), min_order: '0', spins: '1' }], max_spins_per_phone: '1', max_spins_per_phone_day: '',
    total_budget: '', daily_budget: '', win_message: '', lose_message: '', number_min: '1', number_max: '9999', announce_at: '', pickup_days: '30',
    prizes: kind === 'WHEEL' ? [{ ...newPrize('NONE'), name: 'Chúc may mắn', weight: '50', winners: '1' }] : [{ ...newPrize('PHYSICAL'), rank: '1', name: '' }],
  }
}

const s = (v: number | string | null | undefined) => (v == null ? '' : String(v))

export function toPrizeDraft(p: CampaignPrize): PrizeDraft {
  return {
    key: newKey(), id: p.id, kind: p.kind, name: p.name, rank: s(p.rank), weight: s(p.weight), winners: s(p.winners), stock: s(p.stock), value_vnd: s(p.value_vnd),
    voucher_kind: p.voucher_kind === 'PERCENT' ? 'PERCENT' : 'AMOUNT', voucher_value: s(p.voucher_value), voucher_min_order: s(p.voucher_min_order),
    voucher_valid_days: s(p.voucher_valid_days), points: s(p.points), used: p.used,
  }
}

export function toDraft(c: Campaign): Draft {
  return {
    id: c.id, status: c.status, kind: c.kind, name: c.name, intro: c.intro ?? '', rules_text: c.rules_text, legal_ref: c.legal_ref ?? '',
    starts_at: isoToLocalInput(c.starts_at), ends_at: isoToLocalInput(c.ends_at), order_window_hours: s(c.order_window_hours), channels: c.channels,
    tiers: (c.earn_tiers.length ? c.earn_tiers : [{ min_order: 0, spins: 1 }]).map((t) => ({ key: newKey(), min_order: s(t.min_order), spins: s(t.spins) })),
    max_spins_per_phone: s(c.max_spins_per_phone), max_spins_per_phone_day: s(c.max_spins_per_phone_day), total_budget: s(c.total_budget), daily_budget: s(c.daily_budget),
    win_message: c.win_message ?? '', lose_message: c.lose_message ?? '', number_min: s(c.number_min), number_max: s(c.number_max), announce_at: isoToLocalInput(c.announce_at),
    pickup_days: s(c.pickup_days), prizes: (c.prizes ?? []).map(toPrizeDraft),
  }
}

const int = (v: string) => (v.trim() === '' ? undefined : Number(v.replace(/\D/g, '')))

/** Body POST (tạo) hoặc PATCH (sửa). Khi sửa, trường text rỗng gửi '' để xóa. `limited` = đang chạy: chỉ gửi trường được phép. */
export function toInput(d: Draft, mode: 'create' | 'edit', limited = false): CampaignInput {
  const common: CampaignInput = {
    name: d.name.trim(), intro: mode === 'edit' || d.intro.trim() ? d.intro.trim() : undefined, legal_ref: mode === 'edit' || d.legal_ref.trim() ? d.legal_ref.trim() : undefined,
    win_message: mode === 'edit' || d.win_message.trim() ? d.win_message.trim() : undefined, lose_message: mode === 'edit' || d.lose_message.trim() ? d.lose_message.trim() : undefined,
    announce_at: d.kind === 'NUMBER' ? (localInputToIso(d.announce_at) ?? (mode === 'edit' ? '' : undefined)) : undefined,
  }
  if (limited) return common
  const base: CampaignInput = {
    ...common, rules_text: d.rules_text.trim(), starts_at: localInputToIso(d.starts_at) ?? undefined, ends_at: localInputToIso(d.ends_at) ?? undefined, pickup_days: int(d.pickup_days),
  }
  if (mode === 'create') base.kind = d.kind
  if (d.kind === 'WHEEL') {
    Object.assign(base, {
      order_window_hours: int(d.order_window_hours), channels: d.channels, earn_tiers: d.tiers.map((t) => ({ min_order: int(t.min_order) ?? 0, spins: int(t.spins) ?? 1 })),
      max_spins_per_phone: int(d.max_spins_per_phone), max_spins_per_phone_day: int(d.max_spins_per_phone_day), total_budget: int(d.total_budget) ?? 0, daily_budget: int(d.daily_budget),
    })
  } else {
    Object.assign(base, { number_min: int(d.number_min), number_max: int(d.number_max) })
  }
  return base
}

export function effectiveValue(p: Pick<PrizeDraft, 'kind' | 'value_vnd' | 'voucher_kind' | 'voucher_value' | 'points'>): number {
  const v = int(p.value_vnd)
  if (v) return v
  if (p.kind === 'VOUCHER' && p.voucher_kind === 'AMOUNT') return int(p.voucher_value) ?? 0
  if (p.kind === 'POINTS') return (int(p.points) ?? 0) * POINT_VALUE_VND
  return 0
}

export function toPrizeInputs(d: Draft): PrizeInput[] {
  return d.prizes.map((p) => {
    const o: PrizeInput = { kind: p.kind, name: p.name.trim() }
    if (p.id) o.id = p.id
    if (d.kind === 'NUMBER') {
      o.rank = int(p.rank)
      o.winners = int(p.winners) ?? 1
    } else {
      o.weight = int(p.weight) ?? 0
      if (int(p.stock) != null) o.stock = int(p.stock)
    }
    o.value_vnd = effectiveValue(p)
    if (p.kind === 'VOUCHER') {
      o.voucher_kind = p.voucher_kind
      o.voucher_value = int(p.voucher_value)
      o.voucher_min_order = int(p.voucher_min_order)
      o.voucher_valid_days = int(p.voucher_valid_days)
    }
    if (p.kind === 'POINTS') o.points = int(p.points)
    return o
  })
}

export const weightTotal = (d: Draft) => d.prizes.reduce((n, p) => n + (int(p.weight) ?? 0), 0)

/** Chi phí kỳ vọng mỗi lượt = Σ tỉ lệ% × giá trị (làm tròn đồng). */
export function expectedCostPerSpin(d: Draft): number {
  return Math.round(d.prizes.reduce((n, p) => n + ((int(p.weight) ?? 0) * effectiveValue(p)) / 100, 0))
}

export interface BudgetInfo {
  perSpin: number
  total: number
  /** Số lượt quay ngân sách còn trang trải được theo chi phí kỳ vọng; null nếu chi phí = 0. */
  coversSpins: number | null
  expectedSpend: number
  overBudget: boolean
}
export function budgetInfo(d: Draft, expectedSpins: number): BudgetInfo {
  const perSpin = expectedCostPerSpin(d)
  const total = int(d.total_budget) ?? 0
  const expectedSpend = perSpin * expectedSpins
  return { perSpin, total, coversSpins: perSpin > 0 ? Math.floor(total / perSpin) : null, expectedSpend, overBudget: expectedSpend > total }
}

export type FormErrors = Record<string, string>

export function validateDraft(d: Draft): FormErrors {
  const e: FormErrors = {}
  if (!d.name.trim()) e.name = 'Nhập tên chương trình'
  if (!d.starts_at) e.starts_at = 'Chọn thời gian bắt đầu'
  if (!d.ends_at) e.ends_at = 'Chọn thời gian kết thúc'
  else if (d.starts_at && d.ends_at <= d.starts_at) e.ends_at = 'Kết thúc phải sau bắt đầu'
  if (d.kind === 'NUMBER') {
    const min = int(d.number_min)
    const max = int(d.number_max)
    if (min == null) e.number_min = 'Nhập số nhỏ nhất'
    if (max == null) e.number_max = 'Nhập số lớn nhất'
    else if (min != null && max <= min) e.number_max = 'Số lớn nhất phải lớn hơn số nhỏ nhất'
    else if (min != null && max - min + 1 > 1_000_000) e.number_max = 'Dải số tối đa 1.000.000'
    const ranks = d.prizes.map((p) => int(p.rank))
    d.prizes.forEach((p, i) => {
      if (!p.name.trim()) e[`prize.${i}.name`] = 'Nhập tên giải'
      if (!ranks[i]) e[`prize.${i}.rank`] = 'Nhập hạng giải'
      else if (ranks.filter((r) => r === ranks[i]).length > 1) e[`prize.${i}.rank`] = 'Hạng không được trùng'
      if ((int(p.winners) ?? 0) < 1) e[`prize.${i}.winners`] = 'Tối thiểu 1'
    })
    if (min != null && max != null && d.prizes.reduce((n, p) => n + (int(p.winners) ?? 0), 0) > max - min + 1) e.prizes = 'Tổng số người trúng vượt dải số'
  } else {
    if (!d.channels.length) e.channels = 'Chọn ít nhất một kênh'
    if (!d.tiers.length) e.tiers = 'Cần ít nhất một bậc'
    d.prizes.forEach((p, i) => {
      if (!p.name.trim()) e[`prize.${i}.name`] = 'Nhập tên giải'
      if (p.kind === 'VOUCHER' && !(int(p.voucher_value) ?? 0)) e[`prize.${i}.voucher_value`] = 'Nhập giá trị voucher'
      if (p.kind === 'POINTS' && !(int(p.points) ?? 0)) e[`prize.${i}.points`] = 'Nhập số điểm'
    })
    if (weightTotal(d) !== 100) e.prizes = `Tổng tỉ lệ phải bằng 100% (hiện ${weightTotal(d)}%)`
    else if (!d.prizes.some((p) => p.kind === 'NONE')) e.prizes = 'Cần ít nhất một ô "Không trúng"'
  }
  return e
}

/** Gom lỗi từ ApiError (VALIDATION_ERROR/CAMPAIGN_INVALID) thành danh sách chuỗi dễ đọc. */
export function problemMessages(e: unknown): string[] {
  const p = (e as { problem?: { errors?: { field?: string; message?: string }[]; title?: string; detail?: string } } | null)?.problem
  const list = (p?.errors ?? []).map((x) => (x.field ? `${FIELD_LABEL[x.field] ?? x.field}: ${x.message ?? ''}` : (x.message ?? ''))).filter(Boolean)
  if (list.length) return list
  const msg = p?.detail || p?.title || (e instanceof Error ? e.message : '')
  return msg ? [msg] : ['Có lỗi xảy ra, vui lòng thử lại']
}

export const FIELD_LABEL: Record<string, string> = {
  rules_text: 'Thể lệ', ends_at: 'Kết thúc', starts_at: 'Bắt đầu', prizes: 'Giải thưởng', total_budget: 'Ngân sách', number_max: 'Số lớn nhất', number_min: 'Số nhỏ nhất', name: 'Tên',
}

/** "237, 1024; 55" → [237, 1024, 55] (bỏ trùng; trả null nếu có phần không phải số nguyên dương). */
export function parseNumbers(text: string): number[] | null {
  const parts = text.split(/[\s,;]+/).filter(Boolean)
  if (!parts.length || parts.some((x) => !/^\d{1,7}$/.test(x))) return null
  return [...new Set(parts.map(Number))]
}

/** Dạng nhập ở màn Trao giải → body /admin/prizes/lookup. */
export function lookupBody(query: string, numberText: string): { number?: number; phone?: string; code?: string } | null {
  const q = query.trim()
  const n = numberText.trim()
  if (!q) return null
  const digits = q.replace(/[\s.\-+()]/g, '')
  const isPhone = /^(\+?84|0)\d{9,10}$/.test(digits)
  if (n) return /^\d{1,7}$/.test(n) && isPhone ? { number: Number(n), phone: digits } : null
  return isPhone ? { phone: digits } : { code: q.toUpperCase() }
}

export function csvFileName(c: Pick<Campaign, 'slug' | 'id'>, now = new Date()) {
  const d = new Date(now.getTime() + 7 * 3600_000).toISOString().slice(0, 10)
  return `so-da-cap-${c.slug || c.id}-${d}.csv`
}

export const pct = (n: number) => `${Math.round(n * 1000) / 10}%`
