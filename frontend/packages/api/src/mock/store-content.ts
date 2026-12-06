import type { components } from '../schema'
import { fold } from './data'
import { SALE_PCT, saleKey, storeProducts, unitIndex } from './store-data'

type S = components['schemas']

/**
 * Nội dung Storefront mock (F-04b): khuyến mãi, voucher, blog, trang tĩnh, loyalty.
 * Thuần (không msw) để Astro SSG đọc thẳng; handler MSW ở ./store.ts dùng lại.
 * NỘI DUNG MẪU, chỉ phục vụ dev/test.
 */

const HOUR = 3600_000
const now = Date.now()
const iso = (ms: number) => new Date(ms).toISOString()

function unitOf(productSlug: string, unitName: string) {
  const p = storeProducts().find((x) => x.slug === productSlug)
  const u = p?.units?.find((x) => x.name === unitName) ?? p?.units?.[0]
  return { p, u }
}
function item(productSlug: string, unitName: string, extra: Partial<NonNullable<S['Promotion']['items']>[number]> = {}) {
  const { p, u } = unitOf(productSlug, unitName)
  const onSale = !!SALE_PCT[saleKey(productSlug, unitName)]
  return {
    unit_id: u?.unit_id ?? 0,
    product_name: p?.name ?? productSlug,
    unit_name: u?.name ?? unitName,
    price: onSale ? (u?.compare_at_price ?? u?.price ?? 0) : (u?.price ?? 0),
    sale_price: onSale ? (u?.price ?? null) : null,
    qty_limit: null,
    sold_qty: 0,
    gift: null,
    ...extra,
  }
}

export function promotions(): S['Promotion'][] {
  return [
    {
      id: 1,
      slug: 'flash-sale-hom-nay',
      name: 'Flash sale hôm nay',
      type: 'FLASH_SALE',
      description: 'Giá sốc trong khung giờ vàng, số lượng có hạn.',
      cover_url: '/img/milk.svg',
      starts_at: iso(now - HOUR),
      ends_at: iso(now + 2 * HOUR + 14 * 60_000 + 37_000),
      items: [
        item('sua-aptamil-profutura-1-800g', 'Lon', { qty_limit: 20, sold_qty: 14 }),
        item('sua-nuoc-meiji-180ml', 'Hộp', { qty_limit: 20, sold_qty: 8 }),
        item('sua-nuoc-meiji-180ml', 'Lốc', { qty_limit: 15, sold_qty: 3 }),
      ],
    },
    {
      id: 2,
      slug: 'tuan-le-sua-nhat',
      name: 'Tuần lễ Sữa Nhật',
      type: 'ITEM_PRICE',
      description: 'Giảm giá sữa bột Nhật (Meiji, Morinaga), tặng bình nước khi mua thùng.',
      cover_url: '/img/milk-2.svg',
      starts_at: iso(now - 24 * HOUR),
      ends_at: iso(now + 20 * 24 * HOUR),
      items: [
        item('sua-meiji-so-0-800g', 'Thùng', { gift: { unit_id: 0, name: 'Bình nước', qty: 1 } }),
        item('sua-meiji-so-9-800g', 'Lon'),
        item('sua-morinaga-hagukumi-so-1-850g', 'Lon'),
      ],
    },
    {
      id: 3,
      slug: 'mua-2-bim-tang-khan-uot',
      name: 'Mua 2 bịch bỉm tặng 1 gói khăn ướt',
      type: 'GIFT',
      description: 'Áp dụng Merries, Bobby, Huggies. Quà tặng được thêm khi shop xác nhận đơn.',
      cover_url: '/img/diaper.svg',
      starts_at: iso(now - 24 * HOUR),
      ends_at: iso(now + 14 * 24 * HOUR),
      items: [
        item('bim-merries-quan-m58', 'Combo 2 Bịch', { gift: { unit_id: 0, name: 'Khăn ướt 80 tờ', qty: 1 } }),
        item('bim-bobby-so-sinh-nb70', 'Bịch', { gift: { unit_id: 0, name: 'Khăn ướt 80 tờ', qty: 1 } }),
      ],
    },
    {
      id: 4,
      slug: 'combo-thung-tiet-kiem',
      name: 'Combo thùng tiết kiệm',
      type: 'BUNDLE',
      description: 'Mua theo thùng/lốc rẻ hơn mua lẻ.',
      cover_url: '/img/box.svg',
      starts_at: iso(now - 24 * HOUR),
      ends_at: iso(now + 60 * 24 * HOUR),
      items: [item('sua-meiji-so-0-800g', 'Thùng'), item('sua-nuoc-meiji-180ml', 'Thùng')],
    },
  ]
}

