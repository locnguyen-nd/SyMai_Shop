import { useEffect, useState, type FormEvent } from 'react'
import type { MyNumberPrize, PublicCampaign, WinnersResult } from '@symai/api'
import { fetchWinners, myNumber } from '../../lib/api'
import { announceText, campaignErrorMessage } from '../../lib/campaigns'
import { isValidVnPhone, normalizePhone } from '../../lib/format'
import { EmptyCampaign, Notice, useCampaigns } from './shared'

function Mine({ id }: { id: number }) {
  const [phone, setPhone] = useState('')
  const [res, setRes] = useState<MyNumberPrize | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  async function go(e: FormEvent) {
    e.preventDefault()
    setErr('')
    setRes(null)
    if (!isValidVnPhone(phone)) return setErr('Số điện thoại không hợp lệ')
    setBusy(true)
    try {
      setRes(await myNumber(id, normalizePhone(phone)))
    } catch (x) {
      setErr(campaignErrorMessage(x))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form onSubmit={go} noValidate className="flex flex-col gap-2 rounded-xl bg-surface p-3" aria-label="Tra số của tôi">
      <label className="flex flex-col gap-1 text-sm text-muted">
        Số điện thoại đã đăng ký
        <input className="input text-ink" type="tel" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} />
      </label>
      <button className="btn btn-primary" disabled={busy}>
        {busy ? 'Đang tra…' : 'Tra số của tôi'}
      </button>
      {err && <Notice tone="error">{err}</Notice>}
      {res && (
        <div data-testid="mine-result" className="flex flex-col gap-1">
          {res.number == null ? (
            <Notice>Chưa tìm thấy số nào cho số điện thoại này.</Notice>
          ) : res.prize ? (
            <Notice>
              Số <b>{res.number_text}</b> của bạn đã trúng <b>{res.prize.name}</b>. Hãy đến cửa hàng mang theo số điện thoại để nhận quà.
            </Notice>
          ) : (
            <Notice>
              Số của bạn là <b>{res.number_text}</b>. {res.announced ? 'Rất tiếc số này chưa trúng giải, chúc bạn may mắn lần sau.' : announceText(res.announce_at)}
            </Notice>
          )}
        </div>
      )}
    </form>
  )
}

function Winners({ c }: { c: PublicCampaign }) {
  const [w, setW] = useState<WinnersResult | null>(null)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    fetchWinners(c.id).then(setW).catch(() => setFailed(true))
  }, [c.id])
  return (
    <section aria-label={c.name} className="flex flex-col gap-3 rounded-2xl border border-line-soft bg-white p-4" data-testid="result-campaign">
      <h2 className="m-0 text-lg font-bold">{c.name}</h2>
      {failed && <Notice tone="error">Không tải được kết quả, vui lòng thử lại sau.</Notice>}
      {w && !w.announced && w.winners.length === 0 && <Notice>Kết quả chưa được công bố. {announceText(c.announce_at)}.</Notice>}
      {w && w.winners.length > 0 && (
        <>
          {!w.announced && <Notice>Đang công bố từng giải, mời bạn theo dõi thêm.</Notice>}
          <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="winner-list">
            {w.winners.map((x, i) => (
              <li key={i} className="flex items-center justify-between gap-3 rounded-xl bg-surface px-3 py-2">
                <span className="min-w-0">
                  <b className="block">{x.rank != null ? `Giải ${x.rank}: ` : ''}{x.prize_name}</b>
                  <span className="text-sm text-muted">
                    {x.full_name_masked} · {x.phone_masked}
                  </span>
                </span>
                <b className="flex-none text-xl text-brand-700">{x.number_text}</b>
              </li>
            ))}
          </ul>
        </>
      )}
      <Mine id={c.id} />
    </section>
  )
}

export default function NumberResults() {
  const st = useCampaigns('NUMBER')
  if (st.status !== 'ready') return <EmptyCampaign kind="NUMBER" state={st} />
  const list = st.list.filter((c) => c.kind === 'NUMBER')
  if (!list.length) return <EmptyCampaign kind="NUMBER" state={st} />
  return (
    <div className="mx-auto flex max-w-lg flex-col gap-4">
      {list.map((c) => (
        <Winners key={c.id} c={c} />
      ))}
      <a href="/lay-so" className="inline-flex min-h-11 items-center font-semibold">
        Quay về trang lấy số
      </a>
    </div>
  )
}
