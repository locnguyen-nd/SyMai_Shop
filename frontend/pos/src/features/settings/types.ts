export interface Settings {
  shop: { name: string; address: string; phone: string; tax_code: string; receipt_footer: string }
  bank: { bank_bin: string; bank_name: string; account_no: string; account_name: string }
  notifications: { zalo_enabled: boolean; messenger_enabled: boolean; notify_new_web_order: boolean; notify_low_stock: boolean; notify_near_expiry: boolean; owner_zalo_phone: string }
  thresholds: { staff_max_discount_pct: number; return_days: number; ocr_daily_limit: number; cost_variance_pct: number; pin_max_attempts: number; pin_lock_minutes: number }
  loyalty: { points_per_vnd: number; redeem_value: number; tiers: { code: string; name: string; min_spend_12m: number; earn_multiplier: number }[] }
  flags: { voucher: boolean; flash_sale: boolean; web_redeem: boolean; print_ble: boolean; print_rawbt: boolean }
}
export const BANKS = [
  { bin: '970436', name: 'Vietcombank' }, { bin: '970422', name: 'MB Bank' }, { bin: '970407', name: 'Techcombank' },
  { bin: '970416', name: 'ACB' }, { bin: '970418', name: 'BIDV' }, { bin: '970415', name: 'VietinBank' },
]
