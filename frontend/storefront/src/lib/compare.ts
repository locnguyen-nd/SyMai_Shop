import { atom } from 'nanostores'
import type { Product } from './types'
import { displayUnit } from './card'

/** So sánh sản phẩm: tối đa 3, lưu ảnh chụp thông tin vào localStorage (trang so sánh không cần gọi API). */
export const MAX_COMPARE = 3
const KEY = 'symai.compare.v1'

export interface CompareItem {
  slug: string
  name: string
  brand: string
  image: string
  size_label: string | null
  age_ranges: string[]
  unit_name: string
  price: number
  compare_at: number | null
  in_stock: boolean
  far_expiry_label: string | null
  labels: string[]
  gifts: string[]
}

export function snapshot(p: Product): CompareItem {
  const u = displayUnit(p)
  return {
    slug: p.slug,
    name: p.name,
    brand: p.brand,
    image: p.image,
    size_label: p.size_label,
    age_ranges: p.age_ranges,
    unit_name: u?.name ?? '',
    price: u?.price ?? 0,
    compare_at: u?.compare_at_price ?? null,
    in_stock: !!u?.in_stock,
    far_expiry_label: p.far_expiry_label,
    labels: p.labels.map((l) => l.name),
    gifts: (p.gift_promos ?? []).map((g) => g.summary || g.name),
  }
}

function load(): CompareItem[] {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    return Array.isArray(v) ? v.slice(0, MAX_COMPARE) : []
  } catch {
    return []
  }
}

export const compareList = atom<CompareItem[]>([])
if (typeof window !== 'undefined') {
  compareList.set(load())
  compareList.listen((v) => {
    try {
      localStorage.setItem(KEY, JSON.stringify(v))
    } catch {
      /* private mode */
    }
  })
  window.addEventListener('storage', (e) => {
    if (e.key === KEY) compareList.set(load())
  })
}

/** Thêm/bỏ SP khỏi danh sách so sánh. Trả 'full' nếu đã đủ 3 và SP chưa có trong danh sách. */
export function toggleCompare(p: Product): 'added' | 'removed' | 'full' {
  const cur = compareList.get()
  if (cur.some((x) => x.slug === p.slug)) {
    compareList.set(cur.filter((x) => x.slug !== p.slug))
    return 'removed'
  }
  if (cur.length >= MAX_COMPARE) return 'full'
  compareList.set([...cur, snapshot(p)])
  return 'added'
}
export function removeCompare(slug: string) {
  compareList.set(compareList.get().filter((x) => x.slug !== slug))
}
export function clearCompare() {
  compareList.set([])
}