export function vouchers(): S['VoucherPublic'][] {
  return [
    { code: 'MOI50', name: 'Khách mới đặt online', kind: 'AMOUNT', value: 50000, max_discount: null, min_order: 800000, remaining: 38, ends_at: iso(now + 25 * 24 * HOUR) },
    { code: 'GIAM10', name: 'Giảm 10% đơn từ 300K', kind: 'PERCENT', value: 10, max_discount: 100000, min_order: 300000, remaining: null, ends_at: iso(now + 25 * 24 * HOUR) },
    { code: 'FREESHIP', name: 'Miễn phí giao nội thành', kind: 'FREESHIP', value: 0, max_discount: null, min_order: 500000, remaining: null, ends_at: iso(now + 25 * 24 * HOUR) },
  ]
}

export type VoucherCheck = { ok: true; discount: number; free_shipping: boolean } | { ok: false; reason: string; message: string }
export function validateVoucher(code: string, items: { unit_id?: number; qty?: number }[]): VoucherCheck {
  storeProducts()
  const v = vouchers().find((x) => x.code === code.trim().toUpperCase())
  if (!v) return { ok: false, reason: 'INVALID', message: 'Mã giảm giá không tồn tại' }
  if (Date.parse(v.ends_at!) < Date.now()) return { ok: false, reason: 'EXPIRED', message: 'Mã đã hết hạn' }
  if (v.remaining === 0) return { ok: false, reason: 'USED_UP', message: 'Mã đã hết lượt' }
  const sub = items.reduce((n, i) => n + (unitIndex.get(i.unit_id ?? 0)?.price ?? 0) * (i.qty ?? 0), 0)
  if (sub < (v.min_order ?? 0)) return { ok: false, reason: 'MIN_ORDER', message: `Đơn tối thiểu ${v.min_order}đ để dùng mã này` }
  if (v.kind === 'FREESHIP') return { ok: true, discount: 0, free_shipping: true }
  const raw = v.kind === 'PERCENT' ? Math.floor((sub * (v.value ?? 0)) / 100) : (v.value ?? 0)
  return { ok: true, discount: Math.min(raw, v.max_discount ?? raw, sub), free_shipping: false }
}

// ---------------- Blog ----------------
const CATS = {
  'chon-sua': 'Chọn sữa',
  'chon-bim': 'Chọn bỉm',
  'an-dam': 'Ăn dặm',
  'me-bau': 'Mẹ bầu & sau sinh',
  'suc-khoe-be': 'Sức khỏe bé',
} as const

interface Draft {
  slug: string
  title: string
  cat: keyof typeof CATS
  minutes: number
  daysAgo: number
  excerpt: string
  sections: { h: string; p: string[] }[]
  products: string[]
}

