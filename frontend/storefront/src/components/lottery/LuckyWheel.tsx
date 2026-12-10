import { useEffect, useRef, useState, type FormEvent } from 'react'
import type { MySpin, PublicCampaign, SpinResult } from '@symai/api'
import { checkSpins, myWheelPrizes, newIdempotencyKey, spinWheel } from '../../lib/api'
import {
  WHEEL_DURATION_MS, campaignErrorMessage, downloadCard, formatDateTimeVN, remainingText, shortenLabel, sliceAngle, sliceColors, slicePath, targetRotation, type CardSpec,
} from '../../lib/campaigns'
import { SHOP } from '../../lib/config'
import { isValidVnPhone, normalizePhone } from '../../lib/format'
import { saveVoucher } from '../../lib/storage'
import { Confetti, EmptyCampaign, GiftIcon, Notice, Popup, RulesLink, copyText, useCampaigns, useReducedMotion } from './shared'

const KEY = 'symai.wheel.phone.v1'
const R = 150

/** Bánh xe SVG chia ô ĐỀU theo tên giải (không vẽ theo tỉ lệ, không lộ xác suất). */
function Wheel({ prizes, rotation, animate, index }: { prizes: PublicCampaign['prizes']; rotation: number; animate: boolean; index: number | null }) {
  const n = prizes.length
  const colors = sliceColors(n)
  return (
    <div className="relative mx-auto w-full max-w-[22rem] select-none" data-testid="wheel" data-rotation={Math.round(rotation)} data-index={index ?? ''}>
      <div aria-hidden="true" className="absolute left-1/2 top-[-6px] z-10 -translate-x-1/2 drop-shadow">
        <svg width="34" height="40" viewBox="0 0 34 40">
          <path d="M17 38 3 8a16 16 0 0 1 28 0Z" fill="#9d174d" stroke="#fff" strokeWidth="3" strokeLinejoin="round" />
        </svg>
      </div>
      <div
        className="aspect-square w-full rounded-full border-[6px] border-brand-700 bg-white shadow-lg"
        style={{ transform: `rotate(${rotation}deg)`, transition: animate ? `transform ${WHEEL_DURATION_MS}ms cubic-bezier(0.12, 0.67, 0.1, 1)` : 'none', willChange: 'transform' }}
      >
        <svg viewBox={`${-R} ${-R} ${R * 2} ${R * 2}`} className="block h-full w-full" role="img" aria-label={`Vòng quay gồm ${n} ô: ${prizes.map((p) => p.name).join(', ')}`}>
          {prizes.map((p, i) => (
            <g key={p.id} data-testid="wheel-slice">
              <path d={slicePath(i, n, R)} fill={colors[i].bg} stroke="#fff" strokeWidth="2" />
              <g transform={`rotate(${i * sliceAngle(n)})`}>
                <text transform={`translate(0 ${-R * 0.9}) rotate(-90)`} textAnchor="end" dominantBaseline="middle" fill={colors[i].fg} fontSize={n > 8 ? 11 : 13} fontWeight="700">
                  {shortenLabel(p.name, n > 8 ? 12 : 16)}
                </text>
              </g>
            </g>
          ))}
          <circle r="22" fill="#fff" stroke="#be185d" strokeWidth="4" />
        </svg>
      </div>
    </div>
  )
}

function cardOf(c: PublicCampaign, r: { prizeName: string; code?: string; kind: string; until?: string; phone: string }): CardSpec {
  const lines =
    r.kind === 'VOUCHER'
      ? [`Mã giảm giá: ${r.code}`, r.until ? `Dùng đến ${formatDateTimeVN(r.until)}` : '']
      : r.kind === 'PHYSICAL'
        ? [`Mã nhận quà: ${r.code}`, `SĐT: ${r.phone}`, r.until ? `Nhận trước ${formatDateTimeVN(r.until)}` : '']
        : [r.kind === 'POINTS' ? 'Điểm đã cộng vào tài khoản' : '']
  return { title: `${c.name}: ${r.prizeName}`, big: r.code ?? r.prizeName, lines: lines.filter(Boolean), footer: `Nhận quà tại ${SHOP.address}` }
}

