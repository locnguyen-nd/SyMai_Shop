/** Logic thuần cho bảng đơn vị của sản phẩm (quy đổi, validate) — có unit test. */

export interface UnitDraft {
  /** Khóa React ổn định (không gửi lên server). */
  key: string
  /** id đơn vị có sẵn khi sửa SP. */
  id?: number
  name: string
  factor: string
  price: string
  webPrice: string
  barcodes: string[]
  isBase: boolean
}

export interface ProductDraft {
  sku: string
  name: string
  brandId: string
  categoryId: string
  sizeLabel: string
  baseUnitName: string
  description: string
  minStock: string
  trackExpiry: boolean
  ageRanges: string[]
  tags: string[]
  units: UnitDraft[]
}

export const AGE_OPTIONS = [
  { value: '0_6M', label: '0-6 tháng' },
  { value: '6_12M', label: '6-12 tháng' },
  { value: '1_3Y', label: '1-3 tuổi' },
  { value: '3Y_PLUS', label: '3 tuổi+' },
  { value: 'ALL', label: 'Mọi lứa tuổi' },
] as const

export const TAG_OPTIONS = [
  { value: 'FAR_EXPIRY', label: 'Date xa' },
  { value: 'GIFT', label: 'Tặng quà' },
  { value: 'CASE_SAVING', label: 'Giá thùng tiết kiệm' },
] as const

let seq = 0
export function newKey(): string {
  seq += 1
  return `u${Date.now().toString(36)}${seq}`
}

export function emptyUnit(isBase = false): UnitDraft {
  return { key: newKey(), name: '', factor: isBase ? '1' : '', price: '', webPrice: '', barcodes: [], isBase }
}

export function emptyProduct(): ProductDraft {
  return {
    sku: '', name: '', brandId: '', categoryId: '', sizeLabel: '', baseUnitName: '', description: '',
    minStock: '0', trackExpiry: true, ageRanges: [], tags: [], units: [emptyUnit(true)],
  }
}

/** "6" → 6; chuỗi rỗng/không phải số nguyên dương → null. */
export function parseIntStrict(s: string): number | null {
  const t = s.trim()
  return /^\d+$/.test(t) ? Number(t) : null
}

/** Số lượng theo đơn vị bán → số lượng theo đơn vị gốc (tồn luôn lưu theo đơn vị gốc). */
export function toBaseQty(qty: number, factor: number): number {
  return qty * factor
}

/** 14 Lon với [Lon×1, Thùng×6] → "2 Thùng 2 Lon" (đơn vị lớn trước). */
export function formatBreakdown(baseQty: number, units: { name: string; factor: number }[]): string {
  if (baseQty <= 0) return `0 ${units.find((u) => u.factor === 1)?.name ?? ''}`.trim()
  let rest = baseQty
  const parts: string[] = []
  for (const u of [...units].sort((a, b) => b.factor - a.factor)) {
    if (u.factor < 1) continue
    const n = Math.floor(rest / u.factor)
    if (n > 0) {
      parts.push(`${n} ${u.name}`)
      rest -= n * u.factor
    }
  }
  return parts.join(' ')
}

const BARCODE_RE = /^[0-9A-Za-z.-]{3,32}$/

export function isValidBarcode(code: string): boolean {
  return BARCODE_RE.test(code)
}

/** Lỗi theo field, khóa cùng quy ước với ApiError.fieldErrors đã chuẩn hóa (units.N.xxx). */
export type FieldErrors = Record<string, string>

export function validateProduct(d: ProductDraft): FieldErrors {
  const e: FieldErrors = {}
  if (!d.sku.trim()) e.sku = 'Bắt buộc nhập SKU'
  if (!d.name.trim()) e.name = 'Bắt buộc nhập tên sản phẩm'
  if (!d.baseUnitName.trim()) e.base_unit_name = 'Bắt buộc nhập đơn vị gốc'
  if (d.minStock.trim() !== '' && parseIntStrict(d.minStock) === null) e.min_stock = 'Tồn tối thiểu phải là số nguyên ≥ 0'

  const bases = d.units.filter((u) => u.isBase)
  if (bases.length !== 1) e.units = 'Phải có đúng 1 đơn vị gốc'
  const names = new Map<string, number>()
  const codes = new Map<string, number>()
  d.units.forEach((u, i) => {
    const name = u.isBase ? d.baseUnitName.trim() : u.name.trim()
    if (!name) e[`units.${i}.name`] = 'Bắt buộc nhập tên đơn vị'
    else if (names.has(name.toLowerCase())) e[`units.${i}.name`] = 'Tên đơn vị bị trùng'
    names.set(name.toLowerCase(), i)

    const f = parseIntStrict(u.factor)
    if (u.isBase) {
      if (f !== 1) e[`units.${i}.factor`] = 'Đơn vị gốc phải có quy đổi = 1'
    } else if (f === null || f < 2) e[`units.${i}.factor`] = 'Quy đổi phải là số nguyên ≥ 2'

    if (parseIntStrict(u.price) === null) e[`units.${i}.price`] = 'Nhập giá POS (số nguyên VND)'
    if (u.webPrice.trim() !== '' && parseIntStrict(u.webPrice) === null) e[`units.${i}.web_price`] = 'Giá web phải là số nguyên VND'

    for (const c of u.barcodes) {
      if (!isValidBarcode(c)) e[`units.${i}.barcodes`] = `Mã vạch "${c}" không hợp lệ (3-32 ký tự chữ/số)`
      else if (codes.has(c)) e[`units.${i}.barcodes`] = `Mã vạch ${c} bị trùng trong cùng sản phẩm`
      codes.set(c, i)
    }
  })
  return e
}

/** Chuẩn hóa tên field từ server: "units[1].barcodes" → "units.1.barcodes". */
export function normalizeFieldErrors(raw: Record<string, string>): FieldErrors {
  const out: FieldErrors = {}
  for (const [k, v] of Object.entries(raw)) out[k.replace(/\[(\d+)\]/g, '.$1')] = v
  return out
}
