import { http, HttpResponse } from 'msw'
import { users } from './data'
import { API, SESSION_KEY, problem, requireAuth, store, tokenFor } from './util'

/**
 * F-06 cài đặt + F-15 đăng nhập PIN (O-09). Spec chưa có GET/PUT /settings, GET /users, GET /print/printers mock
 * → mock tự định nghĩa (ghi "Spec issue"). Mật khẩu/PIN chỉ tồn tại trong mock.
 */
const iso = (d = 0) => new Date(Date.now() + d * 86_400_000).toISOString()

const settings = {
  shop: { name: 'Sỹ Mai Shop', address: '12 Nguyễn Trãi, Q.1, TP.HCM', phone: '0901234567', tax_code: '', receipt_footer: 'Cảm ơn quý khách — đổi trả trong 30 ngày với hóa đơn.' },
  bank: { bank_bin: '970436', bank_name: 'Vietcombank', account_no: '0011001234567', account_name: 'NGUYEN THI MAI' },
  notifications: { zalo_enabled: true, messenger_enabled: false, notify_new_web_order: true, notify_low_stock: true, notify_near_expiry: true, owner_zalo_phone: '0901234567' },
  thresholds: {
    staff_max_discount_pct: 5,
    return_days: 30,
    ocr_daily_limit: 20,
    cost_variance_pct: 10,
    pin_max_attempts: 5,
    pin_lock_minutes: 15,
  },
  loyalty: {
    points_per_vnd: 10000,
    redeem_value: 100,
    tiers: [
      { code: 'MEMBER', name: 'Thành viên', min_spend_12m: 0, earn_multiplier: 1 },
      { code: 'SILVER', name: 'Bạc', min_spend_12m: 5_000_000, earn_multiplier: 1.2 },
      { code: 'GOLD', name: 'Vàng', min_spend_12m: 15_000_000, earn_multiplier: 1.5 },
      { code: 'DIAMOND', name: 'Kim cương', min_spend_12m: 40_000_000, earn_multiplier: 2 },
    ],
  },
  flags: { voucher: true, flash_sale: true, web_redeem: false, print_ble: false, print_rawbt: false },
}

interface Printer {
  id: number
  name: string
  kind: 'NETWORK_AGENT' | 'BLUETOOTH_WEB' | 'BLUETOOTH_RAWBT' | 'BROWSER'
  paper_mm: 58 | 80
  host: string | null
  port: number
  agent_id: number | null
  is_default: boolean
}
const printers: Printer[] = [{ id: 1, name: 'Quầy chính (K80)', kind: 'BROWSER', paper_mm: 80, host: null, port: 9100, agent_id: null, is_default: true }]
let printerSeq = 1

const pins = new Map<number, string>([[1, '1234'], [2, '2468']])
const attempts = new Map<number, { fails: number; lockedUntil: number }>()
interface Device { id: number; name: string; token: string; created_at: string }
// Thiết bị tin cậy giữ qua lần tải lại trang (mock chạy trong trình duyệt, state module mất khi reload).
const DEV_KEY = 'symai.mock.devices'
const devices: Device[] = (() => {
  try {
    return JSON.parse(store.get(DEV_KEY) ?? '[]') as Device[]
  } catch {
    return []
  }
})()
const saveDevices = () => store.set(DEV_KEY, JSON.stringify(devices))
let deviceSeq = devices.reduce((m, d) => Math.max(m, d.id), 0)

/** 423 LOCKED (spec /auth/pin) — không có trong enum ProblemCode nên dựng trực tiếp. */
const locked = (title: string) =>
  HttpResponse.json({ type: 'https://api.symaishop.vn/errors/locked', title, status: 423, code: 'LOCKED' }, { status: 423, headers: { 'Content-Type': 'application/problem+json' } })

const validPin = (p: unknown): p is string => typeof p === 'string' && /^[0-9]{4,6}$/.test(p)

