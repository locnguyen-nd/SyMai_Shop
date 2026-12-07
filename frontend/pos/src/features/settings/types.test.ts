import { describe, expect, it } from 'vitest'
import { changedKeys, type Settings } from './types'

const base = { staff_max_discount_pct: 5, notify_zalo_bot_token: '***', shop_name: 'A', feature_flags: { voucher: true } } as Settings

describe('changedKeys', () => {
  it('chỉ gửi khóa đã đổi', () => {
    expect(changedKeys(base, { ...base, staff_max_discount_pct: 7 })).toEqual({ staff_max_discount_pct: 7 })
  })
  it('không gửi khóa bí mật còn che hoặc để trống', () => {
    expect(changedKeys(base, { ...base, notify_zalo_bot_token: '' })).toEqual({})
    expect(changedKeys(base, { ...base, notify_zalo_bot_token: 'abc' })).toEqual({ notify_zalo_bot_token: 'abc' })
  })
  it('so sánh sâu feature_flags', () => {
    expect(changedKeys(base, { ...base, feature_flags: { voucher: false } })).toEqual({ feature_flags: { voucher: false } })
    expect(changedKeys(base, structuredClone(base))).toEqual({})
  })
})
