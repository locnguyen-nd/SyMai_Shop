// Nạp dữ liệu mẫu tối thiểu qua API thật (idempotent).
// Dùng: SEED_USER=owner SEED_PASSWORD=... [API_BASE=http://localhost:8080] node scripts/seed-dev.mjs
import { randomUUID } from 'node:crypto'

const BASE = process.env.API_BASE ?? 'http://localhost:8080'
const USER = process.env.SEED_USER ?? 'owner'
const PASSWORD = process.env.SEED_PASSWORD
if (!PASSWORD) {
  console.error('Thiếu SEED_PASSWORD')
  process.exit(1)
}

let token = ''
async function call(method, path, body, idem = false) {
  const headers = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  if (idem) headers['Idempotency-Key'] = randomUUID()
  const res = await fetch(BASE + path, { method, headers, body: body ? JSON.stringify(body) : undefined })
  const text = await res.text()
  const json = text ? JSON.parse(text) : null
  if (!res.ok) throw new Error(`${method} ${path} -> ${res.status} ${text}`)
  return json
}

const login = await call('POST', '/v1/auth/login', { username: USER, password: PASSWORD })
token = login.access_token

const PRODUCTS = [
  {
    sku: 'MEJ-900', name: 'Sữa bột Meiji 0-1 tuổi 900g', base_unit_name: 'Lon', track_expiry: true, min_stock: 6,
    units: [
      { name: 'Lon', factor: 1, is_base: true, price: 420000, barcodes: ['8935001700011'] },
      { name: 'Thùng', factor: 12, is_base: false, price: 4900000, barcodes: ['8935001700028'] },
    ],
    cost: 350000, qty: 30, batch: 'MEJ-L1', expiry: '2027-09-30',
  },
  {
    sku: 'BIM-M', name: 'Bỉm Bobby size M (gói 60)', base_unit_name: 'Gói', track_expiry: false, min_stock: 5,
    units: [{ name: 'Gói', factor: 1, is_base: true, price: 215000, barcodes: ['8935001700035'] }],
    cost: 170000, qty: 20, batch: 'BIM-L1', expiry: null,
  },
]

for (const p of PRODUCTS) {
  const found = await call('GET', `/v1/products?q=${encodeURIComponent(p.sku)}&limit=5`)
  let prod = (found.items ?? []).find((x) => x.sku === p.sku)
  if (prod) {
    console.log('đã có', p.sku)
    continue
  }
  const { cost, qty, batch, expiry, ...input } = p
  prod = await call('POST', '/v1/products', input)
  const base = prod.units.find((u) => u.is_base)
  const rc = await call('POST', '/v1/inventory/receipts', {
    note: 'seed-dev', paid_amount: 0,
    items: [{ unit_id: base.id, qty, unit_cost: cost, batch_code: batch, expiry_date: expiry }],
  }, true)
  await call('POST', `/v1/inventory/receipts/${rc.id}/complete`, {}, true)
  console.log('tạo', p.sku, 'product', prod.id, 'phiếu nhập', rc.id)
}

const cs = await call('GET', '/v1/customers?q=0901234567&limit=5')
if ((cs.items ?? []).length === 0) {
  await call('POST', '/v1/customers', { name: 'Chị Lan (mẫu)', phone: '0901234567', debt_limit: 2000000 }, true)
  console.log('tạo khách mẫu')
} else console.log('đã có khách mẫu')
console.log('seed xong')
