import { describe, expect, it } from 'vitest'
import { can, homePath } from './roles'

describe('phân quyền UI theo spec v0.5 (O-16: chỉ OWNER và STAFF)', () => {
  it('STAFF: bán hàng, nhập hàng, kiểm kho; không thấy giá vốn/lãi/cài đặt', () => {
    const u = { role: 'STAFF' as const }
    expect(can(u, 'pos')).toBe(true)
    expect(can(u, 'customers')).toBe(true)
    expect(can(u, 'receipts')).toBe(true)
    expect(can(u, 'stocktake')).toBe(true)
    expect(can(u, 'viewCost')).toBe(false)
    expect(can(u, 'viewProfit')).toBe(false)
    expect(can(u, 'settings')).toBe(false)
    expect(can(u, 'reports')).toBe(false)
    expect(can(u, 'stocktakeApply')).toBe(false)
    expect(can(u, 'productsEdit')).toBe(false)
    expect(homePath('STAFF')).toBe('/pos')
  })
  it('OWNER: toàn quyền', () => {
    const u = { role: 'OWNER' as const }
    for (const p of ['reports', 'settings', 'migrate', 'stocktakeApply', 'viewCost', 'viewProfit', 'productsEdit'] as const)
      expect(can(u, p)).toBe(true)
  })
  it('chưa đăng nhập → không có quyền gì', () => {
    expect(can(null, 'products')).toBe(false)
  })
})