const DRAFTS: Draft[] = [
  {
    slug: 'cach-chon-sua-cong-thuc-cho-be-so-sinh',
    title: 'Cách chọn sữa công thức cho bé sơ sinh: 5 điều mẹ cần biết',
    cat: 'chon-sua',
    minutes: 6,
    daysAgo: 4,
    excerpt: 'Đạm, tỷ lệ whey/casein, HMO và cách đổi sữa an toàn cho bé dưới 6 tháng.',
    sections: [
      { h: 'Sữa theo độ tuổi', p: ['Mỗi giai đoạn bé cần hàm lượng đạm và khoáng khác nhau, vì vậy hãy chọn đúng số sữa theo tháng tuổi ghi trên lon.', 'Với bé 0-6 tháng, ưu tiên công thức gần với sữa mẹ, dễ tiêu hóa.'] },
      { h: 'Thành phần cần chú ý', p: ['Xem tỷ lệ whey/casein, HMO, DHA/ARA và nguồn gốc nguyên liệu. Tránh chọn chỉ theo quảng cáo.'] },
      { h: 'Đổi sữa thế nào cho an toàn', p: ['Đổi dần trong 5-7 ngày: trộn tỷ lệ sữa mới tăng dần và theo dõi phân, da, cân nặng của bé.'] },
    ],
    products: ['sua-meiji-so-0-800g', 'sua-aptamil-profutura-1-800g', 'sua-morinaga-hagukumi-so-1-850g'],
  },
  {
    slug: 'bang-size-bim-theo-can-nang',
    title: 'Bảng size bỉm theo cân nặng: Merries, Moony, Bobby, Huggies',
    cat: 'chon-bim',
    minutes: 4,
    daysAgo: 9,
    excerpt: 'NB, S, M, L, XL tương ứng bao nhiêu kg và khi nào cần lên size.',
    sections: [
      { h: 'Bảng size cơ bản', p: ['NB dưới 5kg, S 4-8kg, M 6-11kg, L 9-14kg, XL trên 12kg. Mỗi hãng chênh lệch nhỏ.'] },
      { h: 'Khi nào cần lên size', p: ['Bỉm để lại vết hằn đỏ, hay tràn hoặc khó dán là dấu hiệu bé đã cần size lớn hơn.'] },
    ],
    products: ['bim-merries-quan-m58', 'bim-huggies-dan-l68', 'bim-bobby-so-sinh-nb70'],
  },
  {
    slug: 'thuc-don-an-dam-tuan-dau-cho-be-6-thang',
    title: 'Thực đơn ăn dặm tuần đầu cho bé 6 tháng',
    cat: 'an-dam',
    minutes: 8,
    daysAgo: 15,
    excerpt: 'Bắt đầu với bột loãng, một loại thực phẩm mới mỗi 3 ngày.',
    sections: [
      { h: 'Nguyên tắc tuần đầu', p: ['Cho bé làm quen từng loại, độ loãng 1:10, mỗi lần 1-2 muỗng cà phê.'] },
      { h: 'Gợi ý thực đơn 7 ngày', p: ['Ngày 1-3 bột gạo, ngày 4-6 thêm rau củ nghiền, ngày 7 thử đạm mềm. Quan sát dị ứng sau mỗi lần ăn.'] },
    ],
    products: ['sua-meiji-so-9-800g'],
  },
  {
    slug: 'doc-han-su-dung-va-so-lo-tren-lon-sua',
    title: 'Đọc hạn sử dụng và số lô trên lon sữa Nhật, Úc, Âu',
    cat: 'chon-sua',
    minutes: 5,
    daysAgo: 21,
    excerpt: 'Cách đọc HSD, số lô và dấu hiệu lon sữa còn mới.',
    sections: [
      { h: 'Vị trí in HSD', p: ['Thường ở đáy lon hoặc cạnh nắp. Định dạng ngày khác nhau theo hãng.'] },
      { h: 'Vì sao nên chọn date xa', p: ['Sữa mở nắp dùng được khoảng 4 tuần, nên chọn lon còn hạn dài để dùng hết an toàn.'] },
    ],
    products: ['sua-meiji-so-0-800g', 'sua-meiji-so-9-800g'],
  },
  {
    slug: 'be-bi-tao-bon-khi-uong-sua-cong-thuc',
    title: 'Bé bị táo bón khi uống sữa công thức: nguyên nhân và cách xử lý',
    cat: 'suc-khoe-be',
    minutes: 5,
    daysAgo: 30,
    excerpt: 'Pha sữa đúng tỷ lệ, bổ sung nước và khi nào cần gặp bác sĩ.',
    sections: [
      { h: 'Nguyên nhân thường gặp', p: ['Pha sữa quá đặc, thay đổi sữa đột ngột hoặc thiếu nước là nguyên nhân hay gặp.'] },
      { h: 'Khi nào cần đi khám', p: ['Bé quấy khóc nhiều, bụng chướng, phân có máu hoặc táo bón kéo dài hơn 3 ngày.'] },
    ],
    products: ['sua-morinaga-hagukumi-so-1-850g'],
  },
]

