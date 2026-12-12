import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { Link, useParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { call } from '../admin/http'
import { formatDate, formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, CardHeader, ErrorState, PageHeader, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { cx } from '../../components/cx'
import { Modal } from '../pos/Modal'
import { PrintReceipt } from '../../components/receipt/Receipt'
import { buildReceiptData } from '../../components/receipt/receiptData'
import { useAuth } from '../../auth/store'
import { usePrintReceipt } from '../../lib/usePrint'
import { orderKeys, type OrderItem } from './api'
import { classifyTransitionError, stockLines } from '../notifications/logic'
import {
  ACTION_LABEL, CHANNEL_LABEL, FULFILLMENT_LABEL, PAYMENT_LABEL, messengerLink, nextStatuses, timeline, zaloLink, type OrderStatus,
} from './logic'
import { StatusBadge } from './StatusBadge'
import { OrderEinvoiceCard } from '../einvoice/OrderEinvoiceCard'
import { useOrderEinvoice } from '../einvoice/api'

const linkBtn =
  'inline-flex min-h-11 items-center justify-center rounded-[10px] border border-line bg-white px-4 text-[15px] font-semibold text-ink-2 no-underline hover:bg-brand-50'

const ERROR_TITLE = {
  STALE: 'Đơn đã thay đổi',
  INVALID: 'Không thể chuyển trạng thái',
  STOCK: 'Không đủ tồn kho để đóng gói',
  OTHER: 'Có lỗi',
} as const

const ITEM_COLS: Column<OrderItem>[] = [
  { key: 'name', header: 'Sản phẩm', card: 'title', cell: (i) => i.product_name },
  { key: 'qty', header: 'SL', align: 'right', cell: (i) => `${i.qty} ${i.unit_name ?? ''}` },
  { key: 'price', header: 'Đơn giá', align: 'right', cell: (i) => formatVND(i.unit_price) },
  { key: 'total', header: 'Thành tiền', align: 'right', card: 'aside', cell: (i) => <b>{formatVND(i.line_total)}</b> },
  {
    key: 'batch', header: 'Lô đã xuất',
    cell: (i) =>
      (i.batches ?? []).length === 0
        ? <span className="text-muted">Chưa xuất kho</span>
        : (i.batches ?? []).map((b) => <div key={b.batch_code} className="text-sm">{b.batch_code} · HSD {formatDate(b.expiry_date)} · {b.base_qty}</div>),
  },
]

function Slip({ o }: { o: NonNullable<ReturnType<typeof useOrder>['data']> }) {
  return createPortal(
    <div className="print-slip-root">
      <style>{`
        .print-slip-root { position: fixed; left: -10000px; top: 0; }
        @media print {
          body > *:not(.print-slip-root) { display: none !important; }
          .print-slip-root { position: static !important; display: block !important; padding: 8mm; font: 14px/1.4 sans-serif; color: #000; }
        }
      `}</style>
      <h2 style={{ margin: 0 }}>PHIẾU GIAO HÀNG · {o.code}</h2>
      <p>Người nhận: <b>{o.customer?.name}</b> · {o.customer?.phone}<br />Địa chỉ: {o.shipping_address ?? 'Nhận tại shop'}</p>
      <table style={{ width: '100%', borderCollapse: 'collapse' }}>
        <tbody>
          {(o.items ?? []).map((i) => (
            <tr key={i.id}><td>{i.product_name}</td><td>{i.qty} {i.unit_name}</td><td style={{ textAlign: 'right' }}>{formatVND(i.line_total)}</td></tr>
          ))}
        </tbody>
      </table>
      <p>Phí ship: {formatVND(o.shipping_fee)} · <b>Thu hộ (COD): {formatVND(Math.max((o.total ?? 0) - (o.paid_amount ?? 0), 0), true)}</b></p>
    </div>,
    document.body,
  )
}

function useOrder(id: number) {
  return useQuery({
    queryKey: orderKeys.one(id),
    queryFn: () => unwrap(api.GET('/orders/{id}', { params: { path: { id } } })),
  })
}

export function OrderDetailPage() {
  const id = Number(useParams().ref)
  const qc = useQueryClient()
  const q = useOrder(id)
  const o = q.data
  const [confirmCancel, setConfirmCancel] = useState(false)
  const [error, setError] = useState<ApiError | Error | null>(null)
  const [printing, setPrinting] = useState(false)
  const [browserPrint, setBrowserPrint] = useState(false)
  const [printMsg, setPrintMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const printOrder = usePrintReceipt()
  const cashier = useAuth((s) => s.user?.full_name ?? '')
  const einv = useOrderEinvoice(id).data?.current
  // Đơn chưa trả đủ: bản in qua trình duyệt cần VietQR động (server tính số còn lại + nội dung = mã đơn).
  const payQr = useQuery({
    queryKey: ['pay-qr', id, o?.paid_amount ?? 0],
    enabled: !!o && o.payment_status !== 'PAID',
    queryFn: () => call<{ required: boolean; payload?: string; amount?: number; content?: string; account?: string }>('GET', `/orders/${id}/pay-qr`),
    staleTime: 15_000,
  }).data

  useEffect(() => {
    if (!browserPrint) return
    const raf = requestAnimationFrame(() => { try { window.print() } finally { setBrowserPrint(false) } })
    return () => cancelAnimationFrame(raf)
  }, [browserPrint])

  async function reprint() {
    setPrinting(true)
    setPrintMsg(null)
    const r = await printOrder(id)
    setPrinting(false)
    if (r.ok && r.needsBrowserPrint) setBrowserPrint(true)
    else setPrintMsg({ ok: r.ok, text: r.message })
  }

  const move = useMutation({
    mutationFn: (to: OrderStatus) =>
      unwrap(
        api.POST('/orders/{id}/transition', {
          params: { path: { id }, header: { 'If-Match': o?.updated_at } as never },
          body: { to, notify_customer: true },
        }),
      ),
    onSuccess: () => {
      setError(null)
      setConfirmCancel(false)
      void qc.invalidateQueries({ queryKey: orderKeys.one(id) })
      void qc.invalidateQueries({ queryKey: orderKeys.all })
    },
    onError: (e) => {
      setConfirmCancel(false)
      setError(e as Error)
    },
  })

  if (q.isLoading) return <Spinner />
  if (q.error || !o) return <ErrorState error={q.error ?? new Error('Không tìm thấy đơn')} onRetry={() => void q.refetch()} />
  const errKind = classifyTransitionError(error instanceof ApiError ? error : null)
  const next = nextStatuses(o)
  const zalo = zaloLink(o.customer?.phone)
  const items = (o.items ?? []) as OrderItem[]

  return (
    <div>
      <Link to="/orders" className="mb-2 inline-flex min-h-11 items-center text-brand-700 no-underline">← Đơn hàng</Link>
      <PageHeader
        title={<span className="flex flex-wrap items-center gap-2">{o.code} <StatusBadge status={o.status} /></span>}
        subtitle={`${o.channel ? CHANNEL_LABEL[o.channel] : ''} · ${formatDateTime(o.created_at)} · ${o.fulfillment ? FULFILLMENT_LABEL[o.fulfillment] : ''}`}
        actions={
          <>
            <Button variant="secondary" loading={printing} onClick={() => void reprint()}>In lại hóa đơn</Button>
            {o.channel === 'WEB' && <Button variant="secondary" onClick={() => window.print()}>In phiếu giao</Button>}
          </>
        }
      />
      {printMsg && <p role="status" data-testid="print-msg" className={cx('mb-3 mt-0', printMsg.ok ? 'text-emerald-700' : 'text-red-800')}>{printMsg.text}</p>}
      {browserPrint && <PrintReceipt data={buildReceiptData(o, { cashier, cashReceived: null, debtBefore: null, payQr: payQr?.required && payQr.payload ? { payload: payQr.payload, amount: payQr.amount ?? 0, content: payQr.content ?? o.code ?? '', account: payQr.account } : null, einvoice: einv?.status === 'ISSUED' && einv.invoice_no ? { series: einv.series ?? '', no: einv.invoice_no, lookupUrl: einv.lookup_url ?? null } : null })} paper="K80" />}
      {error && (
        <div role="alert" className="mb-4 rounded-card border border-red-300 bg-red-50 p-3 text-red-900" data-testid="order-error">
          <b>{ERROR_TITLE[errKind]}</b>
          <p className="m-0">{errKind === 'STALE' ? 'Đơn vừa được người khác (hoặc khách) cập nhật nên thao tác của bạn chưa được áp dụng. Tải lại đơn rồi thử lại.' : error.message}</p>
          {errKind === 'STOCK' && (
            <ul className="m-0 mt-1 pl-5">
              {stockLines(error instanceof ApiError ? error.problem?.meta : undefined).map((l, k) => {
                const it = items[l.line_index ?? -1]
                return <li key={k}>{it?.product_name ?? `Dòng ${(l.line_index ?? 0) + 1}`}: cần {l.requested_qty ?? '?'}, còn {l.available_qty ?? 0}</li>
              })}
            </ul>
          )}
          <Button variant="secondary" className="mt-2" onClick={() => { setError(null); void q.refetch() }}>Tải lại đơn</Button>
        </div>
      )}

      <div className="grid gap-4 lg:grid-cols-[1fr_340px]">
        <div className="flex min-w-0 flex-col gap-4">
          {o.channel === 'WEB' && (
            <Card>
              <CardHeader title="Tiến trình" />
              <ol className="m-0 flex list-none flex-col gap-3 p-0 md:flex-row md:gap-0" aria-label="Timeline đơn hàng">
                {timeline(o).map((s) => (
                  <li key={s.status} className="flex flex-1 items-center gap-2 md:flex-col md:text-center" aria-current={s.state === 'current' ? 'step' : undefined}>
                    <span
                      className={cx(
                        'inline-flex size-7 shrink-0 items-center justify-center rounded-full text-sm font-bold',
                        s.state === 'done' && 'bg-emerald-600 text-white',
                        s.state === 'current' && (s.status === 'CANCELLED' ? 'bg-red-700 text-white' : 'bg-brand-700 text-white'),
                        s.state === 'todo' && 'bg-line-soft text-muted',
                      )}
                    >
                      {s.state === 'done' ? '✓' : ''}
                    </span>
                    <span className={cx('text-[15px]', s.state === 'current' ? 'font-bold' : s.state === 'todo' ? 'text-muted' : '')}>{s.label}</span>
                  </li>
                ))}
              </ol>
              {o.updated_at && <p className="mb-0 mt-3 text-sm text-muted">Cập nhật lần cuối {formatDateTime(o.updated_at)}</p>}
            </Card>
          )}

          <OrderEinvoiceCard orderId={id} completed={o.status === 'COMPLETED'} />

          <Card>
            <CardHeader title="Hàng trong đơn" />
            <DataTable label="Dòng hàng" rows={items} columns={ITEM_COLS} rowKey={(i) => i.id ?? 0} />
            <dl className="mb-0 ml-auto mt-3 grid max-w-sm grid-cols-[1fr_auto] gap-x-4 gap-y-1">
              <dt className="text-muted">Tạm tính</dt><dd className="m-0 text-right">{formatVND(o.subtotal, true)}</dd>
              {!!o.discount_amount && (<><dt className="text-muted">Giảm giá</dt><dd className="m-0 text-right">-{formatVND(o.discount_amount, true)}</dd></>)}
              <dt className="text-muted">Phí ship</dt><dd className="m-0 text-right">Miễn phí</dd>
              <dt className="font-bold">Tổng cộng</dt><dd className="m-0 text-right text-lg font-bold">{formatVND(o.total, true)}</dd>
              <dt className="text-muted">Đã thu</dt><dd className="m-0 text-right">{formatVND(o.paid_amount, true)}</dd>
            </dl>
          </Card>
        </div>

        <div className="flex flex-col gap-4">
          <Card>
            <CardHeader title="Xử lý đơn" />
            {next.length === 0 ? (
              <p className="m-0 text-muted">Đơn ở trạng thái cuối, không còn thao tác.</p>
            ) : (
              <div className="flex flex-col gap-2">
                {next.map((to) => (
                  <Button
                    key={to}
                    variant={to === 'CANCELLED' ? 'danger' : 'primary'}
                    size="lg"
                    block
                    loading={move.isPending && move.variables === to}
                    onClick={() => (to === 'CANCELLED' ? setConfirmCancel(true) : move.mutate(to))}
                  >
                    {ACTION_LABEL[to]}
                  </Button>
                ))}
              </div>
            )}
          </Card>

          <Card>
            <CardHeader title="Khách hàng" />
            {o.customer ? (
              <div className="flex flex-col gap-1">
                <b>{o.customer.name}</b>
                <span>{o.customer.phone}</span>
                {o.shipping_address && <span className="text-ink-2">{o.shipping_address}</span>}
                {o.customer.id ? <Link to={`/customers/${o.customer.id}`} className="inline-flex min-h-11 items-center text-brand-700">Xem hồ sơ khách</Link> : null}
                <div className="mt-1 flex flex-wrap gap-2">
                  {zalo && <a className={linkBtn} href={zalo} target="_blank" rel="noopener noreferrer">Mở Zalo</a>}
                  <a className={linkBtn} href={messengerLink()} target="_blank" rel="noopener noreferrer">Mở Messenger</a>
                </div>
              </div>
            ) : (
              <p className="m-0 text-muted">Khách lẻ</p>
            )}
          </Card>

          <Card>
            <CardHeader title="Thanh toán" />
            <div className="mb-2"><Badge tone={o.payment_status === 'PAID' ? 'success' : 'warning'}>{o.payment_status ? PAYMENT_LABEL[o.payment_status] : ''}</Badge></div>
            <ul className="m-0 list-none p-0">
              {(o.payments ?? []).map((p, i) => (<li key={i} className="flex justify-between py-1"><span>{p.method}</span><span>{formatVND(p.amount, true)}</span></li>))}
              {(o.payments ?? []).length === 0 && <li className="text-muted">Chưa thu tiền</li>}
            </ul>
            {!!o.points_earned && <p className="mb-0 mt-2 text-sm text-muted">Điểm tích lũy: +{o.points_earned}</p>}
          </Card>
        </div>
      </div>

      <Modal open={confirmCancel} title="Hủy đơn" onClose={() => setConfirmCancel(false)}>
        <h2 className="mt-0 text-xl font-bold">Hủy đơn {o.code}?</h2>
        <p className="text-ink-2">Khách sẽ được thông báo. Thao tác này không hoàn tác được.</p>
        <div className="flex gap-3">
          <Button variant="secondary" size="lg" className="flex-1" onClick={() => setConfirmCancel(false)}>Không</Button>
          <Button variant="danger" size="lg" className="flex-1" loading={move.isPending} onClick={() => move.mutate('CANCELLED')}>Hủy đơn</Button>
        </div>
      </Modal>
      {o.channel === 'WEB' && <Slip o={o} />}
    </div>
  )
}
