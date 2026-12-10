import { unwrap, type ApiClient } from './client'

/**
 * Chương trình khuyến mại may rủi: A "Vòng quay" (WHEEL) và B "Quay lấy số" (NUMBER).
 * Hợp đồng: docs/01-requirements/promo-gifts-lucky-draw.md mục 2, 3, 13 và openapi.yaml (tag campaigns, 0.7.x).
 * schema.d.ts chưa sinh lại cho các endpoint này nên types viết tay ở đây (cùng pattern gifts.ts).
 * Khi chạy `gen:api`: thay bằng alias sang schema sinh ra.
 */

export type CampaignKind = 'WHEEL' | 'NUMBER'
export type CampaignStatus = 'DRAFT' | 'ACTIVE' | 'PAUSED' | 'ENDED'
export type PrizeKind = 'NONE' | 'VOUCHER' | 'POINTS' | 'PHYSICAL'
export type PrizeState = 'WON' | 'PENDING_PICKUP' | 'FULFILLED' | 'EXPIRED' | 'VOID'
export type CampaignChannel = 'WEB' | 'POS'

// ---------------------------------------------------------------- Store (công khai)
export interface PublicPrize {
  id: number
  kind: PrizeKind
  name: string
  image_url: string | null
  rank: number | null
  winners: number
}

/** GET /store/campaigns/active — không lộ weight/stock/ngân sách. WHEEL: `prizes` theo (sort_order, id), gồm cả ô NONE. */
export interface PublicCampaign {
  id: number
  kind: CampaignKind
  slug: string
  name: string
  intro: string | null
  banner_url: string | null
  rules_text: string
  legal_ref: string | null
  starts_at: string
  ends_at: string
  announce_at: string | null
  announced_at: string | null
  number_min: number | null
  number_max: number | null
  prizes: PublicPrize[]
}

export interface TakeNumberInput {
  full_name: string
  phone: string
  consent: boolean
  turnstile_token?: string
}
export interface TakeNumberResult {
  number: number
  number_text: string
  announce_at: string | null
  already: boolean
  message: string
}

export interface MyNumberPrize {
  number: number | null
  number_text: string | null
  prize: { id: number; kind: string; name: string; rank: number | null; image_url: string | null } | null
  state: PrizeState | null
  announced: boolean
  announce_at: string | null
}

export interface PublicWinner {
  rank: number | null
  prize_name: string
  number_text: string
  phone_masked: string
  full_name_masked: string
}
export interface WinnersResult {
  announced: boolean
  winners: PublicWinner[]
}

export interface CheckResult {
  spins_available: number
  window_ends_at: string | null
  message: string
}

export interface SpinResult {
  result: 'WIN' | 'LOSE'
  prize: { id: number; kind: PrizeKind; name: string; image_url: string | null }
  voucher_code?: string
  voucher_valid_until?: string
  points?: number
  pickup_code?: string
  pickup_expires_at?: string
  wheel_index: number
  message: string
}

/** GET /store/campaigns/{id}/my-prize của WHEEL. */
export interface MySpin {
  id: number
  result: 'WIN' | 'LOSE'
  prize: { id: number; kind: PrizeKind; name: string; image_url: string | null }
  state: PrizeState
  voucher_code?: string | null
  voucher_valid_until?: string | null
  points?: number | null
  pickup_code?: string | null
  pickup_expires_at?: string | null
  created_at: string
}
export interface MyWheelPrizes {
  kind: 'WHEEL'
  spins: MySpin[]
}

// ---------------------------------------------------------------- Admin
export interface CampaignPrize {
  id: number
  kind: PrizeKind
  name: string
  image_key?: string | null
  image_url?: string | null
  rank: number | null
  weight: number
  winners: number
  stock: number | null
  used: number
  value_vnd: number
  voucher_kind: 'PERCENT' | 'AMOUNT' | 'FREESHIP' | null
  voucher_value: number | null
  voucher_min_order: number | null
  voucher_valid_days: number | null
  points: number | null
  sort_order: number
}

export interface EarnTier {
  min_order: number
  spins: number
}

