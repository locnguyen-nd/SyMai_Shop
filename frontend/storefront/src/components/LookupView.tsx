import { useState, type FormEvent } from 'react'
import { ApiError, lookupOrder } from '../lib/api'
import { formatVND } from '../lib/format'

const STATUS: Record<string, string> = {
  NEW: 'Mới đặt – chờ shop xác nhận',
  CONFIRMED: 'Shop đã xác nhận',
  PREPARING: 'Đang chuẩn bị hàng',
  SHIPPING: 'Đang giao',
  DONE: 'Hoàn tất',
  COMPLETED: 'Hoàn tất',
  CANCELLED: 'Đã hủy',
}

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
      setErr(x instanceof ApiError && x.status === 404 ? 'Không tìm thấy đơn. Kiểm tra lại mã đơn và 4 số cuối SĐT.' : 'Không tra cứu được, vui lòng thử lại.')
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
            {res.items?.map((i) => (
              <li key={i.unit_id}>
                {i.name} × {i.qty}
              </li>
            ))}
          </ul>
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
