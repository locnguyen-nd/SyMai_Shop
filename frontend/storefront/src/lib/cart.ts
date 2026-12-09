import { atom, computed } from 'nanostores'
import { track } from './analytics'

export interface CartLine {
  unit_id: number
  slug: string
  name: string
  unit_name: string
  price: number
  /** Giá gốc (gạch ngang) nếu SP đang giảm; chỉ để hiển thị. */
  compare_at?: number | null
  image: string
  qty: number
  /** Đánh dấu từ 409 OUT_OF_STOCK; available = số còn lại shop báo. */
  oos?: { available: number }
}

const KEY = 'symai.cart.v1'
const MAX_QTY = 99

function load(): CartLine[] {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    return Array.isArray(v) ? v : []
  } catch {
    return []
  }
}

export const cart = atom<CartLine[]>([])
export const cartCount = computed(cart, (l) => l.reduce((n, x) => n + x.qty, 0))
export const cartTotal = computed(cart, (l) => l.reduce((n, x) => n + x.qty * x.price, 0))

if (typeof window !== 'undefined') {
  cart.set(load())
  cart.listen((v) => {
    try {
      localStorage.setItem(KEY, JSON.stringify(v))
    } catch {
      /* private mode */
    }
  })
  // đồng bộ giữa các tab
  window.addEventListener('storage', (e) => {
    if (e.key === KEY) cart.set(load())
  })
}

export function addToCart(line: Omit<CartLine, 'qty' | 'oos'>, qty = 1) {
  track('add_to_cart', { slug: line.slug, unit_id: line.unit_id, qty, value: line.price * qty })
  const cur = cart.get()
  const i = cur.findIndex((x) => x.unit_id === line.unit_id)
  if (i >= 0) {
    cart.set(cur.map((x, j) => (j === i ? { ...x, price: line.price, qty: Math.min(MAX_QTY, x.qty + qty), oos: undefined } : x)))
  } else {
    cart.set([...cur, { ...line, qty: Math.min(MAX_QTY, qty) }])
  }
}
export function setQty(unitId: number, qty: number) {
  if (qty <= 0) return removeLine(unitId)
  cart.set(cart.get().map((x) => (x.unit_id === unitId ? { ...x, qty: Math.min(MAX_QTY, qty), oos: undefined } : x)))
}
export function removeLine(unitId: number) {
  cart.set(cart.get().filter((x) => x.unit_id !== unitId))
}
export function markOutOfStock(shortages: { unit_id: number; available: number }[]) {
  const m = new Map(shortages.map((s) => [s.unit_id, s]))
  cart.set(cart.get().map((x) => (m.has(x.unit_id) ? { ...x, oos: { available: m.get(x.unit_id)!.available } } : x)))
}
export function clearCart() {
  cart.set([])
}