export const settingsHandlers = [
  http.get(`${API}/settings`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json(settings)
  }),
  http.put(`${API}/settings`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as Partial<typeof settings>
    const t = b.thresholds
    if (t && (t.staff_max_discount_pct < 0 || t.staff_max_discount_pct > 100 || t.return_days < 0 || t.pin_max_attempts < 3))
      return problem(422, 'VALIDATION_ERROR', 'Ngưỡng không hợp lệ', { errors: [{ field: 'thresholds', message: 'Kiểm tra giảm giá 0–100%, số lần sai PIN ≥ 3' }] })
    Object.assign(settings, b)
    return HttpResponse.json(settings)
  }),

  http.get(`${API}/users`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json({ items: users.map((u) => ({ ...u, has_pin: pins.has(u.id!), locked: (attempts.get(u.id!)?.lockedUntil ?? 0) > Date.now() })) })
  }),
  http.put(`${API}/users/:id/pin`, async ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const id = Number(params.id)
    const b = (await request.json()) as { pin?: string; password?: string }
    if (!validPin(b.pin)) return problem(422, 'VALIDATION_ERROR', 'PIN gồm 4–6 chữ số', { errors: [{ field: 'pin', message: 'PIN gồm 4–6 chữ số' }] })
    // OWNER đặt lại cho ai cũng được; người khác chỉ đổi PIN của chính mình (cần mật khẩu).
    if (a.user.role !== 'OWNER' && (a.user.id !== id || b.password !== 'demo1234')) return problem(403, 'FORBIDDEN', 'Không đủ quyền hoặc sai mật khẩu')
    pins.set(id, b.pin)
    attempts.delete(id)
    return new HttpResponse(null, { status: 204 })
  }),

  http.get(`${API}/auth/devices`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json({ items: devices.map(({ token: _t, ...d }) => d) })
  }),
  http.post(`${API}/auth/devices`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as { name?: string }
    const d = { id: ++deviceSeq, name: b.name?.trim() || `Thiết bị ${deviceSeq}`, token: `dev.${Date.now()}.${deviceSeq}`, created_at: iso() }
    devices.push(d)
    saveDevices()
    return HttpResponse.json({ id: d.id, device_token: d.token }, { status: 201 })
  }),
  http.delete(`${API}/auth/devices/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const i = devices.findIndex((d) => String(d.id) === params.id)
    if (i >= 0) devices.splice(i, 1)
    saveDevices()
    return new HttpResponse(null, { status: 204 })
  }),
  http.get(`${API}/auth/pin/staff-list`, ({ request }) => {
    const tok = request.headers.get('X-Device-Token')
    if (!tok || !devices.some((d) => d.token === tok)) return problem(401, 'UNAUTHORIZED', 'Thiết bị chưa được tin cậy')
    return HttpResponse.json(users.map((u) => ({ id: u.id, full_name: u.full_name, role: u.role })))
  }),
  http.post(`${API}/auth/pin`, async ({ request }) => {
    const b = (await request.json()) as { user_id?: number; pin?: string; device_token?: string }
    if (!devices.some((d) => d.token === b.device_token)) return problem(401, 'UNAUTHORIZED', 'Thiết bị chưa được tin cậy hoặc đã bị thu hồi')
    const u = users.find((x) => x.id === b.user_id)
    if (!u) return problem(401, 'UNAUTHORIZED', 'PIN không đúng')
    const st = attempts.get(u.id!) ?? { fails: 0, lockedUntil: 0 }
    const now = Date.now()
    if (st.lockedUntil > now)
      return locked(`Tài khoản bị khóa, thử lại sau ${Math.ceil((st.lockedUntil - now) / 60000)} phút`)
    if (!validPin(b.pin) || pins.get(u.id!) !== b.pin) {
      st.fails += 1
      if (st.fails >= settings.thresholds.pin_max_attempts) {
        st.fails = 0
        st.lockedUntil = now + settings.thresholds.pin_lock_minutes * 60000
        attempts.set(u.id!, st)
        return locked(`Sai quá ${settings.thresholds.pin_max_attempts} lần, khóa ${settings.thresholds.pin_lock_minutes} phút`)
      }
      attempts.set(u.id!, st)
      return problem(401, 'UNAUTHORIZED', `PIN không đúng (còn ${settings.thresholds.pin_max_attempts - st.fails} lần)`)
    }
    attempts.delete(u.id!)
    store.set(SESSION_KEY, String(u.id))
    return HttpResponse.json({ access_token: tokenFor(u.id!), expires_in: 900, user: u })
  }),

  http.get(`${API}/print/printers`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    return HttpResponse.json(printers)
  }),
  http.post(`${API}/print/printers`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as Partial<Printer>
    if (!b.name?.trim() || !b.kind) return problem(422, 'VALIDATION_ERROR', 'Thiếu tên/loại máy in', { errors: [{ field: 'name', message: 'Bắt buộc' }] })
    if (b.kind === 'NETWORK_AGENT' && !b.host) return problem(422, 'VALIDATION_ERROR', 'NETWORK_AGENT cần host', { errors: [{ field: 'host', message: 'Bắt buộc' }] })
    if (b.is_default) printers.forEach((p) => (p.is_default = false))
    const p: Printer = { id: ++printerSeq, name: b.name.trim(), kind: b.kind, paper_mm: b.paper_mm ?? 80, host: b.host ?? null, port: b.port ?? 9100, agent_id: b.agent_id ?? null, is_default: !!b.is_default || printers.length === 0 }
    printers.push(p)
    return HttpResponse.json(p, { status: 201 })
  }),
  http.delete(`${API}/print/printers/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const i = printers.findIndex((p) => String(p.id) === params.id)
    if (i >= 0) printers.splice(i, 1)
    return new HttpResponse(null, { status: 204 })
  }),
  http.post(`${API}/print/printers/:id/test`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json({ id: Date.now(), status: 'QUEUED', kind: 'RECEIPT' }, { status: 202 })
  }),

  // ---------- Migrate KiotViet (mock tiến trình + đối soát) ----------
  http.post(`${API}/migrate/kiotviet/preview`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as { filename?: string; size?: number }
    if (!/\.(xlsx|xls|csv)$/i.test(b.filename ?? '')) return problem(422, 'VALIDATION_ERROR', 'Chỉ nhận .xlsx, .xls hoặc .csv', { errors: [{ field: 'file', message: 'Sai định dạng' }] })
    return HttpResponse.json({
      filename: b.filename,
      rows: { products: 128, customers: 342, suppliers: 3, batches: 141 },
      errors: [
        { sheet: 'SanPham', row: 14, field: 'barcode', message: 'Mã vạch trùng với dòng 9' },
        { sheet: 'SanPham', row: 57, field: 'han_su_dung', message: 'Sản phẩm theo dõi HSD nhưng thiếu ngày' },
        { sheet: 'KhachHang', row: 201, field: 'dien_thoai', message: 'Số điện thoại không hợp lệ' },
      ],
    })
  }),
  http.post(`${API}/migrate/kiotviet/run`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as { dry_run?: boolean }
    return HttpResponse.json({
      dry_run: !!b.dry_run,
      steps: ['Sản phẩm & đơn vị', 'Khách hàng', 'Nhà cung cấp', 'Lô & tồn kho', 'Công nợ & điểm'],
      reconcile: [
        { metric: 'Tổng điểm khách hàng', source: 48_250, imported: 48_250 },
        { metric: 'Công nợ NCC (VND)', source: 15_700_000, imported: 15_700_000 },
        { metric: 'Công nợ khách (VND)', source: 1_550_000, imported: 1_550_000 },
        { metric: 'Tồn kho (đơn vị gốc)', source: 1_284, imported: 1_282 },
      ],
    })
  }),
]
