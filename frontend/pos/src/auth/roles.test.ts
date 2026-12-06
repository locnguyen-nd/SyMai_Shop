import { describe, expect, it } from 'vitest'
import { can, homePath } from './roles'

describe('phân quyền UI theo business-requirements mục 2', () => {
  it('CASHIER: bán hàng, không thấy giá vốn/cài đặt', () => {
    const u = { role: 'CASHIER' as const }
    expect(can(u, 'pos')).toBe(true)
    expect(can(u, 'customers')).toBe(true)
    expect(can(u, 'viewCost')).toBe(false)
    expect(can(u, 'settings')).toBe(false)
    expect(can(u, 'receipts')).toBe(false)
    expect(homePath('CASHIER')).toBe('/pos')
  })
  it('WAREHOUSE: nhập hàng, kiểm kê, không thu tiền', () => {
    const u = { role: 'WAREHOUSE' as const }
    expect(can(u, 'receipts')).toBe(true)
    expect(can(u, 'stocktake')).toBe(true)
    expect(can(u, 'pos')).toBe(false)
    expect(can(u, 'stocktakeApply')).toBe(false)
  })
  it('MANAGER như OWNER trừ cấu hình hệ thống', () => {
    expect(can({ role: 'MANAGER' }, 'reports')).toBe(true)
    expect(can({ role: 'MANAGER' }, 'stocktakeApply')).toBe(true)
    expect(can({ role: 'MANAGER' }, 'settings')).toBe(false)
    expect(can({ role: 'OWNER' }, 'settings')).toBe(true)
    expect(can({ role: 'OWNER' }, 'viewProfit')).toBe(true)
  })
  it('chưa đăng nhập → không có quyền gì', () => {
    expect(can(null, 'products')).toBe(false)
  })
})
