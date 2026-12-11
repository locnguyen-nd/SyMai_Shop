/**
 * Màu chủ đạo (setting `brand_color`, MỘT màu cho cả storefront và POS/quản trị).
 * Từ 1 mã hex sinh bảng `--color-brand-*` mà Tailwind đang dùng (50..800). Không phụ thuộc DOM/React.
 */
export const DEFAULT_BRAND = '#d92b2d' // đỏ logo Sỹ Mai
export const BRAND_STORAGE_KEY = 'symai-brand'
export const BRAND_PRESETS = [
  { name: 'Đỏ logo', hex: '#d92b2d' },
  { name: 'Hồng', hex: '#be185d' },
  { name: 'Cam', hex: '#c2410c' },
  { name: 'Xanh dương', hex: '#1d4ed8' },
  { name: 'Xanh lá', hex: '#15803d' },
  { name: 'Tím', hex: '#7e22ce' },
] as const

const HEX = /^#[0-9a-f]{6}$/i
export const isBrandHex = (v: unknown): v is string => typeof v === 'string' && HEX.test(v)
export const normalizeBrand = (v: unknown): string => (isBrandHex(v) ? v.toLowerCase() : DEFAULT_BRAND)

type RGB = [number, number, number]
const toRgb = (h: string): RGB => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)) as RGB
const toHex = (c: RGB) => '#' + c.map((n) => Math.round(Math.max(0, Math.min(255, n))).toString(16).padStart(2, '0')).join('')
const mix = (a: RGB, b: RGB, t: number): RGB => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t]
const lin = (n: number) => ((n /= 255) <= 0.03928 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4)
const lum = (c: RGB) => 0.2126 * lin(c[0]) + 0.7152 * lin(c[1]) + 0.0722 * lin(c[2])
/** Tỷ lệ tương phản WCAG của màu so với nền trắng. */
export const contrastOnWhite = (c: RGB) => 1.05 / (lum(c) + 0.05)

const WHITE: RGB = [255, 255, 255]
const BLACK: RGB = [0, 0, 0]

export type BrandPalette = Record<'50' | '100' | '300' | '400' | '600' | '700' | '800', string>

/** `700` là màu chính của nút/chữ nhấn: tự tối dần cho tới khi chữ trắng trên nền này đạt tương phản 4.5:1. */
export function brandPalette(hex: unknown): BrandPalette {
  let base = toRgb(normalizeBrand(hex))
  for (let i = 0; i < 20 && contrastOnWhite(base) < 4.5; i++) base = mix(base, BLACK, 0.06)
  return {
    '50': toHex(mix(base, WHITE, 0.94)),
    '100': toHex(mix(base, WHITE, 0.88)),
    '300': toHex(mix(base, WHITE, 0.55)),
    '400': toHex(mix(base, WHITE, 0.3)),
    '600': toHex(mix(base, WHITE, 0.12)),
    '700': toHex(base),
    '800': toHex(mix(base, BLACK, 0.2)),
  }
}

/** Khối CSS ghi đè biến theme (`html:root` thắng `:root` của @theme). */
export function brandCss(hex: unknown): string {
  const p = brandPalette(hex)
  return 'html:root{' + (Object.keys(p) as (keyof BrandPalette)[]).map((k) => `--color-brand-${k}:${p[k]}`).join(';') + '}'
}

/** Áp màu lên trang đang chạy (trình duyệt): biến CSS + meta theme-color. */
export function applyBrand(hex: unknown): void {
  if (typeof document === 'undefined') return
  const p = brandPalette(hex)
  const root = document.documentElement
  ;(Object.keys(p) as (keyof BrandPalette)[]).forEach((k) => root.style.setProperty(`--color-brand-${k}`, p[k]))
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', p['700'])
}
