/**
 * Thư viện icon nhãn: SVG 24x24, nét 2px (spec 7.1.1). Thêm icon mới = thêm 1 dòng ở đây
 * (đồng thời backend `label-icons` phải biết khóa). Tên hiển thị tiếng Việt cho picker.
 */
export const LABEL_ICONS = {
  'calendar-check': { name: 'Date xa', d: 'M3 5h18v16H3zM8 3v4M16 3v4M3 10h18M9 16l2 2 4-4' },
  gift: { name: 'Quà tặng', d: 'M3 8h18v4H3zM12 8v13M5 12v9h14v-9M12 8H8a2.5 2.5 0 1 1 0-5c2.5 0 4 5 4 5zM12 8h4a2.5 2.5 0 1 0 0-5c-2.5 0-4 5-4 5z' },
  package: { name: 'Giá thùng', d: 'M21 8 12 3 3 8v8l9 5 9-5zM3 8l9 5 9-5M12 13v8' },
  zap: { name: 'Chớp nhoáng', d: 'M13 2 4 14h7l-1 8 9-12h-7z' },
  star: { name: 'Ngôi sao', d: 'M12 3l2.8 5.7 6.2.9-4.5 4.4 1.1 6.2L12 17.3 6.4 20.2l1.1-6.2L3 9.6l6.2-.9z' },
  heart: { name: 'Yêu thích', d: 'M12 21s-8-5.2-8-11a4.5 4.5 0 0 1 8-2.8A4.5 4.5 0 0 1 20 10c0 5.8-8 11-8 11z' },
  truck: { name: 'Giao nhanh', d: 'M2 6h11v10H2zM13 9h4l4 4v3h-8zM6 19a1.5 1.5 0 1 0 0-.01M17 19a1.5 1.5 0 1 0 0-.01' },
  shield: { name: 'Chính hãng', d: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z' },
  tag: { name: 'Nhãn giá', d: 'M3 12V3h9l9 9-9 9zM7.5 7.5h.01' },
  percent: { name: 'Giảm giá', d: 'M19 5 5 19M7 9a2 2 0 1 0 0-.01M17 17a2 2 0 1 0 0-.01' },
  clock: { name: 'Giờ vàng', d: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2' },
  flame: { name: 'Bán chạy', d: 'M12 22c4 0 7-3 7-7 0-3-2-5-3-7-1 2-2 3-3 3 0-4-1-7-4-9 0 4-4 6-4 12 0 4 3 8 7 8z' },
  sparkles: { name: 'Mới về', d: 'M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8z' },
  leaf: { name: 'Thiên nhiên', d: 'M20 4C10 4 4 9 4 16c0 2 .5 3 1 4 1-5 4-9 9-11-4 3-6 6-7 11 8 1 13-4 13-16z' },
  droplet: { name: 'Dạng nước', d: 'M12 3s7 7.5 7 12a7 7 0 0 1-14 0c0-4.5 7-12 7-12z' },
  baby: { name: 'Cho bé', d: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM5 21c0-4 3-6 7-6s7 2 7 6M10.5 7.5h.01M13.5 7.5h.01' },
  smile: { name: 'Hài lòng', d: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM8 14s1.5 2 4 2 4-2 4-2M9 9h.01M15 9h.01' },
  award: { name: 'Giải thưởng', d: 'M12 15a6 6 0 1 0 0-12 6 6 0 0 0 0 12zM8.5 14 7 22l5-3 5 3-1.5-8' },
  crown: { name: 'Cao cấp', d: 'M3 18h18M4 8l4 4 4-7 4 7 4-4-2 10H6z' },
  box: { name: 'Hộp quà', d: 'M4 8h16v13H4zM2 4h20v4H2zM10 12h4' },
  bag: { name: 'Túi mua sắm', d: 'M5 8h14l1 13H4zM9 8V6a3 3 0 0 1 6 0v2' },
  'thumbs-up': { name: 'Được chọn nhiều', d: 'M7 11v10H3V11zM7 11l4-8c2 0 3 1 3 3v4h5.5a2 2 0 0 1 2 2.3l-1.2 7a2 2 0 0 1-2 1.7H7' },
  snowflake: { name: 'Bảo quản lạnh', d: 'M12 2v20M4.9 7l14.2 10M19.1 7 4.9 17M9 4l3 2 3-2M9 20l3-2 3 2' },
  sun: { name: 'Tránh nắng', d: 'M12 17a5 5 0 1 0 0-10 5 5 0 0 0 0 10zM12 1v2M12 21v2M4.2 4.2l1.4 1.4M18.4 18.4l1.4 1.4M1 12h2M21 12h2M4.2 19.8l1.4-1.4M18.4 5.6l1.4-1.4' },
  bell: { name: 'Sắp về', d: 'M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9zM10 21a2 2 0 0 0 4 0' },
} as const

export type LabelIconKey = keyof typeof LABEL_ICONS
export const LABEL_ICON_KEYS = Object.keys(LABEL_ICONS) as LabelIconKey[]
export const isKnownIcon = (k: string | undefined): k is LabelIconKey => !!k && k in LABEL_ICONS
/** Khóa lạ → icon "tag" để không vỡ card. */
export const iconPath = (k: string | undefined) => (isKnownIcon(k) ? LABEL_ICONS[k].d : LABEL_ICONS.tag.d)
