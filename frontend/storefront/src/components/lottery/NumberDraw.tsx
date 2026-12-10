import { useEffect, useRef, useState, type FormEvent } from 'react'
import type { PublicCampaign, TakeNumberResult } from '@symai/api'
import { takeNumber } from '../../lib/api'
import { announceText, campaignErrorMessage, downloadCard, formatDateVN, numberCard } from '../../lib/campaigns'
import { isValidVnPhone, normalizePhone } from '../../lib/format'
import { EmptyCampaign, GiftIcon, Notice, Popup, RulesLink, useCampaigns, useReducedMotion } from './shared'

const KEY = 'symai.draw.contact.v1'
const load = (): { name?: string; phone?: string } => {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? '{}')
  } catch {
    return {}
  }
}
const DRAFT = 'symai.draw.draft.v1'
const loadDraft = (): { name?: string; phone?: string; consent?: boolean } => {
  try {
    return JSON.parse(sessionStorage.getItem(DRAFT) ?? '{}')
  } catch {
    return {}
  }
}
const ROLL_MS = 1700

/** Ô số quay: các chữ số nhảy ngẫu nhiên rồi dừng ở số thật. Giảm chuyển động: hiện thẳng số thật. */
function Roller({ digits, value, rolling }: { digits: number; value: string | null; rolling: boolean }) {
  const [text, setText] = useState(() => '0'.repeat(digits))
  useEffect(() => {
    if (!rolling) return
    const t = setInterval(() => setText(Array.from({ length: digits }, () => Math.floor(Math.random() * 10)).join('')), 70)
    return () => clearInterval(t)
  }, [rolling, digits])
  const shown = rolling ? text : (value ?? '0'.repeat(digits))
  return (
    <div className="flex justify-center gap-2" role="img" aria-label={rolling ? 'Đang quay số' : value ? `Số của bạn ${value}` : 'Chưa có số'} data-testid="roller">
      {shown.split('').map((d, i) => (
        <span key={i} className={`flex h-16 w-12 items-center justify-center rounded-xl border-2 text-4xl font-extrabold tabular-nums ${rolling ? 'border-brand-300 bg-brand-50 text-brand-400' : 'border-brand-700 bg-white text-brand-700'}`}>
          {d}
        </span>
      ))}
    </div>
  )
}

