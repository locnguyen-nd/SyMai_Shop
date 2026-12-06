import { describe, expect, it } from 'vitest'
import { isValidTransition, nextStatuses, timeline, zaloLink } from './logic'

describe('state machine đơn web', () => {
  it('NEW → CONFIRMED|CANCELLED', () => {
    expect(nextStatuses({ channel: 'WEB', status: 'NEW', fulfillment: 'DELIVERY' })).toEqual(['CONFIRMED', 'CANCELLED'])
  })
  it('PACKING: giao hàng → SHIPPING, nhận tại shop → READY_PICKUP', () => {
    expect(nextStatuses({ channel: 'WEB', status: 'PACKING', fulfillment: 'DELIVERY' })).toEqual(['SHIPPING'])
    expect(nextStatuses({ channel: 'WEB', status: 'PACKING', fulfillment: 'PICKUP' })).toEqual(['READY_PICKUP'])
  })
  it('trạng thái cuối và đơn POS không có bước tiếp', () => {
    expect(nextStatuses({ channel: 'WEB', status: 'COMPLETED' })).toEqual([])
    expect(nextStatuses({ channel: 'POS', status: 'COMPLETED' })).toEqual([])
  })
  it('chuyển sai bị từ chối', () => {
    expect(isValidTransition({ channel: 'WEB', status: 'NEW', fulfillment: 'DELIVERY' }, 'SHIPPING')).toBe(false)
    expect(isValidTransition({ channel: 'WEB', status: 'SHIPPING', fulfillment: 'DELIVERY' }, 'COMPLETED')).toBe(true)
  })
})

describe('timeline', () => {
  it('đánh dấu done/current/todo', () => {
    const t = timeline({ status: 'PACKING', fulfillment: 'DELIVERY' })
    expect(t.map((s) => s.state)).toEqual(['done', 'done', 'current', 'todo', 'todo'])
    expect(t[3].status).toBe('SHIPPING')
  })
  it('đơn hủy rút gọn', () => {
    expect(timeline({ status: 'CANCELLED' }).map((s) => s.status)).toEqual(['NEW', 'CANCELLED'])
  })
})

describe('zaloLink', () => {
  it('đổi 0xxx → 84xxx', () => {
    expect(zaloLink('0912 345 678')).toBe('https://zalo.me/84912345678')
    expect(zaloLink(null)).toBeNull()
  })
})
