/** Slide carousel trang chủ: gom mọi chương trình đang chạy (banner, khuyến mãi, vòng quay/quay số) về một dạng. */
export interface Slide {
  key: string
  image: string | null
  title: string
  subtitle: string | null
  href: string
  badge: string | null
}

interface BannerLike { id?: number; title?: string; subtitle?: string | null; image_url?: string | null; link_url?: string | null; ends_at?: string | null }
interface PromoLike { id?: number; slug?: string; name?: string; description?: string | null; cover_url?: string | null; ends_at?: string }
interface CampaignLike { id: number; kind: 'WHEEL' | 'NUMBER'; name: string; intro: string | null; banner_url: string | null; ends_at: string }

export const MAX_SLIDES = 6

export function buildSlides(
  src: { banners: BannerLike[]; promotions: PromoLike[]; campaigns: CampaignLike[] },
  now = new Date(),
  fmt: (iso: string) => string = (s) => s.slice(0, 10),
): Slide[] {
  const live = (end?: string | null) => !end || new Date(end).getTime() > now.getTime()
  const out: Slide[] = []
  const seen = new Set<string>()
  const push = (s: Slide) => {
    // bỏ trùng theo đích đến + ảnh để một chương trình không chiếm 2 slide
    const id = `${s.href}|${s.image ?? ''}`
    if (seen.has(id) || seen.has(`${s.href}|`)) return
    seen.add(id)
    out.push(s)
  }
  for (const b of src.banners) {
    if (!live(b.ends_at)) continue
    push({ key: `b${b.id}`, image: b.image_url || null, title: b.title ?? '', subtitle: b.subtitle ?? null, href: b.link_url || '/khuyen-mai', badge: b.ends_at ? `Đến hết ${fmt(b.ends_at)}` : null })
  }
  for (const c of src.campaigns) {
    if (!live(c.ends_at)) continue
    push({
      key: `c${c.id}`,
      image: c.banner_url,
      title: c.name,
      subtitle: c.intro,
      href: c.kind === 'WHEEL' ? '/vong-quay' : '/lay-so',
      badge: c.kind === 'WHEEL' ? 'Vòng quay may mắn' : 'Quay số trúng thưởng',
    })
  }
  for (const p of src.promotions) {
    if (!live(p.ends_at)) continue
    push({ key: `p${p.id ?? p.slug}`, image: p.cover_url ?? null, title: p.name ?? '', subtitle: p.description ?? null, href: `/khuyen-mai/${p.slug}`, badge: p.ends_at ? `Đến hết ${fmt(p.ends_at)}` : null })
  }
  return out.slice(0, MAX_SLIDES)
}
