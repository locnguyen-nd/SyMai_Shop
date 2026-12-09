/** Gợi ý mã hàng (SKU) từ tên sản phẩm: bỏ dấu, viết hoa, mỗi từ chữ lấy 3 ký tự đầu, từ có số giữ nguyên. */
export function stripAccents(s: string): string {
  return s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D')
}

export function slugSku(name: string): string {
  const words = stripAccents(name).toUpperCase().split(/[^A-Z0-9]+/).filter(Boolean)
  const parts = words.map((w) => (/\d/.test(w) ? w : w.slice(0, 3)))
  return parts.join('-').slice(0, 24).replace(/-+$/, '')
}

/** Trả mã chưa có trong `taken` (không phân biệt hoa/thường); trùng thì thêm -2, -3… */
export function uniqueSku(base: string, taken: Iterable<string>): string {
  if (!base) return ''
  const set = new Set([...taken].map((t) => t.toUpperCase()))
  if (!set.has(base)) return base
  for (let i = 2; i < 1000; i++) {
    const c = `${base}-${i}`
    if (!set.has(c)) return c
  }
  return base
}
