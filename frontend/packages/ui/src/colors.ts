/**
 * Bảng màu nhãn (spec storefront-review 7.1.2): chỉ chọn từ token, không nhập mã màu tự do.
 * `fg` = màu nét icon (đạt tương phản ≥ 4.5:1 trên nền trắng), `bg` = nền nhạt dùng cho chip/xem trước.
 */
export const LABEL_COLORS = {
  mint: { name: 'Xanh bạc hà', fg: '#047857', bg: '#d1fae5' },
  brand: { name: 'Hồng thương hiệu', fg: '#be185d', bg: '#fce7f3' },
  amber: { name: 'Hổ phách', fg: '#b45309', bg: '#fef3c7' },
  rose: { name: 'Đỏ hồng', fg: '#e11d48', bg: '#ffe4e6' },
  sky: { name: 'Xanh trời', fg: '#0369a1', bg: '#e0f2fe' },
  violet: { name: 'Tím', fg: '#6d28d9', bg: '#ede9fe' },
  slate: { name: 'Xám đá', fg: '#475569', bg: '#e2e8f0' },
} as const

export type LabelColorKey = keyof typeof LABEL_COLORS
export const LABEL_COLOR_KEYS = Object.keys(LABEL_COLORS) as LabelColorKey[]

/** Khóa lạ → brand, để card không vỡ. */
export const colorOf = (key: string | undefined) => LABEL_COLORS[(key as LabelColorKey) ?? 'brand'] ?? LABEL_COLORS.brand
