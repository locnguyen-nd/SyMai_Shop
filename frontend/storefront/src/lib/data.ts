/**
 * Lấy dữ liệu lúc BUILD/SSR (chỉ import từ frontmatter .astro, không vào bundle client).
 * - Có PUBLIC_API_URL: gọi API thật qua @symai/api.
 * - Không có: đọc thẳng dữ liệu mock thuần (packages/api/src/mock/store-data.ts, không cần MSW/backend)
 *   → `astro build` chạy được khi chưa có backend.
 */
import { createApiClient, createCampaignApi, unwrap } from '@symai/api'
import type { GiftPromoPublic, PublicCampaign, Schemas } from '@symai/api'
import type { Facets, Flash, Label, Product } from './types'
import { DEFAULT_BRAND, normalizeBrand } from '../../../packages/ui/src/brand'

export type Promotion = Schemas['Promotion']
export type Voucher = Schemas['VoucherPublic']
export type PostSummary = Schemas['PostSummary']
export type Banner = Schemas['Banner']
export interface Post extends Omit<Schemas['Post'], 'products'> {
  products: Product[]
}

type Raw = Record<string, unknown>

function normalizeFlash(f: Raw | null | undefined): Flash | null {
  if (!f || !f.ends_at) return null
  return {
    ends_at: String(f.ends_at),
    sold_qty: Number(f.sold_qty ?? 0),
    qty_limit: Number(f.qty_limit ?? 0),
    server_now: String(f.server_now ?? new Date().toISOString()),
  }
}

function normalizeGiftPromos(v: unknown): GiftPromoPublic[] {
  if (!Array.isArray(v)) return []
  return (v as Raw[]).map((g) => ({
    promotion_id: Number(g.promotion_id),
    name: String(g.name ?? ''),
    summary: String(g.summary ?? ''),
    gifts: ((g.gifts as Raw[] | undefined) ?? []).map((x) => ({ name: String(x.name ?? ''), qty: Number(x.qty ?? 1), image_url: (x.image_url as string | null) ?? null })),
    ends_at: (g.ends_at as string | null) ?? null,
  }))
}

function normalize(p: Raw): Product {
  const units = (p.units as Raw[] | undefined) ?? []
  const image = (p.image as string) || ((p.images as string[] | undefined)?.[0] ?? '/img/box.svg')
  return {
    slug: String(p.slug),
    name: String(p.name),
    brand: String(p.brand ?? ''),
    size_label: (p.size_label as string | null) ?? null,
    age_ranges: (p.age_ranges as string[] | undefined) ?? [],
    tags: (p.tags as string[] | undefined) ?? [],
    image,
    images: (p.images as string[] | undefined)?.length ? (p.images as string[]) : [image],
    description: (p.description as string | null) ?? null,
    units: units.map((u) => ({
      unit_id: Number(u.unit_id),
      name: String(u.name),
      price: Number(u.price),
      compare_at_price: (u.compare_at_price as number | null) ?? null,
      in_stock: u.in_stock !== false,
    })),
    far_expiry_label: (p.far_expiry_label as string | null) ?? null,
    labels: ((p.labels as Raw[] | undefined) ?? []).map((l) => ({
      code: String(l.code),
      name: String(l.name),
      description: (l.description as string | null) ?? null,
      icon_key: String(l.icon_key ?? ''),
      color_key: (l.color_key as Label['color_key']) ?? 'brand',
    })),
    flash: normalizeFlash(p.flash as Raw | null | undefined),
    gift_promos: normalizeGiftPromos(p.gift_promos),
  }
}

const apiUrl = import.meta.env.PUBLIC_API_URL
const api = apiUrl ? createApiClient({ baseUrl: apiUrl }) : null

export async function fetchCatalog(): Promise<{ items: Product[]; facets: Facets }> {
  if (!api) {
    const { catalogQuery } = await import('../../../packages/api/src/mock/store-data')
    const r = catalogQuery(new URLSearchParams())
    return { items: r.items.map((x) => normalize(x as Raw)), facets: r.facets as Facets }
  }
  const items: Product[] = []
  let facets: Facets = { brands: [], sizes: [] }
  let cursor: string | undefined
  do {
    const r = await unwrap(api.GET('/store/catalog', { params: { query: { limit: 200, cursor } } }))
    items.push(...(r.items ?? []).map((x) => normalize(x as Raw)))
    if (!cursor) facets = { brands: (r.facets?.brands ?? []) as Facets['brands'], sizes: r.facets?.sizes ?? [] }
    cursor = r.next_cursor ?? undefined
  } while (cursor)
  return { items, facets }
}

