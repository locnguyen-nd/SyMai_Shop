/**
 * Feature flag (build-time). PUBLIC_FLAGS="voucher,flash_sale,web_redeem".
 * Không đặt PUBLIC_FLAGS: mock (không có PUBLIC_API_URL) bật tất cả; có API thật thì mặc định tắt hết.
 */
export type Flag = 'voucher' | 'flash_sale' | 'web_redeem'
const raw: string | undefined = import.meta.env.PUBLIC_FLAGS
const list = raw !== undefined ? raw.split(',').map((s) => s.trim()) : import.meta.env.PUBLIC_API_URL ? [] : ['voucher', 'flash_sale', 'web_redeem']
export const flag = (f: Flag): boolean => list.includes(f)
export const FLAGS = { voucher: flag('voucher'), flash_sale: flag('flash_sale'), web_redeem: flag('web_redeem') }
