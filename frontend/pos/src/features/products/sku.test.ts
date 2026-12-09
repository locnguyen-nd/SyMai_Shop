import { describe, expect, it } from 'vitest'
import { slugSku, uniqueSku } from './sku'

describe('sku', () => {
  it('bỏ dấu, rút gọn từ, giữ số', () => {
    expect(slugSku('Sữa Meiji số 0 800g')).toBe('SUA-MEI-SO-0-800G')
    expect(slugSku('Bỉm Bobby size L')).toBe('BIM-BOB-SIZ-L')
    expect(slugSku('')).toBe('')
  })
  it('tránh trùng', () => {
    expect(uniqueSku('A-1', ['b'])).toBe('A-1')
    expect(uniqueSku('A-1', ['a-1', 'A-1-2'])).toBe('A-1-3')
  })
})
