import { useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap, type GiftReturnMeta, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { useAuth } from '../../auth/store'
import { formatDate, formatDateTime, formatVND } from '../../lib/format'
import { Badge, Card, CardHeader, EmptyState, PageHeader, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { cx } from '../../components/cx'
import { Modal } from '../pos/Modal'
import { useCart } from '../pos/cartStore'
import { createKeyHolder } from '../receipts/idempotency'
import { orderKeys, type Order, type OrderItem } from '../orders/api'
import { giftDeduction, giftNotReturnedIds, parseGiftReturnMeta, withGiftsReturned } from './giftReturn'
import { clampQty, daysSince, filterReturnable, isOverWindow, refundFor, refundTotal, returnableQty, selectedItems, RETURN_WINDOW_DAYS } from './logic'

type Method = 'CASH' | 'BANK_TRANSFER' | 'DEBT'
interface Result { refund_total: number; code?: string; lines: { order_item_id: number; qty: number; refund: number }[]; exchange: boolean; order: Order }
type ReturnDoc = Schemas['OrderReturn']

const RETURN_ERRORS: Record<string, string> = {
  RETURN_QTY_EXCEEDED: 'Số lượng trả vượt số còn có thể trả. Tải lại hóa đơn rồi chọn lại.',
  ORDER_NOT_RETURNABLE: 'Đơn này chưa hoàn tất, đã hủy hoặc đã trả hết nên không trả thêm được.',
  NO_OPEN_SHIFT: 'Chưa mở ca nên không hoàn tiền mặt được. Mở ca hoặc chọn hoàn bằng chuyển khoản / giảm nợ.',
}

function PinForm({ onApproved, onCancel }: { onApproved: (t: string) => void; onCancel: () => void }) {
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(e: React.FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      // Spec 0.6.1: RETURN_OVER_WINDOW bắt buộc `reason`.
      const r = await unwrap(api.POST('/auth/verify-pin', { body: { pin, action: 'RETURN_OVER_WINDOW', reason: reason.trim() } }))
      onApproved(r.approval_token ?? '')
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'PIN không đúng')
      setPin('')
    } finally {
      setBusy(false)
    }
  }
  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <h2 className="m-0 text-xl font-bold">Quá hạn đổi trả</h2>
      <p className="m-0 text-ink-2">Đơn đã quá {RETURN_WINDOW_DAYS} ngày. Nhờ chủ shop nhập PIN để duyệt.</p>
      <TextField label="PIN chủ shop" type="password" inputMode="numeric" autoFocus maxLength={8} value={pin} onChange={(e) => setPin(e.target.value.replace(/\D/g, ''))} error={error} />
      <TextField label="Lý do duyệt" required value={reason} onChange={(e) => setReason(e.target.value)} />
      <div className="flex gap-3">
        <Button variant="secondary" size="lg" className="flex-1" onClick={onCancel}>Hủy</Button>
        <Button type="submit" size="lg" className="flex-[2]" loading={busy} disabled={!pin || !reason.trim()}>Duyệt</Button>
      </div>
    </form>
  )
}

