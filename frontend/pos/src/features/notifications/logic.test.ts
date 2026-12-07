import { describe, expect, it } from 'vitest'
import { BELL_MAX, classifyTransitionError, pushBell, reconnectDelay, stockLines, toBellItem, urlBase64ToUint8Array } from './logic'

describe('toBellItem', () => {
  it('order.created có mã + tổng + link chi tiết', () => {
    const i = toBellItem('order.created', '{"order_id":7,"code":"SM1","total":150000}', '12', 1)!
    expect(i.id).toBe('12')
    expect(i.to).toBe('/orders/7')
    expect(i.title).toContain('SM1')
    expect(i.title).toContain('150.000')
  })
  it('data hỏng vẫn không văng; sự kiện lạ bị bỏ', () => {
    expect(toBellItem('order.created', 'xxx', '', 5)?.title).toBe('Đơn web mới')
    expect(toBellItem('foo.bar', '{}', '1', 1)).toBeNull()
  })
  it('payment.received', () => {
    expect(toBellItem('payment.received', '{"order_code":"SM2","amount":50000}', '3', 1)?.title).toContain('SM2')
  })
})

describe('pushBell', () => {
  it('bỏ trùng id và giới hạn độ dài', () => {
    let l = [] as ReturnType<typeof pushBell>
    for (let n = 0; n < BELL_MAX + 5; n++) l = pushBell(l, { id: String(n), name: 'order.created', title: 't', to: null, at: n })
    expect(l).toHaveLength(BELL_MAX)
    expect(l[0].id).toBe(String(BELL_MAX + 4))
    expect(pushBell(l, l[0])).toBe(l)
  })
})

describe('reconnectDelay', () => {
  it('tăng dần, trần 60s', () => {
    expect([0, 1, 2, 10].map(reconnectDelay)).toEqual([3000, 6000, 12000, 60000])
  })
})

describe('urlBase64ToUint8Array', () => {
  it('giải mã base64url', () => {
    expect(Array.from(urlBase64ToUint8Array('AQID'))).toEqual([1, 2, 3])
    expect(Array.from(urlBase64ToUint8Array('-_8'))).toEqual([251, 255])
  })
})

describe('classifyTransitionError', () => {
  it('412 và CONFLICT = STALE; INSUFFICIENT_STOCK = STOCK', () => {
    expect(classifyTransitionError({ status: 412 })).toBe('STALE')
    expect(classifyTransitionError({ status: 409, code: 'CONFLICT' })).toBe('STALE')
    expect(classifyTransitionError({ status: 409, code: 'INSUFFICIENT_STOCK' })).toBe('STOCK')
    expect(classifyTransitionError({ status: 409, code: 'INVALID_TRANSITION' })).toBe('INVALID')
    expect(classifyTransitionError({ status: 500 })).toBe('OTHER')
  })
  it('stockLines đọc meta.lines', () => {
    expect(stockLines({ lines: [{ unit_id: 1 }] })).toHaveLength(1)
    expect(stockLines(undefined)).toEqual([])
  })
})
