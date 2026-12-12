import { api } from '../../lib/api'
import type { ReceiptData } from '../../components/receipt/receiptData'

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** Chờ tối đa `maxMs` để hóa đơn xuất xong (in số HĐ lên bill). Lỗi/hết giờ → null: bill vẫn in, số HĐ bổ sung khi in lại. */
export async function waitForInvoice(orderId: number, maxMs = 3000): Promise<ReceiptData['einvoice']> {
  const t0 = Date.now()
  while (Date.now() - t0 < maxMs) {
    try {
      const r = await api.GET('/orders/{id}/einvoice', { params: { path: { id: orderId } } })
      if (r.response.status === 404) return null
      const cur = (r.data as { current?: { status?: string; series?: string; invoice_no?: string; lookup_url?: string | null } } | undefined)?.current
      if (cur?.status === 'ISSUED' && cur.invoice_no) return { series: cur.series ?? '', no: cur.invoice_no, lookupUrl: cur.lookup_url ?? null }
      if (cur && cur.status !== 'PENDING' && cur.status !== 'SUBMITTED') return null
    } catch {
      return null
    }
    await sleep(700)
  }
  return null
}
