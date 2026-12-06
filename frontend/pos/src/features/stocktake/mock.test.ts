import { describe, expect, it } from 'vitest'
import { calcLine, inScope, simulateMoved } from '../../../../packages/api/src/mock/stocktake'

// Mock cộng dồn theo scans, trùng client_scan_id không cộng lại (kiểm ở e2e); đây là kiểm các hàm thuần của mock.
describe('mock kiểm kho', () => {
  it('calcLine khớp công thức J-03', () => {
    expect(calcLine(10, -2, 7, 1000)).toEqual({ expected_qty: 8, variance: -1, variance_value: -1000 })
    expect(calcLine(5, 0, null, 1000)).toEqual({ expected_qty: 5, variance: null, variance_value: null })
  })
  it('phạm vi theo nhóm/hãng/toàn bộ', () => {
    expect(inScope({ all: true }, 1)).toBe(true)
    expect(inScope({ category_ids: [1] }, 1)).toBe(true) // Sữa bột
    expect(inScope({ category_ids: [3] }, 1)).toBe(false) // Bỉm
    expect(inScope({ brand_ids: [1] }, 8)).toBe(true) // Meiji
  })
  it('biến động giả lập xác định', () => {
    expect(simulateMoved(1, 3)).toBe(-1)
    expect(simulateMoved(1, 1)).toBe(0)
    expect(simulateMoved(2, 5)).toBe(0)
  })
})
