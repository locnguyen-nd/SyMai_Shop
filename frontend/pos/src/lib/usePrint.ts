import { useQuery } from '@tanstack/react-query'
import { listPrinters, printReceipt, type PrintOutcome } from './print'
import { env } from './env'

/** Cờ tính năng công khai (print_ble / print_rawbt) — không cần đăng nhập. */
async function publicFlags(): Promise<{ print_ble?: boolean; print_rawbt?: boolean }> {
  try {
    const r = await fetch(`${env.apiBase}/settings/public`)
    if (!r.ok) return {}
    return ((await r.json()) as { feature_flags?: { print_ble?: boolean; print_rawbt?: boolean } }).feature_flags ?? {}
  } catch {
    return {}
  }
}

/** In hóa đơn qua máy in đã cấu hình; lỗi/offline được trả dưới dạng thông báo, không ném. */
export function usePrintReceipt() {
  const flags = useQuery({ queryKey: ['settings-public-flags'], queryFn: publicFlags, staleTime: 5 * 60_000 })
  const printers = useQuery({ queryKey: ['printers'], queryFn: listPrinters, staleTime: 60_000, retry: false })
  return async function print(orderId: number): Promise<PrintOutcome & { ok: boolean }> {
    try {
      const r = await printReceipt(orderId, { flags: flags.data, printers: printers.data })
      return { ...r, ok: true }
    } catch (e) {
      return { via: 'browser', ok: false, message: e instanceof Error ? e.message : 'Không in được' }
    }
  }
}
