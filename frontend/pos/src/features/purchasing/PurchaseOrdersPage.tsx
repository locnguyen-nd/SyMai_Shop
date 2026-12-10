import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Card, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { Pagination } from '../../components/Pagination'
import { usePager } from '../../lib/usePager'
import { FormGrid, TextField } from '../../components/Field'
import { formatDate, formatVND } from '../../lib/format'
import { pageOf } from '../../lib/listOf'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { Notice, Tabs } from '../admin/ui'
import { ApiGate } from '../cashbook/ApiGate'
import { PoEditor } from './PoEditor'
import { canEditPo, canReceivePo, canSendPo, poTotal, receiptDraftPath } from './poLogic'
import { PO_STATUS_LABEL, type LowStockResult, type PoItem, type PoStatus, type PurchaseOrder, type ReceiptDraft, type SendResult } from './types'
import { useConfirm } from '../../components/Confirm'

type Filter = '' | PoStatus
const TABS: { key: Filter; label: string }[] = [
  { key: '', label: 'Tất cả' },
  { key: 'DRAFT', label: 'Nháp' },
  { key: 'SENT', label: 'Đã gửi' },
  { key: 'PARTIAL', label: 'Nhận một phần' },
  { key: 'RECEIVED', label: 'Đã nhận' },
  { key: 'CANCELLED', label: 'Đã hủy' },
]
const TONE = { DRAFT: 'neutral', SENT: 'brand', PARTIAL: 'warning', RECEIVED: 'success', CANCELLED: 'danger' } as const

const itemCols: Column<PoItem>[] = [
  { key: 'n', header: 'Sản phẩm', cell: (i) => i.product_name, card: 'title' },
  { key: 'q', header: 'Số lượng', align: 'right', cell: (i) => `${i.qty} ${i.unit_name}`, card: 'aside' },
  { key: 'c', header: 'Giá dự kiến', align: 'right', cell: (i) => (i.est_unit_cost ? formatVND(i.est_unit_cost) : '—') },
  { key: 'r', header: 'Đã nhận (đv gốc)', align: 'right', cell: (i) => `${i.received_base_qty ?? 0}/${i.base_qty ?? '—'}` },
]

/**
 * Đặt hàng NCC (O-15, OWNER). MOCK: backend chưa có /purchase-orders*; chạy trên MSW bám openapi.
 * Luồng: nháp (tạo tay hoặc "Gợi ý từ hàng sắp hết") → Gửi (văn bản dán Zalo + PDF) → Nhận hàng → phiếu nhập nháp.
 */
