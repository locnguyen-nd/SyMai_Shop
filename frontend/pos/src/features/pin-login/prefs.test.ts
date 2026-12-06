import { beforeEach, describe, expect, it } from 'vitest'
import { getDefaultScreen, landingFor, setDefaultScreen } from './prefs'

describe('màn hình mặc định theo người', () => {
  beforeEach(() => localStorage.clear())
  it('chưa chọn → dùng fallback theo vai trò', () => {
    expect(landingFor(2, '/pos')).toBe('/pos')
  })
  it('lưu riêng từng người', () => {
    setDefaultScreen(2, 'STOCKTAKE')
    expect(landingFor(2, '/pos')).toBe('/stocktakes')
    expect(getDefaultScreen(1)).toBeNull()
    expect(landingFor(1, '/')).toBe('/')
  })
  it('giá trị rác trong localStorage bị bỏ qua', () => {
    localStorage.setItem('symai.default_screen.2', 'HACK')
    expect(getDefaultScreen(2)).toBeNull()
  })
})