function ResultBody({ c, res, phone, onLookup, onClose }: { c: PublicCampaign; res: SpinResult; phone: string; onLookup: () => void; onClose: () => void }) {
  const [copied, setCopied] = useState(false)
  const win = res.result === 'WIN'
  const code = res.voucher_code ?? res.pickup_code
  async function copy() {
    if (!code) return
    await copyText(code)
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }
  if (!win) {
    return (
      <>
        <span className="text-5xl" aria-hidden="true">🌸</span>
        <h2 className="m-0 text-xl font-bold text-mint-800">Chúc bạn may mắn lần sau</h2>
        <p className="m-0 text-muted" data-testid="lose-message">{res.message}</p>
        <div className="flex w-full flex-col gap-2">
          <a href="/khuyen-mai" className="btn btn-primary">Xem khuyến mãi khác</a>
          <button type="button" className="btn border border-line bg-white !text-ink-2" onClick={onClose}>Đóng</button>
        </div>
      </>
    )
  }
  const kind = res.prize.kind
  const until = res.voucher_valid_until ?? res.pickup_expires_at
  return (
    <>
      <GiftIcon />
      <p className="m-0 text-sm font-semibold uppercase tracking-wide text-brand-700">Chúc mừng bạn!</p>
      <h2 className="m-0 text-2xl font-extrabold text-brand-800" data-testid="prize-name">{res.prize.name}</h2>
      <p className="m-0 text-sm text-muted">{res.message}</p>
      {kind === 'VOUCHER' && res.voucher_code && (
        <div className="flex w-full flex-col gap-2 rounded-2xl border-2 border-dashed border-brand-300 bg-white p-3">
          <span className="text-xs text-muted">Mã giảm giá</span>
          <b className="text-3xl tracking-widest text-brand-700" data-testid="voucher-code">{res.voucher_code}</b>
          {until && <span className="text-sm" data-testid="valid-until">Dùng đến {formatDateTimeVN(until)}</span>}
          <div className="grid grid-cols-2 gap-2">
            <button type="button" className="btn border border-brand-700 bg-white !text-brand-700" onClick={() => void copy()}>{copied ? 'Đã chép' : 'Sao chép'}</button>
            <button type="button" className="btn btn-primary" onClick={() => { saveVoucher(res.voucher_code!); window.location.href = '/gio-hang' }}>Dùng ngay</button>
          </div>
        </div>
      )}
      {kind === 'POINTS' && (
        <div className="w-full rounded-2xl bg-white p-3">
          <b className="text-3xl text-brand-700" data-testid="points">+{(res.points ?? 0).toLocaleString('vi-VN')} điểm</b>
          <p className="m-0 text-sm text-muted">Đã cộng vào tài khoản tích điểm của bạn. <a href="/diem-cua-toi">Xem điểm của tôi</a></p>
        </div>
      )}
      {kind === 'PHYSICAL' && res.pickup_code && (
        <div className="flex w-full flex-col gap-1.5 rounded-2xl border-2 border-dashed border-brand-300 bg-white p-3" data-testid="pickup-box">
          <span className="text-xs text-muted">Mã nhận quà</span>
          <b className="text-3xl tracking-widest text-brand-700" data-testid="pickup-code">{res.pickup_code}</b>
          <button type="button" className="btn border border-brand-700 bg-white !text-brand-700" onClick={() => void copy()}>{copied ? 'Đã chép' : 'Sao chép mã'}</button>
          <p className="m-0 text-sm">
            Đến cửa hàng: <b>{SHOP.address}</b>. Đọc mã này và số điện thoại <b>{phone}</b> cho nhân viên.
            {until && <> Nhận trước <b>{formatDateTimeVN(until)}</b>.</>}
          </p>
        </div>
      )}
      <p className="m-0 rounded-xl bg-amber-50 px-3 py-2 text-sm font-semibold text-amber-900">Hãy chụp màn hình hoặc tải ảnh để giữ quà của bạn</p>
      <div className="flex w-full flex-col gap-2">
        {code && (
          <button type="button" className="btn btn-primary" onClick={() => downloadCard(cardOf(c, { prizeName: res.prize.name, code, kind, until, phone }), `qua-${code}.png`)}>
            Chụp màn hình (tải ảnh)
          </button>
        )}
        <button type="button" className="btn border border-brand-700 bg-white !text-brand-700" onClick={onLookup}>Tra lại quà của tôi</button>
        <button type="button" className="btn border border-line bg-white !text-ink-2" onClick={onClose}>Đóng</button>
      </div>
    </>
  )
}

const STATE_LABEL: Record<string, string> = { WON: 'Đã nhận', PENDING_PICKUP: 'Chờ nhận tại shop', FULFILLED: 'Đã trao', EXPIRED: 'Hết hạn', VOID: 'Đã hủy' }

