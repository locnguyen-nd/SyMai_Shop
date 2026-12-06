import { describe, expect, it } from 'vitest'
import { isScanBurst } from './scanTiming'

describe('isScanBurst', () => {
  it('máy quét: 13 ký tự cách nhau ~5ms → quét', () => {
    const t = Array.from({ length: 13 }, (_, i) => 1000 + i * 5)
    expect(isScanBurst(t, 13)).toBe(true)
  })
  it('gõ tay (≥ 50ms giữa 2 ký tự) → không phải quét', () => {
    expect(isScanBurst([0, 30, 130, 160, 190], 5)).toBe(false)
    expect(isScanBurst([0, 50, 60, 70], 4)).toBe(false)
  })
  it('quá ngắn hoặc có ký tự dán vào (độ dài lệch) → không phải quét', () => {
    expect(isScanBurst([0, 5, 10], 3)).toBe(false)
    expect(isScanBurst([0, 5, 10, 15], 13)).toBe(false)
  })
})
