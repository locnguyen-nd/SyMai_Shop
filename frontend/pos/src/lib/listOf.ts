/** Spec chưa chốt list trả mảng trần hay `{items}` (mock/BE có thể khác nhau) — nhận cả hai. */
export function listOf<T>(data: T[] | { items?: T[] } | null | undefined): T[] {
  if (!data) return []
  return Array.isArray(data) ? data : (data.items ?? [])
}

export interface PageOf<T> { items: T[]; next_cursor: string | null }

/** Chuẩn hóa trang list: nhận `{items,next_cursor}` hoặc mảng trần (mock/BE cũ → không có trang kế). */
export function pageOf<T>(data: T[] | { items?: T[]; next_cursor?: string | number | null } | null | undefined): PageOf<T> {
  if (!data) return { items: [], next_cursor: null }
  if (Array.isArray(data)) return { items: data, next_cursor: null }
  return { items: data.items ?? [], next_cursor: data.next_cursor == null ? null : String(data.next_cursor) }
}
