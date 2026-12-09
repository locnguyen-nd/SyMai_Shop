import type { IconName } from '../components/Icon'
import type { Permission } from '../auth/roles'

export interface NavItem {
  to: string
  label: string
  /** Nhãn ngắn cho menu đáy điện thoại. */
  short?: string
  icon: IconName
  perm: Permission
  /** Ứng viên cho menu đáy (< md), theo thứ tự ưu tiên. */
  bottom?: boolean
  /** Task trong plan sẽ hiện thực màn hình này. */
  task: string
}

/** Thứ tự theo design/project/AdminDashboard (sidebar) và AdminMobile (menu đáy). */
export const NAV: NavItem[] = [
  { to: '/', label: 'Tổng quan', icon: 'chart', perm: 'dashboard', bottom: true, task: 'F-02' },
  { to: '/pos', label: 'Bán hàng (POS)', short: 'Bán hàng', icon: 'pos', perm: 'pos', bottom: true, task: 'F-03' },
  { to: '/pos/returns', label: 'Đổi trả', icon: 'orders', perm: 'pos', task: 'F-03b' },
  { to: '/pos/shift', label: 'Ca làm việc', short: 'Ca', icon: 'bank', perm: 'pos', task: 'B-19' },
  { to: '/orders', label: 'Đơn hàng', icon: 'orders', perm: 'orders', bottom: true, task: 'F-05' },
  { to: '/products', label: 'Sản phẩm', icon: 'tag', perm: 'products', bottom: true, task: 'F-02' },
  { to: '/labels', label: 'Nhãn sản phẩm', short: 'Nhãn', icon: 'tag', perm: 'labels', task: 'S-02' },
  { to: '/receipts', label: 'Nhập hàng', icon: 'truck', perm: 'receipts', bottom: true, task: 'F-02' },
  { to: '/stocktakes', label: 'Kiểm kho', short: 'Kho', icon: 'box', perm: 'stocktake', bottom: true, task: 'F-11' },
  { to: '/customers', label: 'Khách hàng & công nợ', short: 'Khách', icon: 'users', perm: 'customers', task: 'F-05' },
  { to: '/suppliers', label: 'Nhà cung cấp', short: 'NCC', icon: 'factory', perm: 'suppliers', task: 'F-12' },
  { to: '/purchase-orders', label: 'Đặt hàng NCC', short: 'Đặt hàng', icon: 'truck', perm: 'purchaseOrders', task: 'O-15' },
  { to: '/cashbook', label: 'Sổ quỹ', icon: 'bank', perm: 'cashbook', task: 'O-13' },
  { to: '/unmatched-transfers', label: 'CK chưa gán', icon: 'bank', perm: 'unmatchedTransfers', task: 'F-05' },
  { to: '/reports', label: 'Báo cáo', icon: 'report', perm: 'reports', task: 'F-06' },
  { to: '/marketing', label: 'Marketing & Blog', short: 'Marketing', icon: 'megaphone', perm: 'marketing', task: 'F-08' },
  { to: '/gift-promotions', label: 'Khuyến mãi tặng quà', short: 'Tặng quà', icon: 'tag', perm: 'marketing', task: 'P-02' },
  { to: '/campaigns', label: 'Vòng quay & Quay số', short: 'Quay số', icon: 'megaphone', perm: 'campaigns', task: 'P-05' },
  { to: '/settings', label: 'Cài đặt', icon: 'settings', perm: 'settings', task: 'F-06' },
  { to: '/migrate', label: 'Migrate KiotViet', icon: 'upload', perm: 'migrate', task: 'F-06' },
]
