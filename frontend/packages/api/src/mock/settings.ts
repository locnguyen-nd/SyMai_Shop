import { http, HttpResponse } from 'msw'
import type { components } from '../schema'
import { MOCK_PASSWORD, users } from './data'
import { API, SESSION_KEY, problem, requireAuth, store, tokenFor } from './util'

/**
 * F-06 cài đặt + F-15 đăng nhập PIN (O-09). Spec chưa có GET/PUT /settings, GET /users, GET /print/printers mock
 * → mock tự định nghĩa (ghi "Spec issue"). Mật khẩu/PIN chỉ tồn tại trong mock.
 */
const iso = (d = 0) => new Date(Date.now() + d * 86_400_000).toISOString()

type Settings = components['schemas']['Settings']
const defaults = (): Settings => ({
  shop_name: 'Sỹ Mai Shop',
  shop_phone: '0901234567',
  shop_address: '12 Nguyễn Trãi, Q.1, TP.HCM',
  'bank.bin': '970436',
  'bank.account_no': '0011001234567',
  'bank.account_name': 'NGUYEN THI MAI',
  staff_max_discount_pct: 5,
  return_window_days: 30,
  ocr_daily_limit: 30,
  receipt_price_variance_pct: 10,
  pin_max_attempts: 5,
  pin_lock_minutes: 15,
  reservation_hours: 24,
  zalo_paid_wait_seconds: 30,
  voucher_max_per_phone_per_day: 1,
  loyalty_earn_per_vnd: 10000,
  loyalty_redeem_vnd_per_point: 100,
  loyalty_redeem_max_pct: 50,
  daily_report_time: '21:00',
  notify_zalo_bot_token: '***',
  ocr_provider: 'gemini',
  ocr_api_key: '***',
  einvoice_mode: 'ON_REQUEST',
  einvoice_provider: 'mock',
  einvoice_env: 'sandbox',
  einvoice_model: 'CASH_REGISTER',
  einvoice_client_id: '***',
  einvoice_client_secret: '***',
  einvoice_series: 'C27TYY',
  einvoice_template_code: '2',
  feature_flags: { einvoice: true, voucher: true, flash_sale: true, web_redeem: false, print_ble: false, print_rawbt: false, ocr_receipt: true },
})
const settings: Settings = defaults()
/** Chế độ hiệu lực (cờ tắt = OFF) — mock POS dùng để quyết định tạo hóa đơn. */
export const einvoiceMode = (): string => (settings.feature_flags?.einvoice ? (settings.einvoice_mode ?? 'OFF') : 'OFF')
const SECRETS = ['notify_zalo_bot_token', 'ocr_api_key', 'einvoice_client_id', 'einvoice_client_secret']
const NUM_RANGE: Record<string, [number, number]> = {
  staff_max_discount_pct: [0, 100], return_window_days: [0, 365], ocr_daily_limit: [0, 1000], receipt_price_variance_pct: [0, 100],
  pin_max_attempts: [3, 20], pin_lock_minutes: [1, 1440], reservation_hours: [1, 720], zalo_paid_wait_seconds: [0, 600], voucher_max_per_phone_per_day: [0, 100], loyalty_earn_per_vnd: [1, 10_000_000],
  loyalty_redeem_vnd_per_point: [1, 1_000_000], loyalty_redeem_max_pct: [0, 100],
}
const STR_KEYS = ['shop_name', 'shop_phone', 'shop_address', 'bank.bin', 'bank.account_no', 'bank.account_name', 'daily_report_time', 'notify_zalo_bot_token', 'ocr_provider', 'ocr_api_key', 'einvoice_mode', 'einvoice_provider', 'einvoice_env', 'einvoice_model', 'einvoice_client_id', 'einvoice_client_secret', 'einvoice_provider_account_id', 'einvoice_template_code', 'einvoice_series', 'einvoice_seller_tax_code', 'einvoice_start_date']
const FLAG_KEYS = ['voucher', 'flash_sale', 'web_redeem', 'print_ble', 'print_rawbt', 'ocr_receipt', 'store_events', 'einvoice']

