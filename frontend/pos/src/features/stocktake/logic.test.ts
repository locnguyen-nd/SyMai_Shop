import { describe, expect, it, vi } from 'vitest'
import {
  calcVariance, deviceId, dequeue, enqueue, filterLines, flushQueue, fmtDelta, loadQueue, overlayPending, pendingOf, planUndo,
  summarize, type Line, type PendingScan,
} from './logic'

const scan = (o: Partial<PendingScan> = {}): PendingScan => ({
  client_scan_id: crypto.randomUUID(), stocktake_id: 1, product_id: 1, product_name: 'Meiji 0', unit_id: 101, unit_name: 'Lon', factor: 1,
  batch_id: 2, batch_code: 'MJ2411C', expiry_date: '2027-01-01', qty: 1, device_id: 'd', queued_at: 0, ...o,
})
const line = (o: Partial<Line> = {}): Line => ({
  product_id: 1, product_name: 'Meiji 0', batch_id: 2, batch_code: 'MJ2411C', expiry_date: '2027-01-01',
  qty_snapshot: 5, moved_since: -1, expected_qty: 4, counted_qty: null, variance: null, variance_value: null, ...o,
})

describe('calcVariance (J-03)', () => {
  it('dự kiến = snapshot + biến động; lệch = đếm − dự kiến', () => {
    expect(calcVariance(10, -2, 7, 1000)).toEqual({ expected: 8, variance: -1, value: -1000 })
    expect(calcVariance(7, 0, 7)).toEqual({ expected: 7, variance: 0, value: null })
  })
  it('chưa đếm → không có chênh lệch', () => {
    expect(calcVariance(7, 0, null, 500)).toEqual({ expected: 7, variance: null, value: null })
  })
  it('lô mới: snapshot 0', () => {
    expect(calcVariance(0, 0, 4, 100).variance).toBe(4)
  })
  it('fmtDelta', () => {
    expect([fmtDelta(3), fmtDelta(-2), fmtDelta(0), fmtDelta(null)]).toEqual(['+3', '−2', '0', '—'])
  })
})

describe('overlayPending: cộng dồn & hoàn tác', () => {
  it('cộng dồn nhiều lượt, quy đổi theo hệ số đơn vị', () => {
    const r = overlayPending([line({ counted_qty: 1 })], [scan({ qty: 2 }), scan({ qty: 1, factor: 6, unit_name: 'Thùng' })])
    expect(r[0].counted_qty).toBe(1 + 2 + 6)
    expect(r[0].variance).toBe(9 - 4)
  })
  it('lượt âm (hoàn tác) trừ lại, không xuống dưới 0', () => {
    const r = overlayPending([line({ counted_qty: 2 })], [scan({ qty: 3 }), scan({ qty: -10 })])
    expect(r[0].counted_qty).toBe(0)
  })
  it('dòng chưa đếm bắt đầu từ 0', () => {
    expect(overlayPending([line()], [scan({ qty: 2 })])[0].counted_qty).toBe(2)
  })
  it('lô mới chỉ ở hàng đợi → thêm dòng, gộp theo (SP, số lô, HSD)', () => {
    const p = { batch_id: null, batch_code: 'NEW1', expiry_date: '2028-01-05' }
    const r = overlayPending([line()], [scan({ ...p, qty: 2 }), scan({ ...p, qty: 3 })])
    expect(r).toHaveLength(2)
    expect(r[1]).toMatchObject({ batch_id: null, batch_code: 'NEW1', counted_qty: 5, variance: 5 })
  })
  it('không đổi dữ liệu gốc', () => {
    const l = line({ counted_qty: 1 })
    overlayPending([l], [scan({ qty: 5 })])
    expect(l.counted_qty).toBe(1)
  })
})

describe('lọc & tổng hợp', () => {
  const lines = [
    line({ batch_id: 1, counted_qty: 4, variance: 0 }),
    line({ batch_id: 2, counted_qty: 3, variance: -1 }),
    line({ batch_id: 3, counted_qty: 6, variance: 2 }),
    line({ batch_id: 4 }),
  ]
  it('chỉ lệch / chưa đếm / tất cả', () => {
    expect(filterLines(lines, 'diff').map((l) => l.batch_id)).toEqual([2, 3])
    expect(filterLines(lines, 'uncounted').map((l) => l.batch_id)).toEqual([4])
    expect(filterLines(lines, 'all')).toHaveLength(4)
  })
  it('summarize', () => {
    expect(summarize(lines)).toEqual({ lines: 4, counted: 3, uncounted: 1, short: 1, over: 1 })
  })
})

describe('hàng đợi offline', () => {
  it('enqueue lưu localStorage và bỏ qua id trùng', () => {
    const s = scan()
    enqueue(s)
    enqueue(s)
    expect(loadQueue()).toHaveLength(1)
    expect(pendingOf(1)).toHaveLength(1)
    expect(pendingOf(2)).toHaveLength(0)
    dequeue(s.client_scan_id)
    expect(loadQueue()).toHaveLength(0)
  })
  it('mất mạng → giữ hàng đợi, có mạng → gửi lại đúng thứ tự', async () => {
    const [a, b] = [scan(), scan()]
    enqueue(a)
    enqueue(b)
    const offline = vi.fn().mockRejectedValue(Object.assign(new Error('net'), { status: 0 }))
    const r1 = await flushQueue(1, offline)
    expect(r1).toMatchObject({ sent: 0, remaining: 2 })
    expect(offline).toHaveBeenCalledTimes(1) // dừng ở lỗi đầu tiên
    const sentIds: string[] = []
    const r2 = await flushQueue(1, async (s) => void sentIds.push(s.client_scan_id))
    expect(r2).toMatchObject({ sent: 2, remaining: 0 })
    expect(sentIds).toEqual([a.client_scan_id, b.client_scan_id])
  })
  it('5xx giữ lại; 409 bỏ lượt đó và báo', async () => {
    const [a, b] = [scan(), scan()]
    enqueue(a)
    enqueue(b)
    const r1 = await flushQueue(1, () => Promise.reject(Object.assign(new Error('boom'), { status: 503 })))
    expect(r1.remaining).toBe(2)
    const r2 = await flushQueue(1, (s) =>
      s.client_scan_id === a.client_scan_id ? Promise.reject(Object.assign(new Error('Phiên đã khóa'), { status: 409 })) : Promise.resolve(),
    )
    expect(r2.rejected).toHaveLength(1)
    expect(r2.rejected[0].message).toBe('Phiên đã khóa')
    expect(r2).toMatchObject({ sent: 1, remaining: 0 })
  })
})

describe('hoàn tác lượt gần nhất', () => {
  it('chưa gửi → hủy khỏi hàng đợi', () => {
    const s = scan({ qty: 2 })
    expect(planUndo(s, [s], 'x')).toEqual({ kind: 'cancel', id: s.client_scan_id })
  })
  it('đã gửi → lượt qty âm với id mới', () => {
    const s = scan({ qty: 2 })
    const p = planUndo(s, [], 'new-id', 5)
    expect(p).toMatchObject({ kind: 'reverse', scan: { client_scan_id: 'new-id', qty: -2, batch_id: 2, queued_at: 5 } })
  })
})

describe('deviceId', () => {
  it('ổn định giữa các lần gọi', () => {
    expect(deviceId()).toBe(deviceId())
  })
})
