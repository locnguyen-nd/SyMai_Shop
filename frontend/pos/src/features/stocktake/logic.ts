import type { Schemas } from '@symai/api'

export type Line = Schemas['VarianceLine']

/** Một lượt quét/đếm chờ gửi (hàng đợi offline lưu localStorage). qty theo `unit`, âm = hoàn tác. */
export interface PendingScan {
  client_scan_id: string
  stocktake_id: number
  product_id: number
  product_name: string
  unit_id: number
  unit_name: string
  factor: number
  batch_id: number | null
  batch_code: string
  expiry_date: string | null
  qty: number
  barcode?: string
  device_id: string
  queued_at: number
}

export const QUEUE_KEY = 'symai.stocktake.queue.v1'
export const DEVICE_KEY = 'symai.stocktake.device'

type KV = Pick<Storage, 'getItem' | 'setItem'>

export function loadQueue(storage: KV = localStorage): PendingScan[] {
  try {
    const v = JSON.parse(storage.getItem(QUEUE_KEY) ?? '[]')
    return Array.isArray(v) ? (v as PendingScan[]) : []
  } catch {
    return []
  }
}
const saveQueue = (q: PendingScan[], storage: KV) => storage.setItem(QUEUE_KEY, JSON.stringify(q))

/** Thêm vào hàng đợi; trùng client_scan_id thì bỏ qua (an toàn khi gọi lại). */
export function enqueue(scan: PendingScan, storage: KV = localStorage): PendingScan[] {
  const q = loadQueue(storage)
  if (!q.some((s) => s.client_scan_id === scan.client_scan_id)) q.push(scan)
  saveQueue(q, storage)
  return q
}

export function dequeue(id: string, storage: KV = localStorage): PendingScan[] {
  const q = loadQueue(storage).filter((s) => s.client_scan_id !== id)
  saveQueue(q, storage)
  return q
}

export const pendingOf = (stocktakeId: number, storage: KV = localStorage) =>
  loadQueue(storage).filter((s) => s.stocktake_id === stocktakeId)

export interface FlushResult {
  sent: number
  /** Bị server từ chối vĩnh viễn (409/422...) → đã bỏ khỏi hàng đợi. */
  rejected: { scan: PendingScan; message: string }[]
  /** Còn lại trong hàng đợi (mất mạng / 5xx). */
  remaining: number
}

let flushing = false

/**
 * Gửi lần lượt theo thứ tự. Lỗi mạng/5xx → dừng, giữ nguyên hàng đợi để gửi lại (cùng client_scan_id nên server
 * không cộng 2 lần). 4xx → bỏ lượt đó, báo lại.
 */
export async function flushQueue(
  stocktakeId: number,
  send: (s: PendingScan) => Promise<unknown>,
  storage: KV = localStorage,
): Promise<FlushResult> {
  const res: FlushResult = { sent: 0, rejected: [], remaining: 0 }
  if (flushing) return { ...res, remaining: pendingOf(stocktakeId, storage).length }
  flushing = true
  try {
    for (const scan of pendingOf(stocktakeId, storage)) {
      try {
        await send(scan)
        dequeue(scan.client_scan_id, storage)
        res.sent++
      } catch (e) {
        const status = (e as { status?: number }).status ?? 0
        if (status >= 400 && status < 500 && status !== 401 && status !== 408 && status !== 429) {
          dequeue(scan.client_scan_id, storage)
          res.rejected.push({ scan, message: e instanceof Error ? e.message : 'Bị từ chối' })
          continue
        }
        break
      }
    }
  } finally {
    flushing = false
  }
  res.remaining = pendingOf(stocktakeId, storage).length
  return res
}

export type UndoPlan = { kind: 'cancel'; id: string } | { kind: 'reverse'; scan: PendingScan }