function MyPrizes({ id, initialPhone, autoRun }: { id: number; initialPhone: string; autoRun: number }) {
  const [phone, setPhone] = useState(initialPhone)
  const [items, setItems] = useState<MySpin[] | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const box = useRef<HTMLElement>(null)
  async function go(e?: FormEvent) {
    e?.preventDefault()
    setErr('')
    if (!isValidVnPhone(phone)) return setErr('Số điện thoại không hợp lệ')
    setBusy(true)
    try {
      setItems((await myWheelPrizes(id, normalizePhone(phone))).spins)
    } catch (x) {
      setItems(null)
      setErr(campaignErrorMessage(x))
    } finally {
      setBusy(false)
    }
  }
  useEffect(() => {
    if (autoRun > 0) {
      setPhone(initialPhone)
      box.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
      if (isValidVnPhone(initialPhone)) {
        setBusy(true)
        myWheelPrizes(id, normalizePhone(initialPhone)).then((r) => setItems(r.spins)).catch((x) => setErr(campaignErrorMessage(x))).finally(() => setBusy(false))
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoRun])
  return (
    <section ref={box} aria-label="Tra lại quà của tôi" className="flex flex-col gap-2 rounded-2xl border border-line-soft bg-white p-4">
      <h2 className="m-0 text-base font-bold">Tra lại quà của tôi</h2>
      <form onSubmit={go} noValidate className="flex flex-col gap-2">
        <label className="flex flex-col gap-1 text-sm text-muted">
          Số điện thoại đã quay
          <input className="input text-ink" type="tel" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} />
        </label>
        <button className="btn border border-brand-700 bg-white !text-brand-700" disabled={busy}>{busy ? 'Đang tra…' : 'Tra quà'}</button>
      </form>
      {err && <Notice tone="error">{err}</Notice>}
      {items && items.length === 0 && <Notice>Chưa có lượt quay nào của số điện thoại này.</Notice>}
      {items && items.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="my-prizes">
          {items.map((s) => (
            <li key={s.id} className="rounded-xl bg-surface p-3 text-sm">
              <b>{s.result === 'WIN' ? s.prize.name : 'Chúc may mắn lần sau'}</b>
              <span className="ml-2 text-muted">{formatDateTimeVN(s.created_at)}</span>
              {s.voucher_code && <div>Mã giảm giá: <b className="tracking-wider">{s.voucher_code}</b>{s.voucher_valid_until ? ` (đến ${formatDateTimeVN(s.voucher_valid_until)})` : ''}</div>}
              {s.pickup_code && <div>Mã nhận quà: <b className="tracking-wider">{s.pickup_code}</b>{s.pickup_expires_at ? ` (nhận trước ${formatDateTimeVN(s.pickup_expires_at)})` : ''}</div>}
              {s.points ? <div>+{s.points} điểm</div> : null}
              {s.result === 'WIN' && <div className="text-muted">{STATE_LABEL[s.state] ?? s.state}</div>}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

export default function LuckyWheel() {
  const st = useCampaigns('WHEEL')
  const reduced = useReducedMotion()
  const [phone, setPhone] = useState('')
  const [spins, setSpins] = useState<number | null>(null)
  const [window_, setWindow] = useState<string | null>(null)
  const [msg, setMsg] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [spinning, setSpinning] = useState(false)
  const [rotation, setRotation] = useState(0)
  const [animate, setAnimate] = useState(false)
  const [index, setIndex] = useState<number | null>(null)
  const [result, setResult] = useState<SpinResult | null>(null)
  const [open, setOpen] = useState(false)
  const [lookupTick, setLookupTick] = useState(0)
  const keyRef = useRef<string | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)

  useEffect(() => {
    try {
      setPhone(sessionStorage.getItem(KEY + '.draft') ?? localStorage.getItem(KEY) ?? '')
    } catch {
      /* ignore */
    }
    return () => clearTimeout(timer.current)
  }, [])
  useEffect(() => {
    try {
      if (phone) sessionStorage.setItem(KEY + '.draft', phone)
    } catch {
      /* ignore */
    }
  }, [phone])

  if (st.status !== 'ready' || !st.campaign) return <EmptyCampaign kind="WHEEL" state={st} />
  const c = st.campaign
  const prizes = c.prizes

  async function check(e: FormEvent) {
    e.preventDefault()
    setErr('')
    setMsg('')
    setSpins(null)
    if (!isValidVnPhone(phone)) return setErr('Số điện thoại không hợp lệ')
    setBusy(true)
    try {
      const p = normalizePhone(phone)
      const r = await checkSpins(c.id, p)
      try {
        localStorage.setItem(KEY, p)
      } catch {
        /* ignore */
      }
      setSpins(r.spins_available)
      setWindow(r.window_ends_at)
      setMsg(r.message)
    } catch (x) {
      setErr(campaignErrorMessage(x))
    } finally {
      setBusy(false)
    }
  }

  async function spin() {
    if (spinning || !spins) return
    setErr('')
    setSpinning(true)
    keyRef.current ??= newIdempotencyKey() // giữ key khi thử lại sau lỗi mạng
    try {
      const r = await spinWheel(c.id, normalizePhone(phone), keyRef.current)
      keyRef.current = null
      const i = Math.min(Math.max(r.wheel_index, 0), prizes.length - 1)
      setIndex(i)
      setResult(r)
      const next = targetRotation(rotation, i, prizes.length, 5, Math.random() * 2 - 1)
      if (reduced) {
        setAnimate(false)
        setRotation(next)
        timer.current = setTimeout(done, 0)
      } else {
        setAnimate(true)
        setRotation(next)
        timer.current = setTimeout(done, WHEEL_DURATION_MS + 150)
      }
      function done() {
        setSpinning(false)
        setOpen(true)
        setSpins((s) => Math.max((s ?? 1) - 1, 0))
        setMsg('')
      }
    } catch (x) {
      const code = (x as { code?: string }).code
      if (code && code !== 'NETWORK_ERROR') keyRef.current = null
      if (code === 'NO_SPIN_AVAILABLE') setSpins(0)
      setErr(campaignErrorMessage(x))
      setSpinning(false)
    }
  }

  return (
    <div className="mx-auto flex max-w-lg flex-col gap-4">
      <section className="flex flex-col gap-2 rounded-2xl bg-gradient-to-br from-brand-700 to-brand-400 p-5 text-white">
        <span className="text-sm font-semibold uppercase tracking-wide opacity-90">Vòng quay may mắn</span>
        <h1 className="m-0 text-2xl leading-8" data-testid="campaign-name">{c.name}</h1>
        {c.intro && <p className="m-0 text-sm opacity-95">{c.intro}</p>}
      </section>

      <Wheel prizes={prizes} rotation={rotation} animate={animate} index={index} />

      <section className="flex flex-col gap-3 rounded-2xl border border-line-soft bg-white p-4" aria-label="Quay thưởng">
        <form onSubmit={check} noValidate className="flex flex-col gap-3">
          <label className="flex flex-col gap-1 text-sm text-muted">
            Số điện thoại đã mua hàng
            <input className="input text-ink" type="tel" inputMode="tel" autoComplete="tel" value={phone} onChange={(e) => { setPhone(e.target.value); setSpins(null) }} disabled={spinning} />
          </label>
          <p className="m-0 text-xs text-muted" data-testid="turnstile-note">Được bảo vệ bởi Cloudflare Turnstile. Lượt quay tính từ đơn đã thanh toán trong thời gian quy định.</p>
          <button className="btn btn-primary" disabled={busy || spinning}>{busy ? 'Đang kiểm tra…' : 'Kiểm tra lượt quay'}</button>
        </form>
        {err && <Notice tone="error">{err}</Notice>}
        {spins !== null && (
          <div className="flex flex-col gap-2" data-testid="check-result">
            <Notice>{spins > 0 ? `Bạn có ${spins} lượt quay.${window_ ? ` ${remainingText(window_)}.` : ''}` : msg || 'Hiện chưa có lượt quay phù hợp cho số điện thoại này.'}</Notice>
            {spins > 0 && (
              <button type="button" className="btn btn-primary min-h-14 text-lg" onClick={() => void spin()} disabled={spinning} data-testid="spin-btn">
                {spinning ? 'Đang quay…' : 'QUAY NGAY'}
              </button>
            )}
          </div>
        )}
        <RulesLink href="/vong-quay/the-le" label="Xem thể lệ chương trình" />
      </section>

      <MyPrizes id={c.id} initialPhone={phone} autoRun={lookupTick} />

      {open && result && (
        <>
          {result.result === 'WIN' && <Confetti />}
          <Popup label={result.result === 'WIN' ? 'Chúc mừng bạn trúng quà' : 'Chúc bạn may mắn lần sau'} tone={result.result === 'WIN' ? 'win' : 'soft'} onClose={() => setOpen(false)}>
            <ResultBody c={c} res={result} phone={normalizePhone(phone)} onClose={() => setOpen(false)} onLookup={() => { setOpen(false); setLookupTick((t) => t + 1) }} />
          </Popup>
        </>
      )}
    </div>
  )
}
