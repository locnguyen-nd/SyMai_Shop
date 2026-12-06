/** Tiền VND là số nguyên: 1560000 -> "1.560.000đ" (không phụ thuộc ICU của runtime). */
export function formatVND(n: number): string {
  return `${Math.round(n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, '.')}đ`
}

/** SĐT di động VN (khớp pattern openapi: ^(0|\+?84)[35789][0-9]{8}$), bỏ dấu cách/chấm/gạch. */
export function normalizePhone(raw: string): string {
  return raw.replace(/[\s.\-()]/g, '')
}
export function isValidVnPhone(raw: string): boolean {
  return /^(0|\+?84)[35789][0-9]{8}$/.test(normalizePhone(raw))
}

export const AGE_LABELS: Record<string, string> = {
  '0_6M': '0-6M',
  '6_12M': '6-12M',
  '1_3Y': '1-3Y',
  '3Y_PLUS': '3Y+',
}
export const AGE_LONG: Record<string, string> = {
  '0_6M': '0-6 tháng',
  '6_12M': '6-12 tháng',
  '1_3Y': '1-3 tuổi',
  '3Y_PLUS': 'Trên 3 tuổi',
}
export const CATEGORIES = [
  { slug: 'sua-bot', name: 'Sữa bột' },
  { slug: 'bim-ta', name: 'Bỉm/Tã' },
  { slug: 'sua-nuoc', name: 'Sữa nước' },
  { slug: 'an-dam', name: 'Ăn dặm' },
] as const

export const DIAPER_SIZES = ['NB', 'S', 'M', 'L', 'XL', 'XXL', 'XXXL']

/** srcset cho ảnh R2/WebP (400w/800w); SVG nội bộ không cần. */
export function imgSrcSet(url: string): string | undefined {
  if (!url || url.endsWith('.svg') || url.startsWith('data:')) return undefined
  const sep = url.includes('?') ? '&' : '?'
  return `${url}${sep}w=400 400w, ${url}${sep}w=800 800w`
}

const TZ = 'Asia/Ho_Chi_Minh'
export const formatDate = (iso: string) => new Date(iso).toLocaleDateString('vi-VN', { timeZone: TZ, day: '2-digit', month: '2-digit', year: 'numeric' })
export const formatDateShort = (iso: string) => new Date(iso).toLocaleDateString('vi-VN', { timeZone: TZ, day: '2-digit', month: '2-digit' })

export const PROMO_TYPE: Record<string, { label: string; tab: 'sale' | 'gift' | 'combo' }> = {
  ITEM_PRICE: { label: 'Giảm giá', tab: 'sale' },
  FLASH_SALE: { label: 'Flash sale', tab: 'sale' },
  GIFT: { label: 'Quà tặng', tab: 'gift' },
  BUNDLE: { label: 'Combo', tab: 'combo' },
}

/** Mô tả ngắn voucher: "50K" / "10%" / "Freeship". */
export function voucherBadge(v: { kind?: string; value?: number }): string {
  if (v.kind === 'FREESHIP') return 'Freeship'
  if (v.kind === 'PERCENT') return `${v.value}%`
  const k = (v.value ?? 0) / 1000
  return `${k}K`
}
export const compactVND = (n: number) => (n >= 1000 && n % 1000 === 0 ? `${n / 1000}K` : formatVND(n))
