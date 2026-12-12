import type { Schemas } from '@symai/api'

export type Role = NonNullable<Schemas['User']['role']>
export type User = Schemas['User'] & { role: Role }

export const ROLE_LABEL: Record<Role, string> = {
  OWNER: 'Chủ shop',
  STAFF: 'Nhân viên',
}

/**
 * Quyền theo business-requirements mục 2 (spec v0.5, O-16: chỉ OWNER và STAFF).
 * STAFF: bán hàng, thu tiền, ghi nợ trong hạn mức, đổi trả, xử lý đơn web, tạo phiếu nhập,
 * kiểm kho, xem tồn/cận date/khách; KHÔNG thấy giá vốn, lãi, cài đặt; không điều chỉnh tồn.
 * Vượt mức (giảm giá quá hạn mức...) giải quyết bằng PIN OWNER, không thêm vai trò.
 * Server vẫn là nơi kiểm tra quyền cuối cùng (403) — đây chỉ để ẩn/hiện UI.
 */
export const ACCESS = {
  dashboard: ['OWNER', 'STAFF'],
  pos: ['OWNER', 'STAFF'],
  orders: ['OWNER', 'STAFF'],
  products: ['OWNER', 'STAFF'],
  productsEdit: ['OWNER'],
  labels: ['OWNER', 'STAFF'],
  labelsEdit: ['OWNER'],
  receipts: ['OWNER', 'STAFF'],
  stocktake: ['OWNER', 'STAFF'],
  stocktakeApply: ['OWNER'],
  customers: ['OWNER', 'STAFF'],
  suppliers: ['OWNER'],
  cashbook: ['OWNER'],
  purchaseOrders: ['OWNER'],
  unmatchedTransfers: ['OWNER', 'STAFF'],
  reports: ['OWNER'],
  marketing: ['OWNER'],
  campaigns: ['OWNER', 'STAFF'],
  campaignsEdit: ['OWNER'],
  einvoices: ['OWNER'],
  settings: ['OWNER'],
  migrate: ['OWNER'],
  viewCost: ['OWNER'],
  viewProfit: ['OWNER'],
} as const satisfies Record<string, readonly Role[]>

export type Permission = keyof typeof ACCESS

export function can(user: Pick<User, 'role'> | null | undefined, perm: Permission): boolean {
  return !!user && (ACCESS[perm] as readonly Role[]).includes(user.role)
}

/** Trang mặc định sau đăng nhập theo role. */
export function homePath(role: Role): string {
  if (role === 'STAFF') return '/pos'
  return '/'
}