export default function NumberDraw() {
  const st = useCampaigns('NUMBER')
  const reduced = useReducedMotion()
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [consent, setConsent] = useState(false)
  const [err, setErr] = useState('')
  const [rolling, setRolling] = useState(false)
  const [result, setResult] = useState<TakeNumberResult | null>(null)
  const [open, setOpen] = useState(false)
  const submitRef = useRef<HTMLButtonElement>(null)

  const [restored, setRestored] = useState(false)
  // Khôi phục form: nháp phiên (khi khách đi đọc thể lệ rồi quay lại) ưu tiên hơn thông tin lần trước.
  useEffect(() => {
    const c = load()
    const d = loadDraft()
    setName(d.name ?? c.name ?? '')
    setPhone(d.phone ?? c.phone ?? '')
    setConsent(!!d.consent)
    setRestored(true)
  }, [])
  useEffect(() => {
    if (!restored) return
    try {
      sessionStorage.setItem(DRAFT, JSON.stringify({ name, phone, consent }))
    } catch {
      /* ignore */
    }
  }, [restored, name, phone, consent])

  if (st.status !== 'ready' || !st.campaign) return <EmptyCampaign kind="NUMBER" state={st} />
  const c: PublicCampaign = st.campaign
  const digits = String(c.number_max ?? 9999).length
  const ended = !!c.announced_at

  async function submit(e: FormEvent) {
    e.preventDefault()
    setErr('')
    if (!name.trim()) return setErr('Nhập họ tên của bạn')
    if (!isValidVnPhone(phone)) return setErr('Số điện thoại không hợp lệ')
    if (!consent) return setErr('Bạn cần đồng ý thể lệ và việc xử lý dữ liệu cá nhân')
    setRolling(!reduced)
    const started = Date.now()
    try {
      const p = normalizePhone(phone)
      const r = await takeNumber(c.id, { full_name: name.trim(), phone: p, consent: true })
      try {
        localStorage.setItem(KEY, JSON.stringify({ name: name.trim(), phone: p }))
      } catch {
        /* ignore */
      }
      if (!reduced) await new Promise((res) => setTimeout(res, Math.max(0, ROLL_MS - (Date.now() - started))))
      setResult(r)
      setOpen(true)
    } catch (x) {
      setErr(campaignErrorMessage(x))
    } finally {
      setRolling(false)
    }
  }

  const close = () => {
    setOpen(false)
    submitRef.current?.focus()
  }

  return (
    <div className="mx-auto flex max-w-lg flex-col gap-4">
      <section className="flex flex-col gap-2 rounded-2xl bg-gradient-to-br from-brand-700 to-brand-400 p-5 text-white">
        <span className="text-sm font-semibold uppercase tracking-wide opacity-90">Quay số trúng quà</span>
        <h1 className="m-0 text-2xl leading-8" data-testid="campaign-name">
          {c.name}
        </h1>
        {c.intro && <p className="m-0 text-sm opacity-95">{c.intro}</p>}
        <p className="m-0 text-sm font-semibold">{announceText(c.announce_at)}</p>
      </section>

      {c.prizes.length > 0 && (
        <section aria-label="Giải thưởng" className="rounded-2xl border border-line-soft bg-white p-4">
          <h2 className="m-0 mb-2 text-base font-bold">Giải thưởng</h2>
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
            {[...c.prizes]
              .sort((a, b) => (a.rank ?? 99) - (b.rank ?? 99))
              .map((p) => (
                <li key={p.id} className="flex items-center gap-3 rounded-xl bg-surface px-3 py-2">
                  <GiftIcon className="h-8 w-8 flex-none" />
                  <span className="min-w-0 flex-1">
                    {p.rank != null && <b className="mr-1 text-brand-700">Giải {p.rank}:</b>}
                    {p.name}
                  </span>
                  <span className="flex-none text-sm text-muted">x{p.winners}</span>
                </li>
              ))}
          </ul>
        </section>
      )}

      {ended ? (
        <div className="flex flex-col items-center gap-3 rounded-2xl bg-white p-6 text-center" data-testid="draw-ended">
          <p className="m-0 font-semibold">Chương trình đã công bố kết quả ngày {formatDateVN(c.announced_at!)}.</p>
          <a href="/lay-so/ket-qua" className="btn btn-primary">
            Xem người trúng giải
          </a>
        </div>
      ) : (
        <form onSubmit={submit} noValidate className="flex flex-col gap-3 rounded-2xl border border-line-soft bg-white p-4" aria-label="Lấy số">
          <Roller digits={digits} value={result?.number_text ?? null} rolling={rolling} />
          <label className="flex flex-col gap-1 text-sm text-muted">
            Họ và tên
            <input className="input text-ink" autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} maxLength={100} />
          </label>
          <label className="flex flex-col gap-1 text-sm text-muted">
            Số điện thoại
            <input className="input text-ink" type="tel" inputMode="tel" autoComplete="tel" value={phone} onChange={(e) => setPhone(e.target.value)} />
          </label>
          <label className="flex min-h-11 items-start gap-3 text-sm">
            <input type="checkbox" className="mt-1 size-5 flex-none accent-[var(--color-brand-700)]" checked={consent} onChange={(e) => setConsent(e.target.checked)} />
            <span>
              Tôi đã đọc và đồng ý <a href="/lay-so/the-le">thể lệ chương trình</a> và việc shop xử lý họ tên, số điện thoại để quay số, công bố và trao giải.
            </span>
          </label>
          {/* Placeholder Turnstile: widget thật do getTurnstileToken() gắn khi có PUBLIC_TURNSTILE_SITEKEY (ẩn, chỉ hiện khi Cloudflare cần tương tác). */}
          <p className="m-0 text-xs text-muted" data-testid="turnstile-note">
            Trang được bảo vệ bởi Cloudflare Turnstile để chống lạm dụng.
          </p>
          {err && <Notice tone="error">{err}</Notice>}
          <button ref={submitRef} className="btn btn-primary" disabled={rolling}>
            {rolling ? 'Đang quay số…' : 'Lấy số may mắn'}
          </button>
          <p className="m-0 text-xs text-muted">Mỗi số điện thoại chỉ có 1 số. Đã lấy rồi? Nhập lại thông tin để xem lại số của bạn.</p>
          <RulesLink href="/lay-so/the-le" />
        </form>
      )}

      {open && result && (
        <Popup label="Số của bạn" onClose={close}>
          <GiftIcon />
          <p className="m-0 text-sm text-muted">{result.already ? 'Bạn đã lấy số rồi, đây là số của bạn' : 'Số của bạn'}</p>
          <b className="text-6xl font-extrabold tracking-wider text-brand-700" data-testid="my-number">
            {result.number_text}
          </b>
          <p className="m-0 rounded-xl bg-amber-50 px-3 py-2 font-semibold text-amber-900" data-testid="screenshot-hint">
            Hãy chụp màn hình lại số này
          </p>
          <p className="m-0 text-sm" data-testid="announce-line">
            {announceText(result.announce_at ?? c.announce_at)}
          </p>
          <div className="flex w-full flex-col gap-2">
            <button type="button" className="btn btn-primary" onClick={() => downloadCard(numberCard(c, result.number_text, result.announce_at ?? c.announce_at), `so-du-thuong-${result.number_text}.png`)}>
              Tải ảnh số
            </button>
            <button type="button" className="btn border border-line bg-white !text-ink-2" onClick={close}>
              Đóng
            </button>
          </div>
        </Popup>
      )}
    </div>
  )
}
