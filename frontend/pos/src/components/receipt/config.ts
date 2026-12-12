/** Thông tin in trên hóa đơn (bản in qua trình duyệt). Bản máy in nhiệt/ảnh/PDF do server vẽ từ settings shop_*. */
export const SHOP_RECEIPT = {
  name: 'SỸ MAI SHOP',
  tagline: 'Sữa – Bỉm – Mẹ & Bé',
  address: 'Thị Tứ Thọ Thành - Yên Thành - Nghệ An',
  hotline: '0965789728',
  websiteUrl: 'https://symaishop.com',
  zaloUrl: 'https://zalo.me/0965789728',
  messengerUrl: 'https://m.me/symaishop',
  footer: 'Quét mã đặt hàng lần sau',
  /** Trang vòng quay (chủ shop đổi khi đổi tên miền); chỉ in khi có chương trình WHEEL đang chạy. */
  wheelUrl: 'https://symaishop.com/vong-quay',
  thanks: 'Cảm ơn quý khách! Hẹn gặp lại mẹ & bé!',
} as const

export type PaperSize = 'K80' | 'K58'

/** Bề rộng vùng in (mm) theo wireframe: K80 → 72mm, K58 → 48mm. */
export const PAPER: Record<PaperSize, { pageMm: number; bodyMm: number; qrPx: number }> = {
  K80: { pageMm: 80, bodyMm: 72, qrPx: 72 },
  K58: { pageMm: 58, bodyMm: 48, qrPx: 56 },
}