const sectionId = (i: number) => `muc-${i + 1}`

function build(d: Draft): S['Post'] {
  const prods = storeProducts()
  return {
    slug: d.slug,
    title: d.title,
    excerpt: d.excerpt,
    cover_url: d.cat === 'chon-bim' ? '/img/diaper.svg' : d.cat === 'an-dam' ? '/img/food.svg' : '/img/milk.svg',
    category: { slug: d.cat, name: CATS[d.cat] },
    reading_minutes: d.minutes,
    published_at: iso(now - d.daysAgo * 24 * HOUR),
    html: d.sections.map((s, i) => `<h2 id="${sectionId(i)}">${i + 1}. ${s.h}</h2>${s.p.map((t) => `<p>${t}</p>`).join('')}`).join(''),
    toc: d.sections.map((s, i) => ({ id: sectionId(i), text: `${i + 1}. ${s.h}` })),
    products: d.products.map((sl) => prods.find((p) => p.slug === sl)!).filter(Boolean),
    seo_title: d.title,
    seo_description: d.excerpt,
    status: 'PUBLISHED',
  }
}

export const postCategories = () => Object.entries(CATS).map(([slug, name]) => ({ slug, name }))
export const postsAll = (): S['Post'][] => DRAFTS.map(build)
export function postSummaries(sp?: URLSearchParams) {
  const q = fold(sp?.get('q') ?? '')
  const cat = sp?.get('category')
  const rows = postsAll()
    .filter((p) => (!cat || p.category?.slug === cat) && (!q || fold(`${p.title} ${p.excerpt}`).includes(q)))
    .map(({ html: _h, toc: _t, products: _p, seo_title: _s, seo_description: _d, status: _st, ...sum }) => sum)
  return { items: rows, next_cursor: null }
}

/** Tương đương GET /store/home. */
export function homePayload() {
  const all = storeProducts()
  const flash = promotions().find((p) => p.type === 'FLASH_SALE') ?? null
  return {
    hero_banners: [
      { id: 1, title: 'Tuần lễ Sữa Nhật', subtitle: 'Giảm đến 8% + quà tặng', image_url: '/img/milk.svg', link_url: '/khuyen-mai/tuan-le-sua-nhat', placement: 'HOME_HERO' as const, starts_at: null, ends_at: iso(now + 20 * 24 * HOUR) },
    ],
    flash_sale: flash,
    combos: all.filter((p) => (p.units?.length ?? 0) > 1).slice(0, 4),
    best_sellers: all.slice(0, 8),
    latest_posts: postSummaries().items.slice(0, 3),
  }
}