/** Hoàn tác lượt quét gần nhất: chưa gửi → hủy khỏi hàng đợi; đã gửi → tạo lượt qty âm mới (id mới). */
export function planUndo(last: PendingScan, queue: PendingScan[], newId: string, now = Date.now()): UndoPlan {
  if (queue.some((s) => s.client_scan_id === last.client_scan_id)) return { kind: 'cancel', id: last.client_scan_id }
  return { kind: 'reverse', scan: { ...last, client_scan_id: newId, qty: -last.qty, queued_at: now } }
}

/** Công thức J-03. */
export function calcVariance(qtySnapshot: number, movedSince: number, counted: number | null | undefined, unitCost?: number | null) {
  const expected = qtySnapshot + movedSince
  const variance = counted == null ? null : counted - expected
  const value = variance == null || unitCost == null ? null : variance * unitCost
  return { expected, variance, value }
}

export const sameBatch = (l: Line, s: PendingScan) =>
  l.product_id === s.product_id &&
  (s.batch_id != null ? l.batch_id === s.batch_id : l.batch_id == null && l.batch_code === s.batch_code && (l.expiry_date ?? null) === s.expiry_date)

/**
 * Chồng các lượt chưa gửi lên dòng bảng lệch → số đếm hiển thị ngay (cộng dồn, không âm).
 * Dòng chưa tồn tại (lô mới) được thêm vào cuối.
 */
export function overlayPending(lines: Line[], pending: PendingScan[]): Line[] {
  const out = lines.map((l) => ({ ...l }))
  const delta = new Map<Line, number>()
  for (const s of pending) {
    let target = out.find((l) => sameBatch(l, s))
    if (!target) {
      // Lô mới được quét trong phiên (đã có trên server hoặc chỉ ở hàng đợi) khớp theo (SP, số lô, HSD).
      target = out.find((l) => l.product_id === s.product_id && l.batch_code === s.batch_code && (l.expiry_date ?? null) === s.expiry_date)
    }
    if (!target) {
      target = {
        product_id: s.product_id, product_name: s.product_name, batch_id: null, batch_code: s.batch_code, expiry_date: s.expiry_date,
        qty_snapshot: 0, moved_since: 0, expected_qty: 0, counted_qty: null, variance: null, variance_value: null,
      }
      out.push(target)
    }
    delta.set(target, (delta.get(target) ?? 0) + s.qty * s.factor)
  }
  for (const [l, d] of delta) {
    const counted = Math.max(0, (l.counted_qty ?? 0) + d)
    const c = calcVariance(l.qty_snapshot ?? 0, l.moved_since ?? 0, counted)
    l.counted_qty = counted
    l.variance = c.variance
    l.variance_value = null // giá trị chỉ do server tính
  }
  return out
}

export type VarFilter = 'diff' | 'uncounted' | 'all'

export function filterLines(lines: Line[], f: VarFilter): Line[] {
  if (f === 'uncounted') return lines.filter((l) => l.counted_qty == null)
  if (f === 'diff') return lines.filter((l) => l.counted_qty != null && (l.variance ?? 0) !== 0)
  return lines
}

export function summarize(lines: Line[]) {
  const counted = lines.filter((l) => l.counted_qty != null)
  return {
    lines: lines.length,
    counted: counted.length,
    uncounted: lines.length - counted.length,
    short: counted.filter((l) => (l.variance ?? 0) < 0).length,
    over: counted.filter((l) => (l.variance ?? 0) > 0).length,
  }
}

/** +3 / −2 / 0 (dấu trừ Unicode cho dễ đọc). */
export function fmtDelta(n: number | null | undefined): string {
  if (n == null) return '—'
  return n > 0 ? `+${n}` : n < 0 ? `−${Math.abs(n)}` : '0'
}

export function deviceId(storage: KV = localStorage): string {
  let id = storage.getItem(DEVICE_KEY)
  if (!id) {
    id = `dev-${crypto.randomUUID().slice(0, 8)}`
    storage.setItem(DEVICE_KEY, id)
  }
  return id
}
