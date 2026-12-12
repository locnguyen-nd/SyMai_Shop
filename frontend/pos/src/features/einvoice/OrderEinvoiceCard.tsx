import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { useAuth } from '../../auth/store'
import { formatDateTime } from '../../lib/format'
import { Button } from '../../components/Button'
import { Card, CardHeader, Spinner } from '../../components/Card'
import { TextField } from '../../components/Field'
import { Modal } from '../pos/Modal'
import { Notice } from '../admin/ui'
import { BuyerFields, EMPTY_BUYER, buyerErrors, type BuyerDraft } from './BuyerFields'
import { EinvoiceChip } from './EinvoiceChip'
import { InvoiceActions } from './InvoiceViewer'
import { KIND_LABEL, einvoiceKeys, useEinvoiceMode, useOrderEinvoice, type Einvoice } from './api'

const toBody = (b: BuyerDraft) => ({ name: b.name.trim() || undefined, tax_code: b.tax_code.trim() || undefined, address: b.address.trim() || undefined, email: b.email.trim() || undefined })
export const fromBuyer = (b: Einvoice['buyer']): BuyerDraft => ({ name: b?.name === 'Bán cho người tiêu dùng' ? '' : (b?.name ?? ''), tax_code: b?.tax_code ?? '', address: b?.address ?? '', email: b?.email ?? '' })
const errText = (e: unknown) => (e instanceof ApiError ? (Object.values(e.fieldErrors).join('; ') || e.message) : e instanceof Error ? e.message : 'Có lỗi')

/** Khối hóa đơn điện tử trong chi tiết đơn: trạng thái, số, link; xuất mới (mọi vai trò), thử lại/thay thế (OWNER). */
export function OrderEinvoiceCard({ orderId, completed }: { orderId: number; completed: boolean }) {
  const qc = useQueryClient()
  const isOwner = useAuth((s) => s.user?.role === 'OWNER')
  const mode = useEinvoiceMode().data ?? 'OFF'
  const q = useOrderEinvoice(orderId, { poll: true, maxMs: 30_000 })
  const [dlg, setDlg] = useState<'issue' | 'replace' | null>(null)
  const [buyer, setBuyer] = useState<BuyerDraft>(EMPTY_BUYER)
  const [reason, setReason] = useState('')
  const refresh = () => void qc.invalidateQueries({ queryKey: einvoiceKeys.order(orderId) })
  const issue = useMutation({
    mutationFn: () => unwrap(api.POST('/orders/{id}/einvoice', { params: { path: { id: orderId } }, body: { buyer: toBody(buyer), save_to_customer: false } })),
    onSuccess: () => { setDlg(null); refresh() },
  })
  const retry = useMutation({ mutationFn: (id: number) => unwrap(api.POST('/einvoices/{id}/retry', { params: { path: { id } } })), onSuccess: refresh })
  const replace = useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/einvoices/{id}/replace', { params: { path: { id } }, body: { buyer: toBody(buyer), reason: reason.trim() } })),
    onSuccess: () => { setDlg(null); setReason(''); refresh() },
  })
  const cur = q.data?.current
  if (q.isLoading) return null
  if (!cur && (mode === 'OFF' || !completed)) return null
  const history = q.data?.history ?? []
  const bErr = Object.keys(buyerErrors(buyer)).length > 0
  const open = (kind: 'issue' | 'replace') => { setBuyer(kind === 'replace' ? fromBuyer(cur?.buyer) : EMPTY_BUYER); issue.reset(); replace.reset(); setDlg(kind) }
  return (
    <Card>
      <CardHeader title="Hóa đơn điện tử" />
      {!cur ? (
        <div className="flex flex-col items-start gap-2">
          <p className="m-0 text-muted">Đơn này chưa có hóa đơn điện tử.</p>
          <Button variant="secondary" onClick={() => open('issue')}>Xuất hóa đơn</Button>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <EinvoiceChip inv={cur} />
            {(cur.status === 'PENDING' || cur.status === 'SUBMITTED') && <Spinner label="Đang xuất…" />}
          </div>
          <div className="text-[15px]">
            Người mua: <b>{cur.buyer?.name || 'Bán cho người tiêu dùng'}</b>
            {cur.buyer?.tax_code ? ` · MST ${cur.buyer.tax_code}` : ''}
          </div>
          {cur.issued_at && <div className="text-sm text-muted">Phát hành {formatDateTime(cur.issued_at)}</div>}
          {cur.last_error && (cur.status === 'FAILED' || cur.status === 'NEEDS_ACTION') && <Notice tone="error">{cur.last_error}</Notice>}
          {cur.status === 'ISSUED' && <InvoiceActions inv={cur} />}
          <div className="flex flex-wrap gap-2">
            {cur.lookup_url && <a className="inline-flex min-h-11 items-center rounded-[10px] border border-line px-4 font-semibold no-underline" href={cur.lookup_url} target="_blank" rel="noreferrer">Tra cứu</a>}
            {cur.pdf_url && <a className="inline-flex min-h-11 items-center rounded-[10px] border border-line px-4 font-semibold no-underline" href={cur.pdf_url} target="_blank" rel="noreferrer">Tải PDF</a>}
            {isOwner && (cur.status === 'FAILED' || cur.status === 'NEEDS_ACTION') && <Button variant="secondary" loading={retry.isPending} onClick={() => retry.mutate(cur.id!)}>Thử lại</Button>}
            {isOwner && cur.status === 'ISSUED' && <Button variant="secondary" onClick={() => open('replace')}>Thay thế (sửa người mua)</Button>}
          </div>
          {retry.error && <Notice tone="error">{errText(retry.error)}</Notice>}
          {history.length > 0 && (
            <ul className="m-0 list-none p-0 text-sm text-muted">
              {history.map((h) => <li key={h.id}>{KIND_LABEL[h.kind ?? ''] ?? h.kind} · {h.invoice_no ?? h.reference_code} · {h.status}</li>)}
            </ul>
          )}
        </div>
      )}
      <Modal open={dlg !== null} title={dlg === 'replace' ? 'Thay thế hóa đơn' : 'Xuất hóa đơn'} onClose={() => setDlg(null)}>
        <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); if (dlg === 'issue') issue.mutate(); else if (cur?.id) replace.mutate(cur.id) }}>
          <h2 className="m-0 text-xl font-bold">{dlg === 'replace' ? 'Thay thế hóa đơn' : 'Xuất hóa đơn điện tử'}</h2>
          <BuyerFields value={buyer} onChange={setBuyer} />
          {dlg === 'replace' && <TextField label="Lý do thay thế" required value={reason} onChange={(e) => setReason(e.target.value)} hint="Lưu vào nhật ký, hóa đơn cũ bị thay thế." />}
          {(issue.error || replace.error) && <Notice tone="error">{errText(issue.error ?? replace.error)}</Notice>}
          <div className="flex gap-2">
            <Button variant="secondary" className="flex-1" onClick={() => setDlg(null)}>Hủy</Button>
            <Button type="submit" className="flex-1" loading={issue.isPending || replace.isPending} disabled={bErr || (dlg === 'replace' && !reason.trim())}>{dlg === 'replace' ? 'Thay thế' : 'Xuất hóa đơn'}</Button>
          </div>
        </form>
      </Modal>
    </Card>
  )
}
