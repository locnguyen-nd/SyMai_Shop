import { useState, type FormEvent } from 'react'
import { ApiError, lookupOrder } from '../lib/api'
import { FREE_SHIP_TEXT } from '../lib/config'
import { formatVND } from '../lib/format'
import { ORDER_STATUS_TEXT as STATUS, PAYMENT_STATUS_TEXT } from '../lib/problem'
import { splitItems } from '../lib/gifts'
import { OrderGifts } from './GiftPromo'

export default function LookupView() {
  const [code, setCode] = useState('')
  const [last4, setLast4] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [res, setRes] = useState<Awaited<ReturnType<typeof lookupOrder>> | null>(null)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setErr('')
    setRes(null)
    if (!/^[0-9]{4}$/.test(last4)) return setErr('Nhập đúng 4 số cuối SĐT đặt hàng')
    if (!code.trim()) return setErr('Nhập mã đơn')
    setBusy(true)
    try {
      setRes(await lookupOrder(code.trim().toUpperCase(), last4))
    } catch (x) {
      setErr(x instanceof ApiError && x.status === 404 ? 'Không tìm thấy đơn. Kiểm tra lại mã đơn và 4 số cuối SĐT.' : x instanceof ApiError && x.status === 429 ? 'Bạn tra cứu sai quá nhiều lần, vui lòng thử lại sau ít phút hoặc nhắn Zalo cho shop.' : 'Không tra cứu được, vui lòng thử lại.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mx-auto flex max-w-md flex-col gap-3">
      <form onSubmit={submit} noValidate className="flex flex-col gap-3">
        <label className="flex flex-col gap-1 text-sm text-muted">
          Mã đơn
          <input className="input text-ink" value={code} onChange={(e) => setCode(e.target.value)} placeholder="SM2612060013" autoCapitalize="characters" />
        </label>
        <label className="flex flex-col gap-1 text-sm text-muted">
          4 số cuối SĐT
          <input className="input text-ink" inputMode="numeric" maxLength={4} value={last4} onChange={(e) => setLast4(e.target.value)} />
        </label>
        <button className="btn btn-primary" disabled={busy}>
          {busy ? 'Đang tra cứu…' : 'Tra cứu'}
        </button>
      </form>
      {err && (
        <p role="alert" className="m-0 rounded-xl bg-red-50 p-3 text-red-800">
          {err}
        </p>
      )}
      {res && (
        <section aria-label="Kết quả" className="rounded-xl border border-line-soft bg-white p-3">
          <p className="m-0">
            Đơn <b>{res.code}</b>: <b className="text-mint-700">{STATUS[res.status] ?? res.status}</b>
          </p>
          <ul className="my-2 list-disc pl-5">
            {splitItems(res.items).paid.map((i, k) => (
              <li key={k}>
                {i.product_name}
                {i.unit_name ? ` (${i.unit_name})` : ''} × {i.qty}
                {i.line_total != null && <span className="text-muted"> · {formatVND(i.line_total)}</span>}
              </li>
            ))}
          </ul>
          <OrderGifts gifts={splitItems(res.items).gifts.map((g) => ({ name: g.product_name, unit: g.unit_name, qty: g.qty }))} />
          {res.payment_status && (
            <p className="m-0 text-sm text-muted">
              Thanh toán: {PAYMENT_STATUS_TEXT[res.payment_status] ?? res.payment_status}
              {res.paid_amount ? ` (${formatVND(res.paid_amount)})` : ''}
            </p>
          )}
          {res.einvoice?.status === 'ISSUED' && res.einvoice.invoice_no ? (
            <p className="m-0 text-sm" data-testid="lookup-einvoice">
              Hóa đơn điện tử: <b>{res.einvoice.series} {res.einvoice.invoice_no}</b>
              {res.einvoice.lookup_url && (
                <> · <a className="font-semibold text-brand-700" href={res.einvoice.lookup_url} target="_blank" rel="noreferrer noopener">Tra cứu hóa đơn</a></>
              )}
            </p>
          ) : res.einvoice || res.einvoice_requested ? (
            <p className="m-0 text-sm text-muted" data-testid="lookup-einvoice">Hóa đơn điện tử: shop đang xuất, vui lòng quay lại sau ít phút.</p>
          ) : null}
          <p className="m-0 text-sm text-mint-800">{FREE_SHIP_TEXT}</p>
          {res.total != null && (
            <p className="m-0">
              Tổng: <b className="text-brand-800">{formatVND(res.total)}</b>
            </p>
          )}
        </section>
      )}
    </div>
  )
}
