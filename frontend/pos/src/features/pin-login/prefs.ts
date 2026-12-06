/** Màn hình mặc định khi mở app (O-05), lưu theo người trong localStorage (mock cho PATCH /me/preferences). */
export type DefaultScreen = 'HOME' | 'POS' | 'RECEIVE' | 'STOCKTAKE' | 'WEB_ORDERS' | 'DASHBOARD'

export const SCREEN_LABEL: Record<DefaultScreen, string> = {
  HOME: 'Màn chính',
  POS: 'Bán hàng',
  RECEIVE: 'Nhập hàng',
  STOCKTAKE: 'Kiểm kho',
  WEB_ORDERS: 'Đơn web',
  DASHBOARD: 'Tổng quan',
}
export const SCREEN_PATH: Record<DefaultScreen, string> = {
  HOME: '/', POS: '/pos', RECEIVE: '/receipts', STOCKTAKE: '/stocktakes', WEB_ORDERS: '/orders', DASHBOARD: '/',
}
const key = (userId: number) => `symai.default_screen.${userId}`

export function getDefaultScreen(userId: number | undefined): DefaultScreen | null {
  if (userId == null || typeof localStorage === 'undefined') return null
  const v = localStorage.getItem(key(userId))
  return v && v in SCREEN_PATH ? (v as DefaultScreen) : null
}
export function setDefaultScreen(userId: number, s: DefaultScreen) {
  localStorage.setItem(key(userId), s)
}
/** Đường dẫn sau đăng nhập: ưu tiên màn đã chọn của người đó, không có thì dùng mặc định theo vai trò. */
export function landingFor(userId: number | undefined, fallback: string): string {
  const s = getDefaultScreen(userId)
  return s ? SCREEN_PATH[s] : fallback
}
