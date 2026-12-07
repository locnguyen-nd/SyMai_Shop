import { ApiError, newIdempotencyKey, unwrap } from '@symai/api'
import { api } from './api'
import { env } from './env'
import { useAuth } from '../auth/store'

export type PrinterKind = 'NETWORK_AGENT' | 'BLUETOOTH_WEB' | 'BLUETOOTH_RAWBT' | 'BROWSER'
export interface PrinterRow {
  id: number
  name: string
  kind: PrinterKind
  paper_mm: 58 | 80
  host?: string | null
  port?: number
  agent_id?: number | null
  agent_online?: boolean | null
  ble_name?: string | null
  is_default?: boolean
}

export type PrintVia = 'agent' | 'ble' | 'rawbt' | 'browser'
export interface PrintOutcome {
  via: PrintVia
  /** Thông báo ngắn cho thu ngân. */
  message: string
  /** `browser` = người gọi tự mở hộp thoại in (window.print). */
  needsBrowserPrint?: boolean
}

/** Chọn máy in: theo id, ngược lại máy mặc định, ngược lại máy đầu tiên. */
export function pickPrinter(list: PrinterRow[], id?: number): PrinterRow | undefined {
  return (id != null ? list.find((p) => p.id === id) : undefined) ?? list.find((p) => p.is_default) ?? list[0]
}

/** Gọi print_ble/print_rawbt phải bật cờ; không bật → rơi về hộp thoại in của trình duyệt. */
export function effectiveKind(p: PrinterRow | undefined, flags?: { print_ble?: boolean; print_rawbt?: boolean }): PrinterKind {
  if (!p) return 'BROWSER'
  if (p.kind === 'BLUETOOTH_WEB' && !flags?.print_ble) return 'BROWSER'
  if (p.kind === 'BLUETOOTH_RAWBT' && !flags?.print_rawbt) return 'BROWSER'
  if (p.kind === 'BLUETOOTH_WEB' && !('bluetooth' in navigator)) return 'BROWSER'
  return p.kind
}

// ---------- ESC/POS bytes từ server ----------
export async function fetchEscpos(orderId: number, paper: 58 | 80): Promise<Uint8Array> {
  const token = useAuth.getState().token
  const res = await fetch(`${env.apiBase}/orders/${orderId}/receipt?format=escpos&paper=${paper}`, {
    credentials: 'include',
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  })
  if (!res.ok) throw new ApiError(res.status, { title: 'Không lấy được dữ liệu in' })
  return new Uint8Array(await res.arrayBuffer())
}

export function toBase64(bytes: Uint8Array): string {
  let s = ''
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(s)
}

/** Chia mảng byte thành các gói ≤ `size` (BLE giới hạn ~20 byte khi MTU mặc định). */
export function chunk(bytes: Uint8Array, size = 100): Uint8Array[] {
  const out: Uint8Array[] = []
  for (let i = 0; i < bytes.length; i += size) out.push(bytes.subarray(i, i + size))
  return out
}

// ---------- Web Bluetooth (BLE, Android Chrome) ----------
/** UUID dịch vụ in phổ biến của máy in nhiệt BLE (K58/K80 giá rẻ). */
export const BLE_SERVICES = [
  '000018f0-0000-1000-8000-00805f9b34fb',
  '0000ff00-0000-1000-8000-00805f9b34fb',
  '0000ffe0-0000-1000-8000-00805f9b34fb',
  'e7810a71-73ae-499d-8c15-faa9aef0c3f2',
  '49535343-fe7d-4ae5-8fa9-9fafd205e455',
]

interface BleChar { properties: { write: boolean; writeWithoutResponse: boolean }; writeValueWithResponse?(v: BufferSource): Promise<void>; writeValueWithoutResponse?(v: BufferSource): Promise<void>; writeValue(v: BufferSource): Promise<void> }
interface BleServer { getPrimaryServices(): Promise<{ getCharacteristics(): Promise<BleChar[]> }[]> }
interface BleDevice { id: string; name?: string; gatt?: { connected: boolean; connect(): Promise<BleServer>; disconnect(): void } }
interface BleApi { requestDevice(o: unknown): Promise<BleDevice>; getDevices?(): Promise<BleDevice[]> }

const deviceCache = new Map<number, BleDevice>()

async function bleDevice(p: PrinterRow): Promise<BleDevice> {
  const bt = (navigator as unknown as { bluetooth: BleApi }).bluetooth
  const cached = deviceCache.get(p.id)
  if (cached) return cached
  const known = (await bt.getDevices?.().catch(() => [])) ?? []
  const hit = known.find((d) => (p.ble_name ? d.name === p.ble_name : false))
  const dev = hit ?? (await bt.requestDevice(p.ble_name ? { filters: [{ name: p.ble_name }], optionalServices: BLE_SERVICES } : { acceptAllDevices: true, optionalServices: BLE_SERVICES }))
  deviceCache.set(p.id, dev)
  return dev
}

