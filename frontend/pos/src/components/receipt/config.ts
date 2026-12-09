/**
 * Thông tin in trên hóa đơn. TODO(chủ shop): thay địa chỉ, hotline và 2 liên kết QR bằng giá trị thật
 * (sau này đọc từ GET /settings). QR Zalo/Messenger sinh ở client từ 2 URL này.
 */
export const SHOP_RECEIPT = {
  name: 'SỸ MAI SHOP',
  tagline: 'Sữa – Bỉm – Mẹ & Bé',
  address: '[ĐỊA CHỈ SHOP]',
  hotline: '[SĐT SHOP]',
  zaloUrl: 'https://zalo.me/symaishop',
  messengerUrl: 'https://m.me/symaishop',
  footer: 'Quét để đặt hàng lần sau',
  /** Trang vòng quay (chủ shop đổi khi đổi tên miền); chỉ in khi có chương trình WHEEL đang chạy. */
  wheelUrl: 'https://shop.symaishop.vn/vong-quay',
  thanks: 'Cảm ơn mẹ & bé! ♥',
} as const

export type PaperSize = 'K80' | 'K58'

/** Bề rộng vùng in (mm) theo wireframe: K80 → 72mm, K58 → 48mm. */
export const PAPER: Record<PaperSize, { pageMm: number; bodyMm: number; qrPx: number }> = {
  K80: { pageMm: 80, bodyMm: 72, qrPx: 72 },
  K58: { pageMm: 58, bodyMm: 48, qrPx: 56 },
}