// ---------------- Trang tĩnh ----------------
const PAGES: Record<string, { title: string; html: string }> = {
  'gioi-thieu': {
    title: 'Về Sỹ Mai Shop',
    html: '<p>Sỹ Mai Shop là cửa hàng sữa, bỉm và đồ dùng mẹ &amp; bé chính hãng, phục vụ các gia đình trong khu vực nhiều năm qua. Chúng tôi chọn bán đúng hàng chính hãng, rõ nguồn gốc, ghi rõ lô và hạn sử dụng.</p>',
  },
  'doi-tra': { title: 'Chính sách đổi trả', html: '<p>Đổi trả trong 7 ngày nếu sản phẩm lỗi, móp méo hoặc giao sai hàng. Sản phẩm còn nguyên tem, chưa mở nắp. (Nội dung mẫu, chủ shop chốt số ngày chính thức.)</p>' },
  'giao-hang': { title: 'Chính sách giao hàng', html: '<p>Giao nội thành trong ngày. Phí ship báo sau khi shop xác nhận đơn. Có thể nhận trực tiếp tại cửa hàng.</p>' },
  'bao-mat': { title: 'Chính sách bảo mật', html: '<p>Chúng tôi chỉ dùng tên, số điện thoại và địa chỉ để xử lý đơn hàng và chăm sóc khách hàng, không chia sẻ cho bên thứ ba ngoài đơn vị vận chuyển.</p>' },
}
export function pageBySlug(slug: string) {
  const p = PAGES[slug]
  return p ? { slug, title: p.title, html: p.html, updated_at: iso(now - 30 * 24 * HOUR) } : null
}
export const pageSlugs = () => Object.keys(PAGES)

// ---------------- Loyalty ----------------
const TIERS = [
  { code: 'MEMBER', name: 'Thành viên', earn_multiplier: 1 },
  { code: 'SILVER', name: 'Bạc', earn_multiplier: 1 },
  { code: 'GOLD', name: 'Vàng', earn_multiplier: 1.2 },
  { code: 'DIAMOND', name: 'Kim cương', earn_multiplier: 1.5 },
] as const

const LOYALTY: Record<string, S['LoyaltyAccount']> = {
  '0912345678': {
    customer_id: 152,
    name: 'Chị Hoa',
    tier: TIERS[2],
    points_balance: 1240,
    points_value: 124000,
    spend_12m: 18450000,
    next_tier: { name: 'Kim cương', remaining_spend: 6550000 },
    expiring_soon: { points: 200, date: '2027-01-31' },
    recent: [
      { type: 'EARN', points: 247, order_code: 'SM2701050012', created_at: '2027-01-05T03:00:00Z' },
      { type: 'REDEEM', points: -500, order_code: 'SM2701020004', created_at: '2027-01-02T03:00:00Z' },
      { type: 'MIGRATE', points: 1493, order_code: null, created_at: '2026-12-27T03:00:00Z' },
    ],
  },
  '0987654321': {
    customer_id: 153,
    name: 'Anh Minh',
    tier: TIERS[1],
    points_balance: 235,
    points_value: 23500,
    spend_12m: 2350000,
    next_tier: { name: 'Vàng', remaining_spend: 7650000 },
    expiring_soon: null,
    recent: [{ type: 'EARN', points: 235, order_code: 'SM2612010003', created_at: '2026-12-01T03:00:00Z' }],
  },
}

export type LoyaltyResult = { ok: true; account: S['LoyaltyAccount'] & { redeem_token: string } } | { ok: false }
/** Mock: SĐT demo + mã đơn bất kỳ bắt đầu bằng SM. */
export function loyaltyLookup(phone: string, orderCode: string): LoyaltyResult {
  const acc = LOYALTY[phone.replace(/\s/g, '')]
  if (!acc || !/^SM\d{6,}/.test(orderCode.trim().toUpperCase())) return { ok: false }
  return { ok: true, account: { ...acc, redeem_token: `rt.${acc.customer_id}.${acc.points_balance}.${Date.now()}` } }
}
/** Điểm tối đa dùng được theo redeem_token (đã trừ trần 50% đơn; 1 điểm = 100đ). */
export function redeemLimit(token: string | undefined, orderTotal: number): number {
  const m = token?.match(/^rt\.\d+\.(\d+)\./)
  if (!m) return 0
  return Math.min(Number(m[1]), Math.floor((orderTotal * 0.5) / 100))
}


