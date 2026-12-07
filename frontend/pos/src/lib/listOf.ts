/** Spec chưa chốt list trả mảng trần hay `{items}` (mock/BE có thể khác nhau) — nhận cả hai. */
export function listOf<T>(data: T[] | { items?: T[] } | null | undefined): T[] {
  if (!data) return []
  return Array.isArray(data) ? data : (data.items ?? [])
}