/** Ghi byte ESC/POS qua BLE. Phải gọi từ cử chỉ người dùng lần đầu (Chrome yêu cầu để chọn máy). */
export async function printBle(p: PrinterRow, bytes: Uint8Array): Promise<void> {
  const dev = await bleDevice(p)
  const server = await dev.gatt!.connect()
  let target: BleChar | undefined
  for (const svc of await server.getPrimaryServices()) {
    for (const c of await svc.getCharacteristics()) {
      if (c.properties.write || c.properties.writeWithoutResponse) { target = c; break }
    }
    if (target) break
  }
  if (!target) throw new Error('Máy in Bluetooth này không có kênh ghi dữ liệu. Thử RawBT hoặc in qua trình duyệt.')
  for (const part of chunk(bytes, 100)) {
    if (target.properties.writeWithoutResponse && target.writeValueWithoutResponse) await target.writeValueWithoutResponse(part as BufferSource)
    else await target.writeValue(part as BufferSource)
    await new Promise((r) => setTimeout(r, 20))
  }
}

/** RawBT (Android, Bluetooth Classic): mở app qua intent URL `rawbt:base64,...`. */
export function rawbtUrl(bytes: Uint8Array): string {
  return `rawbt:base64,${toBase64(bytes)}`
}

// ---------- Máy in mạng qua Print Agent ----------
export async function printViaAgent(orderId: number, printerId: number, key = newIdempotencyKey(), docType: 'RECEIPT' | 'PACKING_SLIP' = 'RECEIPT') {
  return unwrap(api.POST('/print/jobs', { params: { header: { 'Idempotency-Key': key } }, body: { doc_type: docType, ref_id: orderId, printer_id: printerId, copies: 1 } }))
}

/** Chờ job in xong (poll 1s, tối đa `maxMs`). */
export async function waitJob(id: number, maxMs = 20_000): Promise<{ status: string; error?: string | null }> {
  const t0 = Date.now()
  for (;;) {
    const j = await unwrap(api.GET('/print/jobs/{id}', { params: { path: { id } } }))
    if (j.status === 'PRINTED' || j.status === 'FAILED' || j.status === 'CANCELLED') return { status: j.status, error: j.error }
    if (Date.now() - t0 > maxMs) return { status: j.status ?? 'QUEUED', error: j.error }
    await new Promise((r) => setTimeout(r, 1000))
  }
}

export async function listPrinters(): Promise<PrinterRow[]> {
  return (await unwrap(api.GET('/print/printers'))) as unknown as PrinterRow[]
}

/**
 * In hóa đơn của đơn `orderId` qua máy in đã cấu hình (F-14).
 * Trả `needsBrowserPrint` khi cần người gọi mở window.print() (máy in loại Trình duyệt, chưa cấu hình, hoặc cờ BLE/RawBT tắt).
 */
export async function printReceipt(orderId: number, opts: { printerId?: number; flags?: { print_ble?: boolean; print_rawbt?: boolean }; printers?: PrinterRow[] } = {}): Promise<PrintOutcome> {
  let list = opts.printers
  if (!list) {
    try { list = await listPrinters() } catch { list = [] }
  }
  const p = pickPrinter(list, opts.printerId)
  const kind = effectiveKind(p, opts.flags)
  if (!p || kind === 'BROWSER') return { via: 'browser', message: 'Mở hộp thoại in của trình duyệt', needsBrowserPrint: true }
  if (kind === 'NETWORK_AGENT') {
    const job = await printViaAgent(orderId, p.id)
    // Agent offline: job đã xếp hàng, không bắt thu ngân chờ.
    if (p.agent_online === false) return { via: 'agent', message: `Đã xếp lệnh in; Print Agent của "${p.name}" đang offline nên chưa ra giấy` }
    const r = await waitJob(job.id!)
    if (r.status === 'PRINTED') return { via: 'agent', message: `Đã in qua "${p.name}"` }
    if (r.status === 'FAILED') throw new Error(r.error ? `In lỗi: ${r.error}` : `Máy in "${p.name}" báo lỗi`)
    return { via: 'agent', message: p.agent_online === false ? `Đã xếp lệnh in; Print Agent của "${p.name}" đang offline nên chưa ra giấy` : `Đã gửi lệnh in tới "${p.name}"` }
  }
  const bytes = await fetchEscpos(orderId, p.paper_mm)
  if (kind === 'BLUETOOTH_WEB') {
    await printBle(p, bytes)
    return { via: 'ble', message: `Đã in qua Bluetooth "${p.name}"` }
  }
  window.location.href = rawbtUrl(bytes)
  return { via: 'rawbt', message: 'Đã chuyển sang ứng dụng RawBT để in' }
}
