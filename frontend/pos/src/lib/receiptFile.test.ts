import { describe, expect, it } from 'vitest'
import { chatUrl, localPhone, receiptFileName, receiptShareText } from './receiptFile'

describe('receiptFile helpers', () => {
  it('chuẩn hóa SĐT và link chat', () => {
    expect(localPhone('+84 912 345 678')).toBe('0912345678')
    expect(chatUrl('zalo', '84912345678')).toBe('https://zalo.me/0912345678')
    expect(chatUrl('zalo', null)).toBe('https://chat.zalo.me/')
    expect(chatUrl('messenger')).toBe('https://www.messenger.com/')
  })
  it('tên file và lời nhắn', () => {
    expect(receiptFileName('SM26/12 0001', 'png')).toBe('hoa-don-SM26120001.png')
    expect(receiptShareText('SM1', 739000)).toContain('739.000đ')
  })
})
