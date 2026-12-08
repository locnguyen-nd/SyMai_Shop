import type { Campaign, CampaignInput, CampaignPrize, NumberRow, PrizeInput, PrizeState, PublicCampaign, SpinRow } from '../campaigns'

/**
 * Dữ liệu mock chương trình A/B (đúng hợp đồng promo-gifts-lucky-draw.md mục 13 + openapi tag campaigns).
 * Số điện thoại "kịch bản" cho e2e: xem `scriptedSpin`.
 */
const NOW = Date.parse('2026-12-08T03:00:00Z')
const iso = (offsetDays: number) => new Date(NOW + offsetDays * 86_400_000).toISOString()

export const SHOP_ADDRESS = 'Thị Tứ Thọ Thành, Yên Thành, Nghệ An'

export function normPhone(raw: string): string | null {
  let d = (raw ?? '').replace(/[\s.\-()]/g, '')
  if (d.startsWith('+84')) d = '0' + d.slice(3)
  else if (d.startsWith('84') && d.length === 11) d = '0' + d.slice(2)
  return /^0\d{9}$/.test(d) ? d : null
}
export const maskPhone = (p: string) => `${p.slice(0, 2)}****${p.slice(-3)}`
export const maskName = (n: string) =>
  n.trim().split(/\s+/).map((w) => w[0] + '*'.repeat(Math.max(1, Math.min(w.length - 1, 3)))).join(' ')
export const numberText = (n: number, max: number) => String(n).padStart(String(max).length, '0')

const prize = (id: number, o: Partial<CampaignPrize> & Pick<CampaignPrize, 'kind' | 'name'>): CampaignPrize => ({
  id, image_key: null, image_url: null, rank: null, weight: 0, winners: 1, stock: null, used: 0, value_vnd: 0,
  voucher_kind: null, voucher_value: null, voucher_min_order: null, voucher_valid_days: null, points: null, sort_order: id, ...o,
})

const RULES = 'Thể lệ chương trình.\n1. Mỗi số điện thoại tham gia 1 lần.\n2. Kết quả do hệ thống quyết định, không can thiệp.\n3. Giải thưởng nhận trực tiếp tại cửa hàng trong thời hạn quy định, mang theo số điện thoại đã đăng ký.'

const camp = (id: number, o: Partial<Campaign> & Pick<Campaign, 'kind' | 'name' | 'status'>): Campaign => ({
  slug: `ct-${id}`, banner_key: null, banner_url: null, intro: null, rules_text: RULES, legal_ref: null,
  starts_at: iso(-10), ends_at: iso(30), order_window_hours: 24, channels: ['WEB', 'POS'], earn_tiers: [{ min_order: 0, spins: 1 }],
  max_spins_per_phone: 1, max_spins_per_phone_day: null, total_budget: 0, daily_budget: null, spent_budget: 0,
  number_min: null, number_max: null, announce_at: null, announced_at: null, pickup_days: 30, win_message: null, lose_message: null,
  require_otp: false, created_by: 1, created_at: iso(-12), prizes: [], id, ...o,
})

export const campaigns: Campaign[] = [
  camp(1, {
    kind: 'NUMBER', status: 'ACTIVE', name: 'Quay số trúng quà tháng 12', slug: 'quay-so-thang-12',
    intro: 'Lấy số miễn phí, đến cửa hàng nghe công bố và nhận quà.', number_min: 1, number_max: 9999, announce_at: iso(23),
    legal_ref: 'TB-1234/SCT-XTTM',
    prizes: [
      prize(11, { kind: 'PHYSICAL', name: 'Xe đẩy em bé', rank: 1, winners: 1, value_vnd: 1_500_000 }),
      prize(12, { kind: 'PHYSICAL', name: 'Bộ bình sữa Pigeon', rank: 2, winners: 2, value_vnd: 300_000 }),
    ],
  }),
  camp(2, {
    kind: 'WHEEL', status: 'ACTIVE', name: 'Vòng quay may mắn cuối năm', slug: 'vong-quay-cuoi-nam',
    intro: 'Mua hàng trong 24 giờ để có lượt quay. Quà nhỏ cho mọi mẹ và bé.',
    total_budget: 2_000_000, daily_budget: 300_000, spent_budget: 420_000,
    win_message: 'Chúc mừng mẹ! Quà của mẹ đã sẵn sàng.', lose_message: 'Rất tiếc lần này chưa trúng. Cảm ơn mẹ đã tham gia, hẹn mẹ lượt sau nhé!',
    earn_tiers: [{ min_order: 200_000, spins: 1 }, { min_order: 500_000, spins: 2 }],
    prizes: [
      prize(21, { kind: 'NONE', name: 'Chúc may mắn', weight: 40 }),
      prize(22, { kind: 'VOUCHER', name: 'Voucher 20.000đ', weight: 25, value_vnd: 20_000, voucher_kind: 'AMOUNT', voucher_value: 20_000, voucher_min_order: 150_000, voucher_valid_days: 14, stock: 100 }),
      prize(23, { kind: 'POINTS', name: '100 điểm tích lũy', weight: 20, value_vnd: 10_000, points: 100 }),
      prize(24, { kind: 'PHYSICAL', name: 'Khăn ướt Bobby', weight: 10, value_vnd: 25_000, stock: 30, used: 4 }),
      prize(25, { kind: 'VOUCHER', name: 'Voucher giảm 10%', weight: 5, value_vnd: 50_000, voucher_kind: 'PERCENT', voucher_value: 10, voucher_min_order: 300_000, voucher_valid_days: 14, stock: 20 }),
      prize(26, { kind: 'NONE', name: 'Chúc may mắn lần sau', weight: 0 }),
    ],
  }),
  camp(3, { kind: 'NUMBER', status: 'DRAFT', name: 'Quay số Noel (nháp)', slug: 'quay-so-noel', rules_text: '', number_min: 1, number_max: 999, starts_at: iso(10), ends_at: iso(25), prizes: [] }),
  camp(4, {
    kind: 'NUMBER', status: 'ENDED', name: 'Quay số Trung thu', slug: 'quay-so-trung-thu', number_min: 1, number_max: 999,
    starts_at: iso(-40), ends_at: iso(-9), announce_at: iso(-8), announced_at: iso(-8),
    prizes: [prize(41, { kind: 'PHYSICAL', name: 'Nồi chiên không dầu', rank: 1, winners: 1, used: 1 })],
  }),
]