export function PurchaseOrdersPage() {
  const confirm = useConfirm()
  const nav = useNavigate()
  const qc = useQueryClient()
  const [filter, setFilter] = useState<Filter>('')
  const [msg, setMsg] = useState<string>()
  const [editing, setEditing] = useState<PurchaseOrder | 'new' | null>(null)
  const [detail, setDetail] = useState<PurchaseOrder | null>(null)
  const [suggesting, setSuggesting] = useState(false)
  const [sent, setSent] = useState<{ code: string; result: SendResult } | null>(null)
  const refresh = () => void qc.invalidateQueries({ queryKey: ['purchase-orders'] })
  const pager = usePager(filter)
  const q = useQuery({
    queryKey: ['purchase-orders', filter, pager.cursor ?? '', pager.limit],
    queryFn: async () => {
      const p = new URLSearchParams({ limit: String(pager.limit) })
      if (filter) p.set('status', filter)
      if (pager.cursor) p.set('cursor', pager.cursor)
      return pageOf(await call<PurchaseOrder[] | { items: PurchaseOrder[]; next_cursor?: string | null }>('GET', `/purchase-orders?${p}`))
    },
  })
  const send = useMutation({
    mutationFn: (po: PurchaseOrder) => call<SendResult>('POST', `/purchase-orders/${po.id}/send`),
    onSuccess: (result, po) => { setDetail(null); setSent({ code: po.code, result }); refresh() },
  })
  const receive = useMutation({
    mutationFn: (po: PurchaseOrder) => call<ReceiptDraft>('POST', `/purchase-orders/${po.id}/receive`),
    onSuccess: (r) => { refresh(); nav(receiptDraftPath(r.id)) },
  })
  const cancel = useMutation({
    mutationFn: (po: PurchaseOrder) => call('POST', `/purchase-orders/${po.id}/cancel`),
    onSuccess: () => { setDetail(null); setMsg('Đã hủy đơn đặt hàng'); refresh() },
  })
  const columns: Column<PurchaseOrder>[] = [
    { key: 'code', header: 'Mã đơn', cell: (p) => p.code, card: 'title' },
    { key: 'sup', header: 'Nhà cung cấp', cell: (p) => p.supplier_name, card: 'subtitle' },
    { key: 'st', header: 'Trạng thái', card: 'aside', cell: (p) => <Badge tone={TONE[p.status]}>{PO_STATUS_LABEL[p.status]}</Badge> },
    { key: 'n', header: 'Số dòng', align: 'right', cell: (p) => p.items.length },
    { key: 'tot', header: 'Ước tính', align: 'right', cell: (p) => (poTotal(p.items) ? formatVND(poTotal(p.items), true) : '—') },
    { key: 'exp', header: 'Hẹn nhận', cell: (p) => formatDate(p.expected_date) },
    { key: 'cr', header: 'Tạo lúc', cell: (p) => formatDate(p.created_at) },
  ]
  return (
    <div>
      <PageHeader
        title="Đặt hàng NCC"
        subtitle="Đơn đặt hàng gửi nhà cung cấp, nhận hàng thành phiếu nhập"
        actions={<>
          <Button variant="secondary" onClick={() => setSuggesting(true)}>Gợi ý từ hàng sắp hết</Button>
          <Button onClick={() => setEditing('new')}>+ Tạo đơn</Button>
        </>}
      />
      {msg && <div className="mb-3"><Notice tone="ok">{msg}</Notice></div>}
      {cancel.error && <div className="mb-3"><Notice tone="error">{errMsg(cancel.error)}</Notice></div>}
      {receive.error && <div className="mb-3"><Notice tone="error">{errMsg(receive.error)}</Notice></div>}
      <Tabs tabs={TABS} value={filter} onChange={setFilter} label="Trạng thái đơn đặt hàng" />
      <ApiGate error={q.error}>
        <DataTable label="Đơn đặt hàng NCC" rows={q.data?.items} columns={columns} rowKey={(p) => p.id} loading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} onRowClick={setDetail} empty="Chưa có đơn đặt hàng" />
        <Pagination pager={pager} count={q.data?.items.length ?? 0} nextCursor={q.data?.next_cursor} loading={q.isFetching} />
      </ApiGate>

      <Modal open={!!detail} wide title={detail ? `${detail.code} · ${detail.supplier_name}` : ''} onClose={() => setDetail(null)}>
        {detail && (
          <div className="flex flex-col gap-3 p-4">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={TONE[detail.status]}>{PO_STATUS_LABEL[detail.status]}</Badge>
              {detail.expected_date && <span className="text-sm text-muted">Hẹn nhận {formatDate(detail.expected_date)}</span>}
              {detail.sent_at && <span className="text-sm text-muted">Gửi {formatDate(detail.sent_at)}</span>}
            </div>
            {detail.note && <p className="m-0 text-[15px]">{detail.note}</p>}
            <DataTable label="Dòng đơn đặt hàng" rows={detail.items} columns={itemCols} rowKey={(i) => i.id ?? i.unit_id} />
            <p className="m-0 text-right text-[15px]">Ước tính: <b>{formatVND(poTotal(detail.items), true)}</b></p>
            {send.error && <Notice tone="error">{errMsg(send.error)}</Notice>}
            <div className="flex flex-wrap justify-end gap-2">
              <Button variant="secondary" onClick={() => setDetail(null)}>Đóng</Button>
              {canEditPo(detail.status) && <Button variant="secondary" onClick={() => { setEditing(detail); setDetail(null) }}>Sửa</Button>}
              {detail.status !== 'RECEIVED' && detail.status !== 'CANCELLED' && (
                <Button variant="ghost" loading={cancel.isPending} onClick={() => { void confirm({ title: `Hủy đơn ${detail.code}?`, message: 'Đơn sẽ chuyển sang trạng thái đã hủy.', confirmLabel: 'Hủy đơn', cancelLabel: 'Giữ lại', tone: 'danger' }).then((ok) => { if (ok) cancel.mutate(detail) }) }}>Hủy đơn</Button>
              )}
              {canSendPo(detail.status) && <Button loading={send.isPending} onClick={() => send.mutate(detail)}>Gửi NCC</Button>}
              {canReceivePo(detail.status) && <Button loading={receive.isPending} onClick={() => receive.mutate(detail)}>Nhận hàng</Button>}
            </div>
          </div>
        )}
      </Modal>

      <PoEditor editing={editing} onClose={() => setEditing(null)} onDone={(t) => { setEditing(null); setMsg(t); refresh() }} />
      <SuggestDialog open={suggesting} onClose={() => setSuggesting(false)} onChanged={refresh} onEdit={(po) => { setSuggesting(false); setEditing(po) }} />
      <SentDialog sent={sent} onClose={() => setSent(null)} />
    </div>
  )
}

