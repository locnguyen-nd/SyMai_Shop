import { Badge } from '../../components/Card'
import { STATUS_LABEL, STATUS_TONE, type Einvoice } from './api'

/** Nhãn trạng thái hóa đơn: số HĐ khi đã xuất; chỉ là thông tin, không chặn bán hàng. */
export function EinvoiceChip({ inv }: { inv: Pick<Einvoice, 'status' | 'invoice_no' | 'series'> | null | undefined }) {
  if (!inv?.status) return null
  const label = inv.status === 'ISSUED' && inv.invoice_no ? `HĐĐT ${inv.series ?? ''} ${inv.invoice_no}`.replace('  ', ' ') : `HĐĐT: ${STATUS_LABEL[inv.status] ?? inv.status}`
  return <span data-testid="einvoice-chip"><Badge tone={STATUS_TONE[inv.status] ?? 'neutral'}>{label}</Badge></span>
}
