import { useEffect, useState } from 'react'
import { API_URL } from './config'
import type { Flash, Label, Product } from './types'

/**
 * Lớp phủ giá/tồn "tươi" (P0-3). HTML build lúc 03:00 có thể cũ; client hỏi `GET /store/availability?slugs=`
 * (CDN cache 60s) rồi ghi đè: in_stock, price, compare_at_price, flash, labels, far_expiry_label.
 * Gom nhiều thẻ vào 1 request (≤ 50 slug), cache 60s trong bộ nhớ + sessionStorage; lỗi/404 → giữ dữ liệu build.
 */
export interface FreshItem {
  slug: string
  units?: { unit_id: number; price?: number; compare_at_price?: number | null; in_stock?: boolean }[]
  flash?: (Omit<Flash, 'server_now'> & { server_now?: string }) | null
  labels?: Label[]
  far_expiry_label?: string | null
}
const TTL = 60_000
const BATCH = 50
const KEY = 'symai.fresh.v1'

const enabled = () => typeof window !== 'undefined' && (import.meta.env.MODE === 'mock' || !!import.meta.env.PUBLIC_API_URL)

const mem = new Map<string, { at: number; item: FreshItem | null }>()
let hydrated = false
function hydrate() {
  if (hydrated) return
  hydrated = true
  try {
    const raw = JSON.parse(sessionStorage.getItem(KEY) ?? '{}') as Record<string, { at: number; item: FreshItem | null }>
    for (const [k, v] of Object.entries(raw)) if (Date.now() - v.at < TTL) mem.set(k, v)
  } catch {
    /* bỏ qua */
  }
}
function persist() {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(Object.fromEntries(mem)))
  } catch {
    /* private mode */
  }
}

let queue = new Set<string>()
let timer: ReturnType<typeof setTimeout> | undefined
const waiters = new Map<string, Set<() => void>>()

async function flush() {
  const slugs = [...queue]
  queue = new Set()
  timer = undefined
  for (let i = 0; i < slugs.length; i += BATCH) {
    const chunk = slugs.slice(i, i + BATCH)
    let items: FreshItem[] = []
    try {
      const res = await fetch(`${API_URL}/store/availability?slugs=${encodeURIComponent(chunk.join(','))}`, { headers: { Accept: 'application/json' } })
      if (res.ok) items = ((await res.json()) as { items?: FreshItem[] }).items ?? []
    } catch {
      /* mạng lỗi: giữ dữ liệu build */
    }
    const got = new Map(items.map((x) => [x.slug, x]))
    const at = Date.now()
    for (const s of chunk) {
      mem.set(s, { at, item: got.get(s) ?? null })
      waiters.get(s)?.forEach((fn) => fn())
    }
  }
  persist()
}

function request(slug: string) {
  hydrate()
  const hit = mem.get(slug)
  if (hit && Date.now() - hit.at < TTL) return
  queue.add(slug)
  timer ??= setTimeout(flush, 40)
}

export function mergeFresh(p: Product, f: FreshItem | null | undefined): Product {
  if (!f) return p
  const byId = new Map((f.units ?? []).map((u) => [u.unit_id, u]))
  return {
    ...p,
    units: p.units.map((u) => {
      const n = byId.get(u.unit_id)
      return n
        ? { ...u, price: n.price ?? u.price, compare_at_price: n.compare_at_price === undefined ? u.compare_at_price : n.compare_at_price, in_stock: n.in_stock ?? u.in_stock }
        : u
    }),
    flash: f.flash === undefined ? p.flash : f.flash ? { ...f.flash, server_now: f.flash.server_now ?? new Date().toISOString() } : null,
    labels: f.labels ?? p.labels,
    far_expiry_label: f.far_expiry_label === undefined ? p.far_expiry_label : f.far_expiry_label,
  }
}

/** Trả về sản phẩm đã phủ dữ liệu tươi (lần render đầu = dữ liệu build, khớp HTML SSG). */
export function useFresh(p: Product): Product {
  const [, bump] = useState(0)
  useEffect(() => {
    if (!enabled()) return
    const rerender = () => bump((n) => n + 1)
    let set = waiters.get(p.slug)
    if (!set) waiters.set(p.slug, (set = new Set()))
    set.add(rerender)
    request(p.slug)
    if (mem.get(p.slug)) rerender()
    return () => void set!.delete(rerender)
  }, [p.slug])
  return enabled() ? mergeFresh(p, mem.get(p.slug)?.item) : p
}