function SuggestDialog({ open, onClose, onChanged, onEdit }: { open: boolean; onClose: () => void; onChanged: () => void; onEdit: (po: PurchaseOrder) => void }) {
  const [cover, setCover] = useState('14')
  const m = useMutation({
    mutationFn: async (): Promise<LowStockResult> => {
      const r = await call<LowStockResult | PurchaseOrder[]>('POST', '/purchase-orders/from-low-stock', { body: { cover_days: Number(cover) || 14 } })
      return Array.isArray(r) ? { orders: r, unassigned: [] } : { orders: r.orders ?? [], unassigned: r.unassigned ?? [] }
    },
    onSuccess: onChanged,
  })
  const result = m.data?.orders
  const unassigned = m.data?.unassigned ?? []
  const close = () => { m.reset(); onClose() }
  return (
    <Modal open={open} wide title="Gợi ý đặt hàng từ hàng sắp hết" onClose={close}>
      <div className="flex flex-col gap-3 p-4">
        <FormGrid>
          <TextField label="Đủ bán trong (ngày)" inputMode="numeric" value={cover} onChange={(e) => setCover(e.target.value.replace(/\D/g, ''))} hint="SL gợi ý = bán 30 ngày gần nhất × số ngày − tồn − đang đặt" />
        </FormGrid>
        <div className="flex justify-end"><Button loading={m.isPending} onClick={() => m.mutate()}>{result ? 'Gợi ý lại' : 'Tạo gợi ý'}</Button></div>
        {m.error && <ApiGate error={m.error}><Notice tone="error">{errMsg(m.error)}</Notice></ApiGate>}
        {result && result.length === 0 && unassigned.length === 0 && <Notice tone="ok">Không có hàng nào cần đặt thêm.</Notice>}
        {unassigned.length > 0 && (
          <Notice tone="error">
            {unassigned.length} mặt hàng cần đặt nhưng chưa có nhà cung cấp mặc định nên chưa vào đơn nào: {unassigned.map((u) => `${u.name} (${u.suggested_base_qty})`).join(', ')}. Gán NCC cho sản phẩm hoặc tạo đơn thủ công.
          </Notice>
        )}
        {result && result.length > 0 && (
          <>
            <Notice tone="ok">Đã tạo {result.length} đơn nháp (mỗi NCC một đơn). Xem trước, sửa nếu cần rồi gửi từ danh sách.</Notice>
            <div className="flex flex-col gap-3">
              {result.map((po) => (
                <Card key={po.id}>
                  <div className="mb-2 flex flex-wrap items-center gap-2">
                    <b className="flex-1">{po.supplier_name} · {po.code}</b>
                    <Button variant="secondary" onClick={() => onEdit(po)}>Xem/sửa</Button>
                  </div>
                  <ul className="m-0 list-none p-0 text-[15px]">
                    {po.items.map((i) => (
                      <li key={i.id ?? i.unit_id} className="flex flex-wrap justify-between gap-2 border-t border-line py-1.5">
                        <span>{i.product_name}</span>
                        <span><b>{i.qty} {i.unit_name}</b>{i.sold_30d != null && <span className="text-sm text-muted"> · bán 30 ngày {i.sold_30d}, tồn {i.on_hand ?? 0}, đang đặt {i.on_order ?? 0}</span>}</span>
                      </li>
                    ))}
                  </ul>
                </Card>
              ))}
            </div>
          </>
        )}
        <div className="flex justify-end"><Button variant="secondary" onClick={close}>Đóng</Button></div>
      </div>
    </Modal>
  )
}

function SentDialog({ sent, onClose }: { sent: { code: string; result: SendResult } | null; onClose: () => void }) {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    if (!sent) return
    try {
      await navigator.clipboard.writeText(sent.result.text)
      setCopied(true)
    } catch {
      setCopied(false)
    }
  }
  return (
    <Modal open={!!sent} title={sent ? `Đã gửi ${sent.code}` : ''} onClose={() => { setCopied(false); onClose() }}>
      {sent && (
        <div className="flex flex-col gap-3 p-4">
          <p className="m-0 text-sm text-muted">Sao chép nội dung dưới đây dán vào Zalo gửi nhà cung cấp, hoặc gửi kèm file PDF.</p>
          <textarea readOnly aria-label="Nội dung gửi Zalo" value={sent.result.text} rows={9} className="w-full rounded-[10px] border border-line bg-white p-3 text-base" onFocus={(e) => e.currentTarget.select()} />
          {copied && <Notice tone="ok">Đã sao chép.</Notice>}
          <div className="flex flex-wrap justify-end gap-2">
 {sent.result.pdf_url && <a href={sent.result.pdf_url} target="_blank" rel="noreferrer" className="inline-flex min-h-11 items-center justify-center rounded-[10px] border border-line bg-white px-4 font-semibold text-ink-2 no-underline hover:bg-brand-50">Mở PDF</a>}
            <Button onClick={() => void copy()}>Sao chép văn bản</Button>
          </div>
        </div>
      )}
    </Modal>
  )
}