/** F-03b: đổi trả theo hóa đơn — tìm đơn, chọn dòng + SL, hoàn về đúng lô; đổi hàng = trả + mở giỏ POS. */
export function ReturnsPage() {
  const nav = useNavigate()
  const qc = useQueryClient()
  const role = useAuth((s) => s.user?.role)
  const cart = useCart()
  const [qText, setQText] = useState('')
  const [phone, setPhone] = useState('')
  const [date, setDate] = useState('')
  const [searched, setSearched] = useState<{ q: string; phone: string; date: string } | null>(null)
  const [order, setOrder] = useState<Order | null>(null)
  const [sel, setSel] = useState<Record<number, number>>({})
  const [method, setMethod] = useState<Method>('CASH')
  const [reason, setReason] = useState('')
  const [error, setError] = useState('')
  const [needPin, setNeedPin] = useState<null | boolean>(null) // boolean = exchange
  const [result, setResult] = useState<Result | null>(null)
  // 409 GIFT_RETURN_REQUIRED: trả hàng chính làm đơn mất điều kiện KM → hỏi trả quà hay trừ giá bán lẻ quà.
  const [giftPrompt, setGiftPrompt] = useState<{ gifts: GiftReturnMeta[]; exchange: boolean; token?: string } | null>(null)
  const keys = useRef(createKeyHolder())

  const found = useQuery({
    queryKey: ['orders-lookup', searched],
    enabled: !!searched,
    // GET /orders/lookup (spec 0.6.x): q = mã đơn/QR, phone, date; ≥ 1 tiêu chí; BE trả items[].returned_qty.
    queryFn: async () => {
      const s = searched!
      const r = await unwrap(
        api.GET('/orders/lookup', { params: { query: { q: s.q || undefined, phone: s.phone || undefined, date: s.date || undefined } } }),
      )
      return filterReturnable(r ?? [])
    },
  })

  // Chỉ khi BE chưa trả returned_qty mới tính từ các phiếu trả (tương thích BE cũ).
  const hasReturnedQty = ((order?.items ?? []) as OrderItem[]).every((l) => l.returned_qty !== undefined)
  const prior = useQuery({
    queryKey: ['order-returns', order?.id],
    enabled: !!order?.id && !hasReturnedQty,
    queryFn: () => unwrap(api.GET('/orders/{id}/returns', { params: { path: { id: order!.id! } } })) as Promise<ReturnDoc[]>,
  })
  const returnedByItem = new Map<number, number>()
  for (const r of prior.data ?? []) for (const i of r.items ?? []) returnedByItem.set(i.order_item_id!, (returnedByItem.get(i.order_item_id!) ?? 0) + (i.qty ?? 0))
  const lines = ((order?.items ?? []) as OrderItem[]).map((l) => ({ ...l, returned_qty: prior.data ? (returnedByItem.get(l.id!) ?? 0) : l.returned_qty }))
  const total = refundTotal(lines, sel)
  const items = selectedItems(lines, sel)
  const over = isOverWindow(order?.created_at)

  const submit = useMutation({
    mutationFn: async ({ exchange, token, returnGifts, keepGifts }: { exchange: boolean; token?: string; returnGifts?: GiftReturnMeta[]; keepGifts?: GiftReturnMeta[] }) => {
      const body = {
        items: returnGifts ? withGiftsReturned(items, returnGifts) : items,
        refund_method: method,
        reason: reason.trim() || undefined,
        ...(keepGifts?.length ? { gift_not_returned: giftNotReturnedIds(keepGifts) } : {}),
        ...(token ? { approval_token: token } : {}),
      }
      const res = await unwrap(
        api.POST('/orders/{id}/returns', { params: { path: { id: order!.id! }, header: { 'Idempotency-Key': keys.current.keyFor(body) } }, body: body as never }),
      )
      return { res: res as ReturnDoc, exchange }
    },
    onSuccess: ({ res, exchange }) => {
      keys.current.reset()
      void qc.invalidateQueries({ queryKey: orderKeys.all })
      void qc.invalidateQueries({ queryKey: ['order-returns'] })
      setNeedPin(null)
      const done: Result = {
        refund_total: res.refund_amount ?? total,
        code: res.code,
        lines: (res.items?.length ? res.items.map((i) => ({ order_item_id: i.order_item_id!, qty: i.qty ?? 0 })) : items).map((i) => ({ order_item_id: i.order_item_id, qty: i.qty, refund: res.items?.find((x) => x.order_item_id === i.order_item_id)?.refund_amount ?? 0 })),
        exchange,
        order: order!,
      }
      if (exchange) {
        cart.addTab()
        if (order!.customer?.id)
          cart.setCustomer({ id: order!.customer.id, name: order!.customer.name ?? '', phone: order!.customer.phone ?? '', debt_balance: 0, debt_limit: 0 })
        cart.setNote(`Đổi hàng theo đơn ${order!.code} (đã hoàn ${formatVND(done.refund_total, true)})`)
        nav('/pos')
        return
      }
      setResult(done)
    },
    onError: (e, vars) => {
      setNeedPin(null)
      if (e instanceof ApiError && (e.code as string) === 'GIFT_RETURN_REQUIRED') {
        const gifts = parseGiftReturnMeta(e.problem?.meta)
        if (gifts.length) return setGiftPrompt({ gifts, exchange: vars.exchange, token: vars.token })
      }
      if (e instanceof ApiError && e.code === 'APPROVAL_REQUIRED') setNeedPin(false)
      setError(e instanceof ApiError && RETURN_ERRORS[e.code ?? ''] ? RETURN_ERRORS[e.code ?? ''] : e instanceof Error ? e.message : 'Không trả hàng được')
    },
  })

  function go(exchange: boolean) {
    setError('')
    if (items.length === 0) return setError('Chọn ít nhất một dòng hàng và số lượng trả')
    if (over && role !== 'OWNER') setNeedPin(exchange)
    else submit.mutate({ exchange })
  }

  /** Gõ đủ số điện thoại (≥ 9 số) thì tự tìm, khỏi bấm nút. */
  function onPhone(v: string) {
    setPhone(v)
    if (v.length >= 9) {
      setOrder(null)
      setResult(null)
      setSearched({ q: qText.trim(), phone: v, date })
    }
  }

  function search(e: React.FormEvent) {
    e.preventDefault()
    if (!qText.trim() && !phone.trim() && !date) return // BE: cần ≥ 1 tiêu chí (422)
    setOrder(null)
    setResult(null)
    setSearched({ q: qText.trim(), phone: phone.trim(), date })
  }

  if (result) {
    return (
      <div>
        <PageHeader title="Đã trả hàng" />
        <Card>
          <p className="mt-0 text-lg">Đơn <b>{result.order.code}</b>{result.code && <> · phiếu <b>{result.code}</b></>} · hoàn <b data-testid="refund-total">{formatVND(result.refund_total, true)}</b></p>
          <ul className="m-0 list-none p-0">
            {result.lines.map((l) => {
              const it = (result.order.items ?? []).find((i) => i.id === l.order_item_id)
              return (
                <li key={l.order_item_id} className="py-1">
                  {it?.product_name} × {l.qty}{l.refund > 0 && ` (${formatVND(l.refund, true)})`} → hoàn về lô {(it?.batches ?? []).map((b) => `${b.batch_code} (HSD ${formatDate(b.expiry_date)})`).join(', ')}
                </li>
              )
            })}
          </ul>
          <Button className="mt-4" size="lg" onClick={() => { setResult(null); setOrder(null); setSel({}); setSearched(null) }}>Trả đơn khác</Button>
        </Card>
      </div>
    )
  }

  return (
    <div>
      <PageHeader title="Đổi trả theo hóa đơn" subtitle={`Trong ${RETURN_WINDOW_DAYS} ngày; quá hạn cần PIN chủ shop`} />
      <Card className="mb-4">
        <form onSubmit={search} className="flex flex-col gap-3">
          <FormGrid cols={3}>
            <TextField label="SĐT khách" inputMode="tel" autoFocus hint="Nhập số điện thoại, hệ thống tự tìm các hóa đơn của khách để chọn" value={phone} onChange={(e) => onPhone(e.target.value.replace(/\D/g, ''))} />
            <TextField label="Mã hóa đơn (nếu có)" placeholder="Quét hoặc nhập mã" value={qText} onChange={(e) => setQText(e.target.value)} />
            <TextField label="Ngày mua (nếu có)" type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          </FormGrid>
          <Button type="submit" size="lg" disabled={!qText.trim() && !phone && !date}>Tìm hóa đơn</Button>
        </form>
      </Card>

      {!order && searched && (
        found.isLoading ? <Spinner /> : (found.data ?? []).length === 0 ? (
          <EmptyState>Không tìm thấy hóa đơn phù hợp.</EmptyState>
        ) : (
          <ul className="m-0 flex list-none flex-col gap-2 p-0" aria-label="Hóa đơn tìm thấy">
            {(found.data ?? []).map((o) => (
              <li key={o.id}>
                <button type="button" onClick={() => { setOrder(o); setSel({}); setMethod('CASH'); setError('') }} className="flex min-h-11 w-full flex-wrap items-center gap-2 rounded-card border border-line bg-white p-3 text-left hover:border-brand-600">
                  <b className="flex-1">{o.code}</b>
                  <span>{o.customer?.name ?? 'Khách lẻ'}</span>
                  <span className="text-muted">{formatDateTime(o.created_at)}</span>
                  <b>{formatVND(o.total, true)}</b>
                  {isOverWindow(o.created_at) && <Badge tone="warning">Quá hạn</Badge>}
                </button>
              </li>
            ))}
          </ul>
        )
      )}

      {order && (
        <Card>
          <CardHeader
            title={<>Hóa đơn {order.code} <span className="text-sm font-normal text-muted">· {formatDateTime(order.created_at)} · {daysSince(order.created_at)} ngày trước</span></>}
            actions={<Button variant="secondary" onClick={() => setOrder(null)}>Chọn đơn khác</Button>}
          />
          {over && <p role="status" className="mt-0 rounded-card bg-amber-50 p-3 text-amber-900">Đơn đã quá {RETURN_WINDOW_DAYS} ngày{role === 'OWNER' ? '' : ': cần PIN chủ shop khi xác nhận'}.</p>}
          <ul className="m-0 flex list-none flex-col gap-3 p-0" aria-label="Dòng hàng">
            {lines.map((l) => {
              const max = returnableQty(l)
              const q = sel[l.id!] ?? 0
              return (
                <li key={l.id} className={cx('rounded-card border p-3', q > 0 ? 'border-brand-600 bg-brand-50/50' : 'border-line')}>
                  <div className="flex flex-wrap items-center gap-2">
                    <b className="min-w-0 flex-1">{l.product_name}{(l as { is_gift?: boolean }).is_gift && <span className="ml-2 rounded-full bg-emerald-700 px-2 py-0.5 text-sm font-bold uppercase text-white">Tặng</span>}</b>
                    <span className="text-ink-2">đã mua {l.qty} {l.unit_name} · {formatVND(l.line_total, true)}</span>
                  </div>
                  <div className="mt-1 text-sm text-muted">
                    Hoàn về lô: {(l.batches ?? []).map((b) => `${b.batch_code} (HSD ${formatDate(b.expiry_date)})`).join(', ') || '—'}
                    {(l.returned_qty ?? 0) > 0 && ` · đã trả ${l.returned_qty}`}
                  </div>
                  <div className="mt-2 flex items-center gap-2">
                    <Button variant="secondary" aria-label={`Giảm ${l.product_name}`} disabled={q <= 0} onClick={() => setSel({ ...sel, [l.id!]: clampQty(l, q - 1) })}>−</Button>
                    <input
                      aria-label={`Số lượng trả ${l.product_name}`} inputMode="numeric" value={q}
                      onChange={(e) => setSel({ ...sel, [l.id!]: clampQty(l, Number(e.target.value.replace(/\D/g, ''))) })}
                      className="min-h-11 w-16 rounded-[10px] border border-line text-center text-base"
                    />
                    <Button variant="secondary" aria-label={`Tăng ${l.product_name}`} disabled={q >= max} onClick={() => setSel({ ...sel, [l.id!]: clampQty(l, q + 1) })}>+</Button>
                    <span className="text-sm text-muted">tối đa {max}</span>
                    <span className="ml-auto font-semibold">{q > 0 ? formatVND(refundFor(l, q), true) : ''}</span>
                  </div>
                </li>
              )
            })}
          </ul>
          <div className="mt-4"><FormGrid>
            <SelectField label="Hoàn tiền bằng" value={method} onChange={(e) => setMethod(e.target.value as Method)}>
              <option value="CASH">Tiền mặt</option>
              <option value="BANK_TRANSFER">Chuyển khoản</option>
              {order.customer?.id && <option value="DEBT">Giảm nợ khách</option>}
            </SelectField>
            <TextField label="Lý do" value={reason} onChange={(e) => setReason(e.target.value)} />
          </FormGrid></div>
          {error && <p role="alert" className="mb-0 mt-3 rounded-card bg-red-50 p-3 text-red-900">{error}</p>}
          <div className="mt-4 flex flex-col gap-2 sm:flex-row sm:items-center">
            <div className="flex-1 text-lg">Hoàn: <b data-testid="refund-preview">{formatVND(total, true)}</b></div>
            <Button variant="secondary" size="lg" disabled={items.length === 0} loading={submit.isPending && submit.variables?.exchange} onClick={() => go(true)}>Đổi hàng</Button>
            <Button size="lg" disabled={items.length === 0} loading={submit.isPending && !submit.variables?.exchange} onClick={() => go(false)}>Xác nhận trả hàng</Button>
          </div>
        </Card>
      )}

      <Modal open={giftPrompt !== null} title="Đơn có quà tặng kèm" onClose={() => setGiftPrompt(null)}>
        {giftPrompt && (
          <div className="flex flex-col gap-4" data-testid="gift-return-prompt">
            <h2 className="m-0 text-xl font-bold">Đơn có quà tặng kèm</h2>
            <p className="m-0 text-base text-ink-2">Trả hàng này làm đơn không còn đủ điều kiện nhận quà. Khách cần trả cả quà, hoặc giữ quà và trừ giá bán lẻ của quà vào tiền hoàn.</p>
            <ul className="m-0 list-none rounded-xl border border-dashed border-emerald-400 bg-emerald-50 p-3">
              {giftPrompt.gifts.map((g) => (
                <li key={g.order_item_id}><b>{g.product_name}</b>{g.unit_name ? ` (${g.unit_name})` : ''} × {g.qty}{g.retail_price != null && <span className="text-muted"> · giá bán lẻ {formatVND(g.retail_price, true)}</span>}</li>
              ))}
            </ul>
            <Button size="lg" loading={submit.isPending} onClick={() => { const p = giftPrompt; setGiftPrompt(null); submit.mutate({ exchange: p.exchange, token: p.token, returnGifts: p.gifts }) }}>Trả cả quà</Button>
            <Button size="lg" variant="secondary" loading={submit.isPending} onClick={() => { const p = giftPrompt; setGiftPrompt(null); submit.mutate({ exchange: p.exchange, token: p.token, keepGifts: p.gifts }) }}>
              Giữ quà, trừ vào tiền hoàn{giftDeduction(giftPrompt.gifts) != null ? ` (−${formatVND(giftDeduction(giftPrompt.gifts), true)})` : ''}
            </Button>
            <Button variant="ghost" onClick={() => setGiftPrompt(null)}>Hủy</Button>
          </div>
        )}
      </Modal>

      <Modal open={needPin !== null} title="Cần PIN chủ shop" onClose={() => setNeedPin(null)}>
        {needPin !== null && <PinForm onCancel={() => setNeedPin(null)} onApproved={(token) => submit.mutate({ exchange: needPin, token })} />}
      </Modal>
    </div>
  )
}
