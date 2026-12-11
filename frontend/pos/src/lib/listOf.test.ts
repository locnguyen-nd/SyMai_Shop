import { describe, expect, it } from 'vitest'
import { pageOf } from './listOf'

describe('pageOf', () => {
  it('mảng trần → không có trang kế', () => {
    expect(pageOf([1, 2])).toEqual({ items: [1, 2], next_cursor: null })
  })
  it('đối tượng có next_cursor (số hoặc chuỗi) → chuỗi', () => {
    expect(pageOf({ items: [1], next_cursor: 7 })).toEqual({ items: [1], next_cursor: '7' })
    expect(pageOf({ items: [], next_cursor: null })).toEqual({ items: [], next_cursor: null })
  })
  it('rỗng/null', () => {
    expect(pageOf(null).items).toEqual([])
  })
})