const MOCK = () => import('../../../packages/api/src/mock/store-content')

export async function fetchHome() {
  if (!api) {
    const r = (await MOCK()).homePayload()
    return {
      banners: [...r.hero_banners, ...((r as { strip_banners?: unknown[] }).strip_banners ?? [])] as Banner[],
      categoryBanners: [] as Banner[],
      flash: r.flash_sale as Promotion | null,
      combos: r.combos.map((x) => normalize(x as Raw)),
      bestSellers: r.best_sellers.map((x) => normalize(x as Raw)),
      posts: r.latest_posts as PostSummary[],
    }
  }
  const r = await unwrap(api.GET('/store/home'))
  return {
    banners: [...(r.hero_banners ?? []), ...((r as { strip_banners?: unknown[] }).strip_banners ?? [])] as Banner[],
    categoryBanners: ((r as { category_banners?: unknown[] }).category_banners ?? []) as Banner[],
    flash: (r.flash_sale ?? null) as Promotion | null,
    combos: (r.combos ?? []).map((x) => normalize(x as Raw)),
    bestSellers: (r.best_sellers ?? []).map((x) => normalize(x as Raw)),
    posts: (r.latest_posts ?? []) as PostSummary[],
  }
}

export async function fetchPromotions(): Promise<{ promotions: Promotion[]; vouchers: Voucher[] }> {
  if (!api) {
    const m = await MOCK()
    return { promotions: m.promotions(), vouchers: m.vouchers() }
  }
  const r = await unwrap(api.GET('/store/promotions', { params: { query: {} } }))
  return { promotions: r.promotions ?? [], vouchers: r.vouchers ?? [] }
}

/** Chương trình vòng quay / quay số đang chạy (lỗi → rỗng, không làm hỏng build trang chủ). */
export async function fetchActiveCampaigns(): Promise<PublicCampaign[]> {
  try {
    if (!api) return []
    return (await createCampaignApi(api).active()).items ?? []
  } catch {
    return []
  }
}

export async function fetchPosts(): Promise<{ posts: PostSummary[]; categories: { slug: string; name: string }[] }> {
  const posts: PostSummary[] = []
  if (!api) {
    posts.push(...((await MOCK()).postSummaries().items as PostSummary[]))
  } else {
    // API giới hạn limit tối đa 50 nên phân trang theo cursor
    let cursor: string | undefined
    do {
      const r = await unwrap(api.GET('/store/posts', { params: { query: { limit: 50, cursor } } }))
      posts.push(...((r.items ?? []) as PostSummary[]))
      cursor = r.next_cursor ?? undefined
    } while (cursor)
  }
  const seen = new Map<string, string>()
  for (const p of posts) if (p.category?.slug) seen.set(p.category.slug, p.category.name ?? p.category.slug)
  return { posts, categories: [...seen].map(([slug, name]) => ({ slug, name })) }
}

export async function fetchPostSlugs(): Promise<Post[]> {
  const raw = !api ? (await MOCK()).postsAll() : await Promise.all((await fetchPosts()).posts.map((p) => unwrap(api.GET('/store/posts/{slug}', { params: { path: { slug: p.slug! } } }))))
  return raw.map((p) => ({ ...p, products: (p.products ?? []).map((x) => normalize(x as Raw)) }))
}

export async function fetchPage(slug: string): Promise<{ slug: string; title: string; html: string; updated_at?: string } | null> {
  if (!api) return (await MOCK()).pageBySlug(slug)
  try {
    const r = await unwrap(api.GET('/store/pages/{slug}', { params: { path: { slug } } }))
    return { slug, title: r.title ?? slug, html: r.html ?? '', updated_at: r.updated_at }
  } catch {
    return null
  }
}
export const PAGE_SLUGS = ['doi-tra', 'giao-hang', 'bao-mat']

let brandPromise: Promise<string> | null = null
/** Màu chủ đạo chủ shop chọn (settings.brand_color, đọc lúc build); lỗi/thiếu → màu logo mặc định. */
export function fetchBrandColor(): Promise<string> {
  brandPromise ??= (async () => {
    if (!apiUrl) return DEFAULT_BRAND
    try {
      const r = await fetch(`${apiUrl}/settings/public`, { signal: AbortSignal.timeout(8000) })
      return r.ok ? normalizeBrand(((await r.json()) as { brand_color?: string }).brand_color) : DEFAULT_BRAND
    } catch {
      return DEFAULT_BRAND
    }
  })()
  return brandPromise
}