export interface Campaign {
  id: number
  kind: CampaignKind
  status: CampaignStatus
  name: string
  slug: string
  banner_key: string | null
  banner_url: string | null
  intro: string | null
  rules_text: string
  legal_ref: string | null
  starts_at: string
  ends_at: string
  order_window_hours: number
  channels: CampaignChannel[]
  earn_tiers: EarnTier[]
  max_spins_per_phone: number
  max_spins_per_phone_day: number | null
  total_budget: number
  daily_budget: number | null
  spent_budget: number
  number_min: number | null
  number_max: number | null
  announce_at: string | null
  announced_at: string | null
  pickup_days: number
  win_message: string | null
  lose_message: string | null
  require_otp: boolean
  created_by: number | null
  created_at: string
  warnings?: string[]
  prizes?: CampaignPrize[]
}

/** POST (cần kind, name, starts_at, ends_at) / PATCH (mọi trường tùy chọn). Chuỗi rỗng ở text tùy chọn = xóa. */
export interface CampaignInput {
  kind?: CampaignKind
  name?: string
  slug?: string
  banner_key?: string
  intro?: string
  rules_text?: string
  legal_ref?: string
  starts_at?: string
  ends_at?: string
  order_window_hours?: number
  channels?: CampaignChannel[]
  earn_tiers?: EarnTier[]
  max_spins_per_phone?: number
  max_spins_per_phone_day?: number
  total_budget?: number
  daily_budget?: number
  number_min?: number
  number_max?: number
  announce_at?: string
  pickup_days?: number
  win_message?: string
  lose_message?: string
  require_otp?: boolean
}

export interface PrizeInput {
  id?: number
  kind: PrizeKind
  name: string
  image_key?: string
  rank?: number
  weight?: number
  winners?: number
  stock?: number
  value_vnd?: number
  voucher_kind?: 'PERCENT' | 'AMOUNT'
  voucher_value?: number
  voucher_min_order?: number
  voucher_valid_days?: number
  points?: number
}

export interface NumberStats {
  numbers_issued: number
  numbers_total: number
  numbers_remaining: number
  winners_announced: number
  pending_pickup: number
  fulfilled: number
  expired: number
  voided: number
  suspicious_ips: number
  prizes?: CampaignPrize[]
}
export interface WheelStats {
  spins: number
  wins: number
  distinct_phones: number
  win_rate: number
  expected_cost_per_spin: number
  spent_budget: number
  total_budget: number
  prizes?: CampaignPrize[]
}
export type CampaignStats = Partial<NumberStats> & Partial<WheelStats>

export interface NumberRow {
  id: number
  number: number
  number_text: string
  full_name: string
  phone: string
  created_at: string
  prize_id: number | null
  prize_name: string | null
  prize_rank: number | null
  state: PrizeState | null
  announced_at: string | null
  fulfilled_at: string | null
}

export interface AnnounceInput {
  prize_id: number
  numbers?: number[]
  random?: number
}
export interface AnnounceResult {
  prize_id: number
  prize_name: string
  rank: number | null
  campaign_announced: boolean
  winners: { id: number; number: number; number_text: string; phone_masked: string; full_name_masked: string }[]
}

export interface SpinRow {
  id: number
  phone: string
  order_id: number
  order_code: string
  spin_no: number
  prize_id: number
  prize_kind: string
  prize_name: string
  value_vnd: number
  state: string
  voucher_code: string | null
  points_granted: number | null
  pickup_code: string | null
  pickup_expires_at: string | null
  fulfilled_at: string | null
  created_at: string
}

export interface PrizeLookupInput {
  number?: number
  phone?: string
  code?: string
  campaign_id?: number
}
export interface PrizeLookupItem {
  kind: 'number' | 'spin'
  id: number
  campaign_id: number
  campaign_name: string
  number: number | null
  number_text: string | null
  full_name: string | null
  phone: string
  phone_masked: string
  prize_name: string | null
  prize_kind: string | null
  pickup_code: string | null
  state: string | null
}

type RawResult = Promise<{ data?: unknown; error?: unknown; response: Response }>
interface RawClient {
  GET(path: string, init?: unknown): RawResult
  POST(path: string, init?: unknown): RawResult
  PUT(path: string, init?: unknown): RawResult
  PATCH(path: string, init?: unknown): RawResult
}