/** Kiểm kiểu theo khóa (spec 0.6.1: khóa lạ → 404, sai kiểu/ngoài khoảng → 422). Trả null nếu hợp lệ. */
export function validateSetting(key: string, value: unknown): 'UNKNOWN' | string | null {
  if (key in NUM_RANGE) {
    const [lo, hi] = NUM_RANGE[key]
    return typeof value === 'number' && Number.isInteger(value) && value >= lo && value <= hi ? null : `${key} phải là số nguyên ${lo}–${hi}`
  }
  if (STR_KEYS.includes(key)) return typeof value === 'string' ? null : `${key} phải là chuỗi`
  if (key === 'feature_flags')
    return value && typeof value === 'object' && Object.entries(value).every(([k, v]) => FLAG_KEYS.includes(k) && typeof v === 'boolean') ? null : 'feature_flags không hợp lệ'
  return 'UNKNOWN'
}
const masked = (): Record<string, unknown> => {
  const out: Record<string, unknown> = { ...settings }
  for (const k of SECRETS) if (out[k]) out[k] = '***'
  return out
}
const setOne = (key: string, value: unknown) => {
  if (key === 'feature_flags') settings.feature_flags = { ...settings.feature_flags, ...(value as object) }
  else if (SECRETS.includes(key) && value === '***') return
  else (settings as Record<string, unknown>)[key] = value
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
const agents = [{ id: 1, name: 'PC quầy (mock)', last_seen_at: null as string | null, online: false }]
let agentSeq = 1
const jobs = new Map<number, { job: { id: number; printer_id: number; doc_type: string; attempts: number; error: null }; polls: number }>()
let jobSeq = 0
function newJob(printerId: number) {
  const job = { id: ++jobSeq, printer_id: printerId, doc_type: 'RECEIPT', attempts: 0, error: null }
  jobs.set(job.id, { job, polls: 0 })
  return { ...job, status: 'QUEUED' }
}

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

const MIGRATE_KINDS = ['products', 'stock', 'customers', 'suppliers', 'loyalty', 'supplier_debt']
const ROWS: Record<string, number> = { products: 128, stock: 141, customers: 342, suppliers: 3, loyalty: 342, supplier_debt: 3 }
type Run = components['schemas']['MigrationRun']
const uploaded = new Set<string>()
const runs: Run[] = []
const runPoll = new Map<number, number>()
let runSeq = 0
const RECON = [
  { check: 'Tổng tồn theo SP (đơn vị gốc)', expected: '1284', actual: '1284', ok: true },
  { check: 'Tổng điểm khách hàng', expected: '48250', actual: '48250', ok: true },
  { check: 'Công nợ NCC (VND)', expected: '15700000', actual: '15700000', ok: true },
  { check: 'Công nợ khách (VND)', expected: '1550000', actual: '1550000', ok: true },
]

const userView = (u: (typeof users)[number]) => {
  const until = attempts.get(u.id!)?.lockedUntil ?? 0
  return { ...u, has_pin: pins.has(u.id!), pin_locked_until: until > Date.now() ? new Date(until).toISOString() : null }
}

export const settingsHandlers = [
  http.get(`${API}/settings`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json(masked())
  }),
  http.patch(`${API}/settings`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as Record<string, unknown>
    const errors: { field: string; message: string }[] = []
    for (const [k, v] of Object.entries(b)) {
      const r = validateSetting(k, v)
      if (r === 'UNKNOWN') return problem(400, 'VALIDATION_ERROR', `Khóa không được phép: ${k}`, { errors: [{ field: k, message: 'Khóa lạ' }] })
      if (r) errors.push({ field: k, message: r })
    }
    if (errors.length) return problem(422, 'VALIDATION_ERROR', 'Giá trị không hợp lệ', { errors })
    for (const [k, v] of Object.entries(b)) setOne(k, v)
    return HttpResponse.json(masked())
  }),
  http.get(`${API}/settings/public`, () =>
    HttpResponse.json({ shop_name: settings.shop_name, shop_phone: settings.shop_phone, einvoice_mode: settings.feature_flags?.einvoice ? settings.einvoice_mode : 'OFF', flags: { voucher: settings.feature_flags?.voucher, flash_sale: settings.feature_flags?.flash_sale, web_redeem: settings.feature_flags?.web_redeem } }),
  ),
  http.get(`${API}/settings/:key`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const key = decodeURIComponent(String(params.key))
    if (validateSetting(key, masked()[key]) === 'UNKNOWN') return problem(404, 'NOT_FOUND', 'Khóa cấu hình không tồn tại')
    return HttpResponse.json({ value: masked()[key] ?? null, updated_at: iso() })
  }),
  http.put(`${API}/settings/:key`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const key = decodeURIComponent(String(params.key))
    const { value } = (await request.json()) as { value: unknown }
    const r = validateSetting(key, value)
    if (r === 'UNKNOWN') return problem(404, 'NOT_FOUND', 'Khóa cấu hình không tồn tại')
    if (r) return problem(422, 'VALIDATION_ERROR', r, { errors: [{ field: 'value', message: r }] })
    setOne(key, value)
    return HttpResponse.json({ value: masked()[key], updated_at: iso() })
  }),

  http.get(`${API}/users`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json(users.map(userView))
  }),
  http.post(`${API}/users`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as components['schemas']['UserInput']
    if (!b.username?.trim() || !b.full_name?.trim() || (b.password ?? '').length < 8)
      return problem(422, 'VALIDATION_ERROR', 'Thiếu tên đăng nhập, họ tên hoặc mật khẩu (≥ 8 ký tự)', { errors: [{ field: 'username', message: 'Bắt buộc' }] })
    if (users.some((u) => u.username === b.username!.trim())) return problem(409, 'CONFLICT', 'Tên đăng nhập đã tồn tại')
    if (b.pin !== undefined && !validPin(b.pin)) return problem(422, 'VALIDATION_ERROR', 'PIN gồm 4–6 chữ số', { errors: [{ field: 'pin', message: 'PIN gồm 4–6 chữ số' }] })
    const role = b.role ?? 'STAFF'
    const u: (typeof users)[number] = {
      id: Math.max(0, ...users.map((x) => x.id ?? 0)) + 1, username: b.username.trim(), full_name: b.full_name.trim(), phone: b.phone ?? null, role,
      max_discount_pct: b.max_discount_pct ?? (role === 'OWNER' ? 100 : 5), default_screen: (b.default_screen as 'HOME') ?? 'HOME', is_active: true,
    }
    users.push(u)
    if (b.pin) pins.set(u.id!, b.pin)
    return HttpResponse.json(userView(u), { status: 201 })
  }),
  http.get(`${API}/users/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const u = users.find((x) => String(x.id) === params.id)
    return u ? HttpResponse.json(userView(u)) : problem(404, 'NOT_FOUND', 'Không tìm thấy người dùng')
  }),
  http.patch(`${API}/users/:id`, async ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const u = users.find((x) => String(x.id) === params.id)
    if (!u) return problem(404, 'NOT_FOUND', 'Không tìm thấy người dùng')
    const b = (await request.json()) as components['schemas']['UserInput']
    const owners = users.filter((x) => x.role === 'OWNER' && x.is_active !== false)
    const losesOwner = u.role === 'OWNER' && owners.length === 1 && (b.role === 'STAFF' || b.is_active === false)
    if (losesOwner) return problem(409, 'CONFLICT', 'Không được hạ/khóa OWNER cuối cùng')
    if (b.full_name !== undefined) u.full_name = b.full_name
    if (b.phone !== undefined) u.phone = b.phone
    if (b.role) u.role = b.role
    if (b.max_discount_pct !== undefined) u.max_discount_pct = b.max_discount_pct
    if (b.default_screen) u.default_screen = b.default_screen as 'HOME'
    if (b.is_active !== undefined) u.is_active = b.is_active
    return HttpResponse.json(userView(u))
  }),
  http.put(`${API}/users/:id/password`, async ({ request }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const b = (await request.json()) as { new_password?: string }
    if ((b.new_password ?? '').length < 8) return problem(422, 'VALIDATION_ERROR', 'Mật khẩu tối thiểu 8 ký tự', { errors: [{ field: 'new_password', message: 'Tối thiểu 8 ký tự' }] })
    return new HttpResponse(null, { status: 204 })
  }),
  http.post(`${API}/users/:id/pin/unlock`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    attempts.delete(Number(params.id))
    return new HttpResponse(null, { status: 204 })
  }),
  http.put(`${API}/users/:id/pin`, async ({ request, params }) => {
    const a = requireAuth(request)
    if (a.error) return a.error
    const id = Number(params.id)
    const b = (await request.json()) as { pin?: string; password?: string }
    if (!validPin(b.pin)) return problem(422, 'VALIDATION_ERROR', 'PIN gồm 4–6 chữ số', { errors: [{ field: 'pin', message: 'PIN gồm 4–6 chữ số' }] })
    // OWNER đặt lại cho ai cũng được; người khác chỉ đổi PIN của chính mình (cần mật khẩu).
    if (a.user.role !== 'OWNER' && (a.user.id !== id || b.password !== MOCK_PASSWORD)) return problem(403, 'FORBIDDEN', 'Không đủ quyền hoặc sai mật khẩu')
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
      if (st.fails >= settings.pin_max_attempts!) {
        st.fails = 0
        st.lockedUntil = now + settings.pin_lock_minutes! * 60000
        attempts.set(u.id!, st)
        return locked(`Sai quá ${settings.pin_max_attempts!} lần, khóa ${settings.pin_lock_minutes!} phút`)
      }
      attempts.set(u.id!, st)
      return problem(401, 'UNAUTHORIZED', `PIN không đúng (còn ${settings.pin_max_attempts! - st.fails} lần)`)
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
    return HttpResponse.json(newJob(1), { status: 202 })
  }),
  http.get(`${API}/print/agents`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json(agents)
  }),
  http.post(`${API}/print/agents`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const b = (await request.json()) as { name?: string }
    if (!b.name?.trim()) return problem(422, 'VALIDATION_ERROR', 'Thiếu tên agent', { errors: [{ field: 'name', message: 'Bắt buộc' }] })
    const ag = { id: ++agentSeq, name: b.name.trim(), last_seen_at: null as string | null, online: false }
    agents.push(ag)
    return HttpResponse.json({ id: ag.id, token: `pa_mock${String(ag.id).padStart(4, '0')}` }, { status: 201 })
  }),
  http.post(`${API}/print/jobs`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const b = (await request.json()) as { printer_id?: number; doc_type?: string }
    if (b.doc_type !== 'RECEIPT' && b.doc_type !== 'PACKING_SLIP') return problem(422, 'VALIDATION_ERROR', 'Loại tài liệu không tạo job in')
    return HttpResponse.json(newJob(b.printer_id ?? 1), { status: 202 })
  }),
  http.get(`${API}/print/jobs/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    const j = jobs.get(Number(params.id))
    if (!j) return problem(404, 'NOT_FOUND', 'Không tìm thấy lệnh in')
    j.polls++
    return HttpResponse.json({ ...j.job, status: j.polls >= 2 ? 'PRINTED' : 'QUEUED' })
  }),
  http.get(`${API}/orders/:id/receipt`, ({ request }) => {
    const a = requireAuth(request, ['OWNER', 'STAFF'])
    if (a.error) return a.error
    return new HttpResponse(new Uint8Array([0x1b, 0x40, 0x0a]), { headers: { 'Content-Type': 'application/octet-stream' } })
  }),

  // ---------- Migrate KiotViet (spec 0.6.1: uploads → runs validate|dry_run|import → đối soát) ----------
  http.post(`${API}/migrate/kiotviet/uploads`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const fd = await request.formData()
    const kind = String(fd.get('kind') ?? '')
    const file = fd.get('file')
    if (!MIGRATE_KINDS.includes(kind) || !(file instanceof File)) return problem(422, 'VALIDATION_ERROR', 'Thiếu loại tệp hoặc tệp', { errors: [{ field: 'file', message: 'Bắt buộc' }] })
    if (!/\.(xlsx|xls|csv)$/i.test(file.name)) return problem(422, 'VALIDATION_ERROR', 'Chỉ nhận .xlsx, .xls hoặc .csv', { errors: [{ field: 'file', message: 'Sai định dạng' }] })
    uploaded.add(kind)
    return HttpResponse.json({ kind, filename: file.name, rows: ROWS[kind], warnings: kind === 'products' ? ['Thiếu cột "Mã vạch" ở 2 dòng'] : [] }, { status: 201 })
  }),
  http.get(`${API}/migrate/kiotviet/runs`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return HttpResponse.json([...runs].reverse())
  }),
  http.post(`${API}/migrate/kiotviet/runs`, async ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    if (!request.headers.get('Idempotency-Key')) return problem(422, 'VALIDATION_ERROR', 'Thiếu Idempotency-Key')
    const { step } = (await request.json()) as { step?: Run['step'] }
    if (step !== 'validate' && step !== 'dry_run' && step !== 'import') return problem(422, 'VALIDATION_ERROR', 'step không hợp lệ')
    if (uploaded.size === 0) return problem(409, 'CONFLICT', 'Chưa tải tệp nào')
    const lastDry = [...runs].reverse().find((r) => r.step === 'dry_run')
    if (step === 'import' && !(lastDry && lastDry.status === 'SUCCEEDED' && (lastDry.reconciliation ?? []).every((c) => c.ok)))
      return problem(409, 'CONFLICT', 'Lần chạy thử gần nhất chưa đối soát đạt')
    if (step === 'import' && runs.some((r) => r.step === 'import' && r.status === 'SUCCEEDED')) return problem(409, 'CONFLICT', 'Đã nhập dữ liệu một lần')
    const run: Run = { id: ++runSeq, step, status: 'QUEUED', started_at: new Date().toISOString(), finished_at: null, error_count: step === 'validate' ? 3 : 0, reconciliation: [] }
    runs.push(run)
    runPoll.set(run.id!, 0)
    return HttpResponse.json(run, { status: 202 })
  }),
  http.get(`${API}/migrate/kiotviet/runs/:id`, ({ request, params }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    const run = runs.find((r) => String(r.id) === params.id)
    if (!run) return problem(404, 'NOT_FOUND', 'Không tìm thấy lần chạy')
    // QUEUED -> RUNNING -> SUCCEEDED qua mỗi lần poll (mô phỏng tiến trình nền).
    const n = (runPoll.get(run.id!) ?? 0) + 1
    runPoll.set(run.id!, n)
    if (run.status !== 'SUCCEEDED') {
      run.status = n < 2 ? 'RUNNING' : 'SUCCEEDED'
      if (run.status === 'SUCCEEDED') {
        run.finished_at = new Date().toISOString()
        run.reconciliation = run.step === 'validate' ? [] : RECON.map((c) => ({ ...c }))
      }
    }
    return HttpResponse.json(run)
  }),
  http.get(`${API}/migrate/kiotviet/runs/:id/errors.csv`, ({ request }) => {
    const a = requireAuth(request, ['OWNER'])
    if (a.error) return a.error
    return new HttpResponse('sheet,row,field,message\nSanPham,14,barcode,Mã vạch trùng với dòng 9\nSanPham,57,han_su_dung,Thiếu ngày hết hạn\nKhachHang,201,dien_thoai,Số điện thoại không hợp lệ\n', { headers: { 'Content-Type': 'text/csv' } })
  }),
]