export let nextCampaignId = 5
export const nextCid = () => nextCampaignId++
let nextPrizeId = 100
export const nextPid = () => nextPrizeId++

type Seed = { n: number; name: string; phone: string; state?: PrizeState; prize?: number }
export const numbers: Record<number, NumberRow[]> = {
  1: ([
    { n: 237, name: 'Nguyễn Văn An', phone: '0911111111', state: 'PENDING_PICKUP', prize: 12 },
    { n: 8, name: 'Trần Thị Bình', phone: '0922333444' }, { n: 1024, name: 'Lê Hoàng Cường', phone: '0933444555' },
    { n: 5120, name: 'Phạm Thu Dung', phone: '0944555666' }, { n: 77, name: 'Hoàng Minh Em', phone: '0955666777' },
    { n: 9001, name: 'Võ Thanh Giang', phone: '0966777888' }, { n: 333, name: 'Đặng Hữu Hùng', phone: '0977888999' },
  ] as Seed[]).map((x, i) => numRow(i + 1, x, 9999)),
  4: ([{ n: 123, name: 'Bùi Thị Lan', phone: '0988123456', state: 'FULFILLED', prize: 41 }] as Seed[]).map((x, i) => numRow(i + 1, x, 999)),
}
function numRow(id: number, x: Seed, max: number): NumberRow {
  const pName = x.prize ? campaigns.flatMap((c) => c.prizes ?? []).find((p) => p.id === x.prize) : undefined
  return {
    id, number: x.n, number_text: numberText(x.n, max), full_name: x.name, phone: x.phone, created_at: iso(-3 - id), prize_id: x.prize ?? null,
    prize_name: pName?.name ?? null, prize_rank: pName?.rank ?? null, state: x.state ?? null, announced_at: x.state ? iso(-1) : null, fulfilled_at: x.state === 'FULFILLED' ? iso(-7) : null,
  }
}
// giải 12 đã công bố 1 người (237) → used = 1
campaigns[0].prizes![1].used = 1

export const spins: Record<number, SpinRow[]> = {
  2: [
    { id: 1, phone: '0933333333', order_id: 901, order_code: 'SM2612070011', spin_no: 1, prize_id: 24, prize_kind: 'PHYSICAL', prize_name: 'Khăn ướt Bobby', value_vnd: 25_000, state: 'PENDING_PICKUP', voucher_code: null, points_granted: null, pickup_code: 'K7M2QX9A', pickup_expires_at: iso(25), fulfilled_at: null, created_at: iso(-5) },
    { id: 2, phone: '0944444444', order_id: 902, order_code: 'SM2612070012', spin_no: 1, prize_id: 22, prize_kind: 'VOUCHER', prize_name: 'Voucher 20.000đ', value_vnd: 20_000, state: 'WON', voucher_code: 'VQ7H2K9P', points_granted: null, pickup_code: null, pickup_expires_at: null, fulfilled_at: null, created_at: iso(-4) },
    { id: 3, phone: '0955555555', order_id: 903, order_code: 'SM2612070013', spin_no: 1, prize_id: 21, prize_kind: 'NONE', prize_name: 'Chúc may mắn', value_vnd: 0, state: 'FULFILLED', voucher_code: null, points_granted: null, pickup_code: null, pickup_expires_at: null, fulfilled_at: iso(-4), created_at: iso(-4) },
  ],
}
/** SĐT đã quay (mock: mỗi SĐT 1 lượt). */
export const spunPhones = new Set<string>(['0933333333', '0944444444', '0955555555'])
export const idempotent = new Map<string, unknown>()

export const findCampaign = (id: number) => campaigns.find((c) => c.id === id)

