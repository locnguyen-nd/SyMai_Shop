import { describe, expect, it } from 'vitest'
import { assignedMessage, blankLabelForm, codeFromName, deletePlan, moveItem, nextGridIndex, toggleLabelId, validateLabelForm } from './logic'

describe('moveItem', () => {
  it('đổi chỗ lên/xuống, không đổi mảng gốc', () => {
    const a = [1, 2, 3, 4]
    expect(moveItem(a, 0, 2)).toEqual([2, 3, 1, 4])
    expect(moveItem(a, 3, 0)).toEqual([4, 1, 2, 3])
    expect(a).toEqual([1, 2, 3, 4])
  })
  it('chỉ số ngoài khoảng → giữ nguyên', () => {
    expect(moveItem([1, 2], 0, -1)).toEqual([1, 2])
    expect(moveItem([1, 2], 1, 5)).toEqual([1, 2])
  })
})

describe('nextGridIndex (lưới icon 6 cột, 25 ô)', () => {
  it('mũi tên di chuyển theo hàng/cột, Home/End', () => {
    expect(nextGridIndex(0, 'ArrowRight', 6, 25)).toBe(1)
    expect(nextGridIndex(24, 'ArrowRight', 6, 25)).toBe(0)
    expect(nextGridIndex(0, 'ArrowLeft', 6, 25)).toBe(24)
    expect(nextGridIndex(2, 'ArrowDown', 6, 25)).toBe(8)
    expect(nextGridIndex(22, 'ArrowDown', 6, 25)).toBe(24)
    expect(nextGridIndex(2, 'ArrowUp', 6, 25)).toBe(0)
    expect(nextGridIndex(9, 'Home', 6, 25)).toBe(0)
    expect(nextGridIndex(9, 'End', 6, 25)).toBe(24)
    expect(nextGridIndex(9, 'a', 6, 25)).toBe(9)
  })
})

describe('codeFromName', () => {
  it('bỏ dấu, in hoa, thay ký tự lạ bằng _', () => {
    expect(codeFromName('Date xa 12 tháng')).toBe('DATE_XA_12_THANG')
    expect(codeFromName('  Đồ chơi!! ')).toBe('DO_CHOI')
    expect(codeFromName('x'.repeat(50))).toHaveLength(32)
  })
})

describe('validateLabelForm', () => {
  it('bắt buộc tên; mã hợp lệ và không trùng khi tạo mới', () => {
    expect(validateLabelForm(blankLabelForm(), true, [])).toMatchObject({ name: expect.any(String), code: expect.any(String) })
    const ok = { ...blankLabelForm(), name: 'Mới về', code: 'NEW' }
    expect(validateLabelForm(ok, true, [])).toEqual({})
    expect(validateLabelForm(ok, true, ['NEW']).code).toMatch(/tồn tại/)
    // sửa: không kiểm mã
    expect(validateLabelForm({ ...ok, code: '' }, false, [])).toEqual({})
  })
})

describe('deletePlan (AC3)', () => {
  it('nhãn hệ thống: không xóa được', () => {
    expect(deletePlan({ is_system: true, product_count: 5 }).canDelete).toBe(false)
  })
  it('đang gán 23 SP: cảnh báo, mặc định Tắt nhãn', () => {
    expect(deletePlan({ is_system: false, product_count: 23 })).toEqual({ canDelete: true, needsWarning: true, defaultMode: 'DISABLE' })
  })
  it('không gán SP nào: xóa thẳng', () => {
    expect(deletePlan({ is_system: false, product_count: 0 })).toEqual({ canDelete: true, needsWarning: false, defaultMode: 'DELETE' })
  })
})

describe('toggleLabelId', () => {
  it('thêm/bỏ và chặn quá 6 nhãn (tính cả nhãn tự động)', () => {
    expect(toggleLabelId([1], 2, 0)).toEqual([1, 2])
    expect(toggleLabelId([1, 2], 2, 0)).toEqual([1])
    expect(toggleLabelId([1, 2, 3, 4, 5], 6, 1)).toBeNull()
    expect(toggleLabelId([1, 2, 3, 4, 5], 6, 0)).toEqual([1, 2, 3, 4, 5, 6])
  })
})

describe('assignedMessage', () => {
  it('thông báo toast (AC6)', () => {
    expect(assignedMessage(10, 'ADD')).toBe('Đã gán cho 10 sản phẩm')
    expect(assignedMessage(3, 'REMOVE')).toBe('Đã gỡ khỏi 3 sản phẩm')
  })
})
