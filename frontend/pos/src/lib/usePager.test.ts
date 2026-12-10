import { act, renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { usePager } from './usePager'

describe('usePager', () => {
  it('đi tới, quay lại và giữ cursor từng trang', () => {
    const { result } = renderHook(() => usePager('a'))
    expect(result.current.cursor).toBeUndefined()
    act(() => result.current.next('c2'))
    act(() => result.current.next('c3'))
    expect(result.current.page).toBe(3)
    expect(result.current.cursor).toBe('c3')
    act(() => result.current.prev())
    expect(result.current.cursor).toBe('c2')
    act(() => result.current.prev())
    act(() => result.current.prev())
    expect(result.current.page).toBe(1)
    expect(result.current.hasPrev).toBe(false)
  })

  it('đổi bộ lọc → về trang 1, giữ số dòng', () => {
    const { result, rerender } = renderHook(({ k }) => usePager(k), { initialProps: { k: 'a' } })
    act(() => result.current.setLimit(100))
    act(() => result.current.next('c2'))
    rerender({ k: 'b' })
    expect(result.current.page).toBe(1)
    expect(result.current.cursor).toBeUndefined()
    expect(result.current.limit).toBe(100)
  })

  it('đổi số dòng → về trang 1', () => {
    const { result } = renderHook(() => usePager('a'))
    act(() => result.current.next('c2'))
    act(() => result.current.setLimit(25))
    expect(result.current.page).toBe(1)
    expect(result.current.limit).toBe(25)
  })
})
