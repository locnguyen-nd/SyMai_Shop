import { useState, type FormEvent } from 'react'
import type { Schemas } from '@symai/api'
import { ApiError, loyaltyLookup } from '../lib/api'
import { formatDate, formatVND, isValidVnPhone, normalizePhone } from '../lib/format'
import { saveRedeem } from '../lib/storage'
import { FLAGS } from '../lib/flags'

type Account = Schemas['LoyaltyAccount'] & { redeem_token?: string }
const TIER_ORDER = [
  { code: 'MEMBER', name: 'Thành viên', x: '1' },
  { code: 'SILVER', name: 'Bạc', x: '1' },
  { code: 'GOLD', name: 'Vàng', x: '1,2' },
  { code: 'DIAMOND', name: 'Kim cương', x: '1,5' },
]
const TYPE_LABEL: Record<string, string> = { EARN: 'Mua đơn', REDEEM: 'Đổi điểm đơn', MIGRATE: 'Chuyển từ hệ thống cũ', ADJUST: 'Điều chỉnh', EXPIRE: 'Điểm hết hạn' }
const mask = (p: string) => `${p.slice(0, 4)} *** ${p.slice(-3)}`

export default function LoyaltyView() {
  const [phone, setPhone] = useState('')
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [acc, setAcc] = useState<Account | null>(null)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setErr('')
    if (!isValidVnPhone(phone)) return setErr('Số điện thoại không hợp lệ')
    if (!code.trim()) return setErr('Nhập mã đơn gần nhất của bạn (vd SM2612060013)')
    setBusy(true)
    try {
      const r = (await loyaltyLookup(normalizePhone(phone), code.trim().toUpperCase())) as Account
      setAcc(r)
      if (r.redeem_token) saveRedeem({ token: r.redeem_token, balance: r.points_balance ?? 0, name: r.name ?? '', phone: normalizePhone(phone), at: Date.now() })
    } catch (x) {
      setAcc(null)
      setErr(
        x instanceof ApiError && x.status === 429
          ? 'Bạn tra cứu quá nhiều lần, vui lòng thử lại sau 1 giờ.'
          : x instanceof ApiError && x.status === 404
            ? 'Không tìm thấy thành viên khớp với SĐT và mã đơn này.'
            : 'Không tra cứu được, vui lòng thử lại.',
      )
    } finally {
      setBusy(false)
    }
  }

  const pointsPerTier = acc?.tier?.code
  const need = acc?.next_tier?.remaining_spend ?? 0
  const spend = acc?.spend_12m ?? 0
  const pct = acc?.next_tier ? Math.min(100, Math.round((spend / (spend + need)) * 100)) : 100

  return (
    <div className="mx-auto flex max-w-lg flex-col gap-4">
      <form onSubmit={submit} noValidate className="flex flex-col gap-3 rounded-2xl border border-line-soft bg-white p-4">
        <p className="m-0 text-sm text-muted">Không cần tài khoản. Nhập SĐT đã mua hàng và mã của một đơn gần nhất để xem điểm.</p>
        <label className="flex flex-col gap-1 text-sm text-muted">
          Số điện thoại
          <input className="input text-ink" type="tel" inputMode="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1 text-sm text-muted">
          Mã đơn gần nhất
          <input className="input text-ink" value={code} onChange={(e) => setCode(e.target.value)} placeholder="SM2612060013" autoCapitalize="characters" />
        </label>
        <button className="btn btn-primary" disabled={busy}>
          {busy ? 'Đang tra cứu…' : 'Xem điểm'}
        </button>
        {err && (
          <p role="alert" className="m-0 rounded-xl bg-red-50 p-3 text-red-800">
            {err}
          </p>
        )}
      </form>

      {acc && (
        <>
          <section aria-label="Điểm của bạn" className="flex flex-col gap-1.5 rounded-2xl bg-gradient-to-br from-brand-700 to-brand-400 p-4 text-white">
            <div className="flex items-center justify-between text-sm">
              <span>
                {acc.name} · {mask(normalizePhone(phone))}
              </span>
              <span className="rounded-full bg-white/20 px-2.5 py-0.5 text-xs font-semibold uppercase" data-testid="tier">
                Hạng {acc.tier?.name}
              </span>
            </div>
            <b className="text-3xl" data-testid="points">
              {(acc.points_balance ?? 0).toLocaleString('vi-VN')} điểm
            </b>
            <span className="text-sm">
              ≈ {formatVND(acc.points_value ?? 0)} khi đổi · x{String(acc.tier?.earn_multiplier ?? 1).replace('.', ',')} điểm mỗi đơn
            </span>
            <span className="mt-1 h-2 overflow-hidden rounded-full bg-white/30" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label="Tiến độ lên hạng">
              <i className="block h-full bg-white" style={{ width: `${pct}%` }} />
            </span>
            <span className="text-xs">
              {acc.next_tier ? `Chi tiêu thêm ${formatVND(need)} trong 12 tháng để lên ${acc.next_tier.name}` : 'Bạn đang ở hạng cao nhất'}
            </span>
          </section>

          {acc.expiring_soon && (
            <p role="status" className="m-0 rounded-xl bg-amber-50 p-3 text-sm text-amber-900">
              {acc.expiring_soon.points} điểm sẽ hết hạn ngày {formatDate(acc.expiring_soon.date!)}
            </p>
          )}

          <section aria-labelledby="h-tier" className="flex flex-col gap-2">
            <h2 id="h-tier" className="m-0 text-lg font-bold">
              Quyền lợi theo hạng
            </h2>
            <div className="grid grid-cols-4 gap-2 text-center text-sm">
              {TIER_ORDER.map((t) => (
                <span key={t.code} className={`rounded-xl p-2 ${t.code === pointsPerTier ? 'border-2 border-brand-700 bg-brand-50' : 'border border-line-soft bg-white'}`}>
                  {t.name}
                  <br />
                  <b>x{t.x}</b>
                </span>
              ))}
            </div>
            <span className="text-xs text-muted">10.000đ = 1 điểm · 1 điểm = 100đ · đổi tối đa 50% đơn (mức tạm, chờ shop chốt)</span>
          </section>

          <section aria-labelledby="h-hist" className="flex flex-col gap-1">
            <h2 id="h-hist" className="m-0 text-lg font-bold">
              Lịch sử điểm
            </h2>
            <ul className="m-0 list-none p-0">
              {(acc.recent ?? []).map((r, i) => (
                <li key={i} className="flex items-center justify-between border-b border-line-soft bg-white px-3 py-2.5 first:rounded-t-xl last:rounded-b-xl last:border-0">
                  <span>
                    {TYPE_LABEL[r.type ?? ''] ?? r.type} {r.order_code}
                    <br />
                    <span className="text-xs text-muted">{formatDate(r.created_at!)}</span>
                  </span>
                  <b className={(r.points ?? 0) >= 0 ? 'text-mint-700' : 'text-brand-800'}>
                    {(r.points ?? 0) > 0 ? '+' : '−'}
                    {Math.abs(r.points ?? 0).toLocaleString('vi-VN')}
                  </b>
                </li>
              ))}
            </ul>
          </section>

          <a href="/danh-muc" className="btn btn-primary">
            Mua sắm và dùng điểm
          </a>
          {FLAGS.web_redeem && <p className="m-0 text-center text-xs text-muted">Khi đặt hàng, bạn có thể đổi điểm trong vòng 15 phút kể từ lúc tra cứu.</p>}
        </>
      )}
    </div>
  )
}
