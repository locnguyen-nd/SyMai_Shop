import { useState } from 'react'

export const PAGE_SIZES = [25, 50, 100] as const

export interface Pager {
  /** Cursor gửi lên API cho trang hiện tại (undefined = trang 1). */
  cursor: string | undefined
  limit: number
  /** Số trang hiện tại, bắt đầu từ 1. */
  page: number
  hasPrev: boolean
  /** Sang trang kế với next_cursor của trang hiện tại. */
  next: (nextCursor: string) => void
  prev: () => void
  setLimit: (n: number) => void
  reset: () => void
}

/**
 * Phân trang theo cursor (next_cursor). Giữ ngăn xếp cursor để quay lại trang trước.
 * `resetKey` là chuỗi tóm tắt bộ lọc: đổi bộ lọc → về trang 1, cursor cũ bị bỏ.
 */
export function usePager(resetKey: string, defaultLimit = 50): Pager {
  const [state, setState] = useState<{ key: string; stack: (string | undefined)[]; limit: number }>({
    key: resetKey,
    stack: [undefined],
    limit: defaultLimit,
  })
  let cur = state
  if (state.key !== resetKey) {
    cur = { key: resetKey, stack: [undefined], limit: state.limit }
    setState(cur)
  }
  return {
    cursor: cur.stack[cur.stack.length - 1],
    limit: cur.limit,
    page: cur.stack.length,
    hasPrev: cur.stack.length > 1,
    next: (c) => setState({ ...cur, stack: [...cur.stack, c] }),
    prev: () => setState({ ...cur, stack: cur.stack.length > 1 ? cur.stack.slice(0, -1) : cur.stack }),
    setLimit: (n) => setState({ ...cur, stack: [undefined], limit: n }),
    reset: () => setState({ ...cur, stack: [undefined] }),
  }
}
