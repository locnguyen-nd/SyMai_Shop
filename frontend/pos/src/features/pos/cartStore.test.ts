import { beforeEach, describe, expect, it } from 'vitest'
import { CART_STORAGE_KEY, selectActive, useCart } from './cartStore'

const meiji = { unit_id: 101, product_id: 1, product_name: 'Sữa Meiji số 0 800g', unit_name: 'Lon', factor: 1, price: 520000, available_base_qty: 8, nearest_expiry: '2026-12-20' }

beforeEach(() => {
  localStorage.clear()
  useCart.setState(useCart.getInitialState(), true)
})

const active = () => selectActive(useCart.getState())

describe('giỏ hàng POS', () => {
  it('quét lại cùng mã → +1 số lượng', () => {
    useCart.getState().addItem(meiji)
    useCart.getState().addItem(meiji)
    expect(active().lines).toHaveLength(1)
    expect(active().lines[0].qty).toBe(2)
  })

  it('đổi ĐVT đổi giá, gộp nếu ĐVT đã có dòng', () => {
    const s = useCart.getState()
    const lid = s.addItem(meiji)
    s.setLineUnits(lid, [
      { unit_id: 101, name: 'Lon', factor: 1, price: 520000 },
      { unit_id: 102, name: 'Thùng', factor: 6, price: 3000000 },
    ])
    s.changeUnit(lid, 102)
    expect(active().lines[0]).toMatchObject({ unit_id: 102, unit_name: 'Thùng', factor: 6, price: 3000000 })
    s.addItem(meiji) // dòng Lon mới
    const lonLid = active().lines.find((l) => l.unit_id === 101)!.lid
    s.setLineUnits(lonLid, active().lines[0].units)
    s.changeUnit(lonLid, 102)
    expect(active().lines).toHaveLength(1)
    expect(active().lines[0].qty).toBe(2)
  })

  it('nhiều tab đơn độc lập; không đóng tab cuối', () => {
    const s = useCart.getState()
    s.addItem(meiji)
    s.addTab()
    expect(useCart.getState().tabs.map((t) => t.name)).toEqual(['Đơn 1', 'Đơn 2'])
    expect(active().lines).toHaveLength(0)
    const [t1] = useCart.getState().tabs
    s.setActive(t1.id)
    expect(active().lines).toHaveLength(1)
    s.closeTab(useCart.getState().tabs[1].id)
    s.closeTab(useCart.getState().tabs[0].id)
    expect(useCart.getState().tabs).toHaveLength(1)
  })

  it('lưu localStorage để khôi phục sau F5', () => {
    useCart.getState().addItem(meiji)
    const saved = JSON.parse(localStorage.getItem(CART_STORAGE_KEY)!)
    expect(saved.state.tabs[0].lines[0]).toMatchObject({ unit_id: 101, qty: 1 })
  })

  it('SL tối thiểu 1; giảm giá không âm; finishActive dọn đơn', () => {
    const s = useCart.getState()
    const lid = s.addItem(meiji)
    s.setQty(lid, 0)
    expect(active().lines[0].qty).toBe(1)
    s.setLineDiscount(lid, -5)
    expect(active().lines[0].discount).toBe(0)
    s.setOrderDiscount(1000)
    s.finishActive()
    expect(active()).toMatchObject({ lines: [], orderDiscount: 0, customer: null })
  })

  it('applyPrices cập nhật giá dòng và danh sách ĐVT', () => {
    const s = useCart.getState()
    const lid = s.addItem(meiji)
    s.applyPrices({ 101: 530000 })
    expect(active().lines.find((l) => l.lid === lid)!.price).toBe(530000)
  })
})
