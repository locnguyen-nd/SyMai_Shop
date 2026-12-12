import type { Schemas } from '@symai/api'

/** Cấu hình phẳng theo openapi 0.6.1 (`Settings`). */
export type Settings = Schemas['Settings']
export const SECRET_MASK = '***'

export const BANKS = [
  { bin: '970436', name: 'Vietcombank' }, { bin: '970422', name: 'MB Bank' }, { bin: '970407', name: 'Techcombank' },
  { bin: '970416', name: 'ACB' }, { bin: '970418', name: 'BIDV' }, { bin: '970415', name: 'VietinBank' },
]

/**
 * Chỉ gửi các khóa đã thay đổi (PATCH một phần). Khóa bí mật còn nguyên `***` hoặc rỗng thì không gửi
 * (backend chỉ ghi khi người dùng nhập giá trị mới).
 */
export function changedKeys(before: Settings, after: Settings): Partial<Settings> {
  const out: Record<string, unknown> = {}
  for (const k of Object.keys(after) as (keyof Settings)[]) {
    const a = after[k]
    const b = before[k]
    if (JSON.stringify(a) === JSON.stringify(b)) continue
    if ((k === 'notify_zalo_bot_token' || k === 'ocr_api_key' || k === 'einvoice_client_id' || k === 'einvoice_client_secret') && (a === SECRET_MASK || a === '' || a === undefined)) continue
    out[k] = a
  }
  return out as Partial<Settings>
}
