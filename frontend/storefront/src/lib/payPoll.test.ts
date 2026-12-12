import { describe, expect, it } from 'vitest'
import { isPollDone } from './payPoll'

describe('isPollDone', () => {
  it('dừng khi đã trả đủ hoặc đơn hủy', () => {
    expect(isPollDone('PAID', 'NEW')).toBe(true)
    expect(isPollDone('UNPAID', 'CANCELLED')).toBe(true)
  })
  it('tiếp tục khi chưa trả hoặc trả một phần', () => {
    expect(isPollDone('UNPAID', 'NEW')).toBe(false)
    expect(isPollDone('PARTIAL', 'NEW')).toBe(false)
    expect(isPollDone(undefined, 'NEW')).toBe(false)
  })
})