export const WHEEL_ID = 2

/** Chuyển Campaign (admin) → PublicCampaign (không lộ weight/stock/ngân sách). */
export function toPublic(c: Campaign): PublicCampaign {
  return {
    id: c.id, kind: c.kind, slug: c.slug, name: c.name, intro: c.intro, banner_url: c.banner_url, rules_text: c.rules_text, legal_ref: c.legal_ref,
    starts_at: c.starts_at, ends_at: c.ends_at, announce_at: c.announce_at, announced_at: c.announced_at, number_min: c.number_min, number_max: c.number_max,
    prizes: [...(c.prizes ?? [])]
      .sort((a, b) => a.sort_order - b.sort_order || a.id - b.id)
      .map((p) => ({ id: p.id, kind: p.kind, name: p.name, image_url: p.image_url ?? null, rank: p.rank, winners: p.winners })),
  }
}

export function isPublic(c: Campaign): boolean {
  return c.status === 'ACTIVE' || (c.kind === 'NUMBER' && !!c.announced_at)
}

export const CONDITION_FIELDS: (keyof CampaignInput)[] = [
  'kind', 'slug', 'starts_at', 'ends_at', 'order_window_hours', 'channels', 'earn_tiers', 'max_spins_per_phone', 'max_spins_per_phone_day',
  'total_budget', 'daily_budget', 'number_min', 'number_max', 'pickup_days', 'require_otp',
]

export function expectedCostPerSpin(prizes: Pick<CampaignPrize, 'weight' | 'value_vnd'>[]): number {
  return Math.round(prizes.reduce((s, p) => s + (p.weight * p.value_vnd) / 100, 0))
}

/** Kiểm điều kiện kích hoạt (bản mock của backend); trả danh sách lỗi theo field. */
export function activationErrors(c: Campaign): { field: string; message: string }[] {
  const e: { field: string; message: string }[] = []
  const ps = c.prizes ?? []
  if (!c.rules_text.trim()) e.push({ field: 'rules_text', message: 'Thể lệ không được để trống' })
  if (Date.parse(c.ends_at) <= Date.now()) e.push({ field: 'ends_at', message: 'Thời gian kết thúc phải ở tương lai' })
  if (c.kind === 'NUMBER') {
    if (c.number_min == null || c.number_max == null || c.number_min >= c.number_max) e.push({ field: 'number_max', message: 'Cần number_min < number_max' })
    if (!ps.length) e.push({ field: 'prizes', message: 'Cần ít nhất 1 giải' })
    else if (c.number_min != null && c.number_max != null && ps.reduce((s, p) => s + p.winners, 0) > c.number_max - c.number_min + 1) e.push({ field: 'prizes', message: 'Tổng số người trúng vượt dải số' })
  } else {
    if (ps.reduce((s, p) => s + p.weight, 0) !== 100) e.push({ field: 'prizes', message: 'Tổng tỉ lệ các giải phải bằng 100%' })
    if (!ps.some((p) => p.kind === 'NONE')) e.push({ field: 'prizes', message: 'Cần ít nhất 1 giải "Không trúng"' })
    if (c.total_budget <= 0) e.push({ field: 'total_budget', message: 'Ngân sách phải lớn hơn 0' })
  }
  return e
}

export function prizeFromInput(p: PrizeInput, id: number, idx: number, old?: CampaignPrize): CampaignPrize {
  return prize(id, {
    kind: p.kind, name: p.name, image_key: p.image_key ?? null, rank: p.rank ?? null, weight: p.weight ?? 0, winners: p.winners ?? 1,
    stock: p.stock ?? null, used: old?.used ?? 0, value_vnd: p.value_vnd ?? 0, voucher_kind: p.voucher_kind ?? null, voucher_value: p.voucher_value ?? null,
    voucher_min_order: p.voucher_min_order ?? null, voucher_valid_days: p.voucher_valid_days ?? null, points: p.points ?? null, sort_order: idx + 1,
  })
}

export function newCampaign(b: CampaignInput): Campaign {
  const id = nextCid()
  return camp(id, {
    kind: b.kind ?? 'NUMBER', status: 'DRAFT', name: b.name ?? '', slug: b.slug || `ct-${id}`, rules_text: b.rules_text ?? '', ...stripUndef(b),
  } as Campaign)
}
export function stripUndef<T extends object>(o: T): Partial<T> {
  return Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined)) as Partial<T>
}

/** Kịch bản spin theo đuôi SĐT (để e2e xác định): 1111 → voucher, 2222 → không trúng, 3333 → hiện vật, 4444 → điểm. */
export function scriptedSpin(phone: string, prizes: CampaignPrize[]): CampaignPrize | undefined {
  const byKind = (k: CampaignPrize['kind']) => prizes.find((p) => p.kind === k)
  if (phone.endsWith('1111')) return byKind('VOUCHER')
  if (phone.endsWith('2222')) return byKind('NONE')
  if (phone.endsWith('3333')) return byKind('PHYSICAL')
  if (phone.endsWith('4444')) return byKind('POINTS')
  return undefined
}
