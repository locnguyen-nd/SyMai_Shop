import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { Schemas } from '@symai/api'

/** Đơn vị khác của cùng sản phẩm (để đổi Lon ↔ Thùng ngay trong dòng). */
export interface UnitOption {
  unit_id: number
  name: string
  factor: number
  price: number
}

export interface CartLine {
  /** Khóa dòng ổn định (đổi ĐVT không đổi key). */
  lid: string
  unit_id: number
  product_id: number
  product_name: string
  unit_name: string
  factor: number
  /** Đơn giá client đang thấy → gửi làm unit_price để server bắt PRICE_CHANGED. */
  price: number
  qty: number
  /** Giảm giá cả dòng (VND). */
  discount: number
  units: UnitOption[]
  /** HSD gần nhất của lô FEFO (cảnh báo < 90 ngày). */
  nearest_expiry: string | null
  /** Tồn khả dụng theo đơn vị gốc, lúc thêm vào giỏ. */
  available_base_qty: number
}

export interface CartCustomer {
  id: number
  code?: string
  name: string
  phone: string
  debt_balance: number
  debt_limit: number
}

export interface OrderTab {
  id: string
  name: string
  lines: CartLine[]
  customer: CartCustomer | null
  orderDiscount: number
  note: string
}

interface CartState {
  tabs: OrderTab[]
  activeId: string
  seq: number
  addTab(): void
  closeTab(id: string): void
  setActive(id: string): void
  addItem(item: Schemas['SellableUnit']): string
  setQty(lid: string, qty: number): void
  removeLine(lid: string): void
  setLineUnits(lid: string, units: UnitOption[]): void
  changeUnit(lid: string, unitId: number): void
  setLineDiscount(lid: string, amount: number): void
  setOrderDiscount(amount: number): void
  setCustomer(c: CartCustomer | null): void
  setNote(note: string): void
  /** Cập nhật giá theo unit_id (sau PRICE_CHANGED). */
  applyPrices(prices: Record<number, number>): void
  /** Sau khi bán xong: xóa nội dung đơn; còn nhiều tab thì đóng tab đó. */
  finishActive(): void
}

const newTab = (n: number): OrderTab => ({
  id: crypto.randomUUID(),
  name: `Đơn ${n}`,
  lines: [],
  customer: null,
  orderDiscount: 0,
  note: '',
})

const initial = newTab(1)

export const CART_STORAGE_KEY = 'symai.pos.carts.v1'

export const useCart = create<CartState>()(
  persist(
    (set, get) => {
      /** Sửa tab đang chọn. */
      const patch = (fn: (t: OrderTab) => OrderTab) =>
        set((s) => ({ tabs: s.tabs.map((t) => (t.id === s.activeId ? fn(t) : t)) }))
      const patchLine = (lid: string, fn: (l: CartLine) => CartLine) =>
        patch((t) => ({ ...t, lines: t.lines.map((l) => (l.lid === lid ? fn(l) : l)) }))

      return {
        tabs: [initial],
        activeId: initial.id,
        seq: 1,

        addTab() {
          const n = get().seq + 1
          const t = newTab(n)
          set((s) => ({ tabs: [...s.tabs, t], activeId: t.id, seq: n }))
        },
        closeTab(id) {
          set((s) => {
            if (s.tabs.length <= 1) return s
            const idx = s.tabs.findIndex((t) => t.id === id)
            const tabs = s.tabs.filter((t) => t.id !== id)
            const activeId = s.activeId === id ? tabs[Math.max(0, idx - 1)].id : s.activeId
            return { tabs, activeId }
          })
        },
        setActive(id) {
          if (get().tabs.some((t) => t.id === id)) set({ activeId: id })
        },

        addItem(item) {
          const unitId = item.unit_id ?? 0
          const existing = get().tabs.find((t) => t.id === get().activeId)?.lines.find((l) => l.unit_id === unitId)
          if (existing) {
            patchLine(existing.lid, (l) => ({ ...l, qty: l.qty + 1 }))
            return existing.lid
          }
          const line: CartLine = {
            lid: crypto.randomUUID(),
            unit_id: unitId,
            product_id: item.product_id ?? 0,
            product_name: item.product_name ?? '',
            unit_name: item.unit_name ?? '',
            factor: item.factor ?? 1,
            price: item.price ?? 0,
            qty: 1,
            discount: 0,
            units: [{ unit_id: unitId, name: item.unit_name ?? '', factor: item.factor ?? 1, price: item.price ?? 0 }],
            nearest_expiry: item.nearest_expiry ?? null,
            available_base_qty: item.available_base_qty ?? 0,
          }
          patch((t) => ({ ...t, lines: [...t.lines, line] }))
          return line.lid
        },
        setQty(lid, qty) {
          patchLine(lid, (l) => ({ ...l, qty: Math.max(1, Math.min(9999, Math.trunc(qty) || 1)) }))
        },
        removeLine(lid) {
          patch((t) => ({ ...t, lines: t.lines.filter((l) => l.lid !== lid) }))
        },
        setLineUnits(lid, units) {
          patchLine(lid, (l) => ({ ...l, units: units.length ? units : l.units }))
        },
        changeUnit(lid, unitId) {
          patch((t) => {
            const line = t.lines.find((l) => l.lid === lid)
            const u = line?.units.find((x) => x.unit_id === unitId)
            if (!line || !u || line.unit_id === unitId) return t
            const changed: CartLine = { ...line, unit_id: u.unit_id, unit_name: u.name, factor: u.factor, price: u.price }
            // Đổi sang ĐVT đã có dòng khác → gộp số lượng.
            const other = t.lines.find((l) => l.lid !== lid && l.unit_id === unitId)
            if (other) {
              return {
                ...t,
                lines: t.lines
                  .filter((l) => l.lid !== lid)
                  .map((l) => (l.lid === other.lid ? { ...l, qty: l.qty + line.qty, discount: l.discount + line.discount } : l)),
              }
            }
            return { ...t, lines: t.lines.map((l) => (l.lid === lid ? changed : l)) }
          })
        },
        setLineDiscount(lid, amount) {
          patchLine(lid, (l) => ({ ...l, discount: Math.max(0, Math.trunc(amount) || 0) }))
        },
        setOrderDiscount(amount) {
          patch((t) => ({ ...t, orderDiscount: Math.max(0, Math.trunc(amount) || 0) }))
        },
        setCustomer(customer) {
          patch((t) => ({ ...t, customer }))
        },
        setNote(note) {
          patch((t) => ({ ...t, note }))
        },
        applyPrices(prices) {
          patch((t) => ({
            ...t,
            lines: t.lines.map((l) => {
              const p = prices[l.unit_id]
              return {
                ...l,
                price: p ?? l.price,
                units: l.units.map((u) => (prices[u.unit_id] != null ? { ...u, price: prices[u.unit_id] } : u)),
              }
            }),
          }))
        },
        finishActive() {
          const { tabs, activeId } = get()
          if (tabs.length > 1) get().closeTab(activeId)
          else patch((t) => ({ ...t, lines: [], customer: null, orderDiscount: 0, note: '' }))
        },
      }
    },
    {
      name: CART_STORAGE_KEY,
      version: 1,
      partialize: (s) => ({ tabs: s.tabs, activeId: s.activeId, seq: s.seq }),
    },
  ),
)

export function selectActive(s: Pick<CartState, 'tabs' | 'activeId'>): OrderTab {
  return s.tabs.find((t) => t.id === s.activeId) ?? s.tabs[0]
}