/** Client có kiểu cho chương trình A/B (bọc openapi-fetch, bỏ kiểm tra path vì schema.d.ts chưa có). */
export function createCampaignApi(client: ApiClient) {
  const raw = client as unknown as RawClient
  const call = <T>(r: RawResult) => unwrap<T>(r as never)
  const idem = (key: string) => ({ headers: { 'Idempotency-Key': key } })
  return {
    // ---- store
    active: () => call<{ items: PublicCampaign[] }>(raw.GET('/store/campaigns/active')),
    takeNumber: (id: number, body: TakeNumberInput) => call<TakeNumberResult>(raw.POST(`/store/campaigns/${id}/take-number`, { body })),
    myNumber: (id: number, phone: string) => call<MyNumberPrize>(raw.GET(`/store/campaigns/${id}/my-prize`, { params: { query: { phone } } })),
    myWheel: (id: number, phone: string) => call<MyWheelPrizes>(raw.GET(`/store/campaigns/${id}/my-prize`, { params: { query: { phone } } })),
    winners: (id: number) => call<WinnersResult>(raw.GET(`/store/campaigns/${id}/winners`)),
    check: (id: number, body: { phone: string; turnstile_token?: string }) => call<CheckResult>(raw.POST(`/store/campaigns/${id}/check`, { body })),
    spin: (id: number, body: { phone: string; turnstile_token?: string }, key: string) =>
      call<SpinResult>(raw.POST(`/store/campaigns/${id}/spin`, { body, ...idem(key) })),
    // ---- admin
    list: (q: { kind?: CampaignKind; status?: CampaignStatus } = {}) => call<{ items: Campaign[] }>(raw.GET('/admin/campaigns', { params: { query: q } })),
    get: (id: number) => call<Campaign>(raw.GET(`/admin/campaigns/${id}`)),
    create: (body: CampaignInput) => call<Campaign>(raw.POST('/admin/campaigns', { body })),
    update: (id: number, body: CampaignInput) => call<Campaign>(raw.PATCH(`/admin/campaigns/${id}`, { body })),
    activate: (id: number, body: { expected_spins?: number } = {}) => call<Campaign>(raw.POST(`/admin/campaigns/${id}/activate`, { body })),
    pause: (id: number) => call<Campaign>(raw.POST(`/admin/campaigns/${id}/pause`)),
    end: (id: number) => call<Campaign>(raw.POST(`/admin/campaigns/${id}/end`)),
    putPrizes: (id: number, prizes: PrizeInput[]) => call<Campaign>(raw.PUT(`/admin/campaigns/${id}/prizes`, { body: { prizes } })),
    stats: (id: number) => call<CampaignStats>(raw.GET(`/admin/campaigns/${id}/stats`)),
    numbers: (id: number, q: { search?: string; limit?: number; cursor?: string } = {}) =>
      call<{ items: NumberRow[]; next_cursor: string | null }>(raw.GET(`/admin/campaigns/${id}/numbers`, { params: { query: q } })),
    announce: (id: number, body: AnnounceInput) => call<AnnounceResult>(raw.POST(`/admin/campaigns/${id}/announce`, { body })),
    spins: (id: number, q: { phone?: string; state?: PrizeState; limit?: number; cursor?: number } = {}) =>
      call<{ items: SpinRow[]; next_cursor: number | null }>(raw.GET(`/admin/campaigns/${id}/spins`, { params: { query: q } })),
    lookup: (body: PrizeLookupInput) => call<{ items: PrizeLookupItem[] }>(raw.POST('/admin/prizes/lookup', { body })),
    fulfill: (kind: 'number' | 'spin', id: number) => call<{ kind: string; id: number; state: string }>(raw.POST(`/admin/prizes/${kind}/${id}/fulfill`)),
    voidPrize: (kind: 'number' | 'spin', id: number, reason?: string) =>
      call<{ kind: string; id: number; state: string }>(raw.POST(`/admin/prizes/${kind}/${id}/void`, { body: reason ? { reason } : {} })),
  }
}
export type CampaignApi = ReturnType<typeof createCampaignApi>
