import type { Schemas } from '@symai/api'

export type Role = NonNullable<Schemas['User']['role']>
export type User = Schemas['User'] & { role: Role }

export const ROLE_LABEL: Record<Role, string> = {
  OWNER: 'Chủ shop',
  MANAGER: 'Quản lý',
  CASHIER: 'Thu ngân',
  WAREHOUSE: 'Thủ kho',
}

/**
 * Quyền theo business-requirements mục 2:
 * OWNER toàn quyền; MANAGER như OWNER trừ cấu hình hệ thống & user;
 * CASHIER bán hàng, thu tiền, ghi nợ, xem tồn; WAREHOUSE nhập hàng, kiểm kê, xem cận date.
 * Server vẫn là nơi kiểm tra quyền cuối cùng (403) — đây chỉ để ẩn/hiện UI.
 */
export const ACCESS = {
  dashboard: ['OWNER', 'MANAGER', 'WAREHOUSE'],
  pos: ['OWNER', 'MANAGER', 'CASHIER'],
  orders: ['OWNER', 'MANAGER', 'CASHIER'],
  products: ['OWNER', 'MANAGER', 'CASHIER', 'WAREHOUSE'],
  productsEdit: ['OWNER', 'MANAGER'],
  receipts: ['OWNER', 'MANAGER', 'WAREHOUSE'],
  stocktake: ['OWNER', 'MANAGER', 'CASHIER', 'WAREHOUSE'],
  stocktakeApply: ['OWNER', 'MANAGER'],
  customers: ['OWNER', 'MANAGER', 'CASHIER'],
  suppliers: ['OWNER', 'MANAGER'],
  unmatchedTransfers: ['OWNER', 'MANAGER'],
  reports: ['OWNER', 'MANAGER'],
  marketing: ['OWNER', 'MANAGER'],
  settings: ['OWNER'],
  migrate: ['OWNER'],
  viewCost: ['OWNER', 'MANAGER', 'WAREHOUSE'],
  viewProfit: ['OWNER'],
} as const satisfies Record<string, readonly Role[]>

export type Permission = keyof typeof ACCESS

export function can(user: Pick<User, 'role'> | null | undefined, perm: Permission): boolean {
  return !!user && (ACCESS[perm] as readonly Role[]).includes(user.role)
}

/** Trang mặc định sau đăng nhập theo role. */
export function homePath(role: Role): string {
  if (role === 'CASHIER') return '/pos'
  return '/'
}
