import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import type { PublicCampaign } from '@symai/api'
import { fetchActiveCampaigns } from '../../lib/api'
import { confettiPieces, pickCampaign } from '../../lib/campaigns'

/** Người dùng bật "giảm chuyển động": bỏ xoay, đếm số, pháo giấy; hiện kết quả ngay. */
export function useReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false)
  useEffect(() => {
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)')
    setReduced(mq.matches)
    const on = (e: MediaQueryListEvent) => setReduced(e.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])
  return reduced
}

export type CampaignState = { status: 'loading' } | { status: 'error' } | { status: 'ready'; list: PublicCampaign[]; campaign?: PublicCampaign }

/** Tải GET /store/campaigns/active một lần và chọn chương trình theo loại. */
export function useCampaigns(kind: 'WHEEL' | 'NUMBER'): CampaignState & { reload: () => void } {
  const [state, setState] = useState<CampaignState>({ status: 'loading' })
  const [n, setN] = useState(0)
  useEffect(() => {
    let alive = true
    setState({ status: 'loading' })
    fetchActiveCampaigns()
      .then((list) => alive && setState({ status: 'ready', list, campaign: pickCampaign(list, kind) }))
      .catch(() => alive && setState({ status: 'error' }))
    return () => {
      alive = false
    }
  }, [kind, n])
  return { ...state, reload: () => setN((x) => x + 1) }
}

export function Notice({ tone = 'info', children }: { tone?: 'info' | 'error'; children: ReactNode }) {
  return (
    <p role={tone === 'error' ? 'alert' : 'status'} className={`m-0 rounded-xl p-3 text-sm ${tone === 'error' ? 'bg-red-50 text-red-800' : 'bg-brand-50 text-brand-800'}`}>
      {children}
    </p>
  )
}

export function EmptyCampaign({ kind, state }: { kind: 'WHEEL' | 'NUMBER'; state: CampaignState & { reload: () => void } }) {
  if (state.status === 'loading') return <div className="min-h-[40vh]" aria-busy="true" />
  if (state.status === 'error')
    return (
      <div className="flex flex-col items-center gap-3 rounded-2xl bg-white p-8 text-center">
        <p className="m-0 font-semibold">Không tải được chương trình.</p>
        <button type="button" className="btn btn-primary" onClick={state.reload}>
          Thử lại
        </button>
      </div>
    )
  return (
    <div className="flex flex-col items-center gap-3 rounded-2xl bg-white p-8 text-center" data-testid="no-campaign">
      <p className="m-0 font-semibold">{kind === 'WHEEL' ? 'Hiện chưa có vòng quay may mắn nào đang diễn ra.' : 'Hiện chưa có chương trình lấy số nào đang diễn ra.'}</p>
      <p className="m-0 text-sm text-muted">Theo dõi mục Khuyến mãi để không bỏ lỡ chương trình mới.</p>
      <a href="/khuyen-mai" className="btn btn-primary">
        Xem khuyến mãi
      </a>
    </div>
  )
}

const KEYFRAMES = `
@keyframes confetti-fall { 0% { transform: translate3d(0,-20px,0) rotate(0deg); opacity: 1 } 100% { transform: translate3d(var(--drift),110vh,0) rotate(720deg); opacity: .9 } }
@keyframes pop-in { 0% { transform: scale(.85); opacity: 0 } 100% { transform: scale(1); opacity: 1 } }
`

/** Pháo giấy CSS (không canvas, không thư viện); không render khi giảm chuyển động. */
export function Confetti() {
  const reduced = useReducedMotion()
  const pieces = useMemo(() => confettiPieces(46), [])
  if (reduced) return null
  return (
    <div aria-hidden="true" data-testid="confetti" className="pointer-events-none fixed inset-0 z-[70] overflow-hidden">
      <style>{KEYFRAMES}</style>
      {pieces.map((p, i) => (
        <i
          key={i}
          style={
            {
              position: 'absolute',
              top: 0,
              left: `${p.left}%`,
              width: p.size,
              height: p.size * 1.6,
              background: p.color,
              borderRadius: 2,
              transform: `rotate(${p.rotate}deg)`,
              animation: `confetti-fall ${p.duration}s ${p.delay}s ease-in forwards`,
              '--drift': `${p.drift}px`,
            } as React.CSSProperties
          }
        />
      ))}
    </div>
  )
}

/** Hộp thoại native (focus trap, Esc). Đóng khi bấm nền. */
export function Popup({ label, onClose, children, tone = 'win' }: { label: string; onClose: () => void; children: ReactNode; tone?: 'win' | 'soft' }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    if (d && !d.open) d.showModal()
    return () => {
      if (d?.open) d.close()
    }
  }, [])
  return (
    <dialog
      ref={ref}
      aria-label={label}
      data-testid="result-dialog"
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      onClick={(e) => e.target === ref.current && onClose()}
      className="m-auto w-[calc(100%-2rem)] max-w-sm overflow-visible rounded-3xl border-0 bg-transparent p-0 backdrop:bg-ink/60"
    >
      <style>{KEYFRAMES}</style>
      <div
        className={`flex max-h-[88vh] flex-col items-center gap-3 overflow-y-auto rounded-3xl p-5 text-center shadow-2xl motion-safe:animate-[pop-in_.35s_ease-out] ${
          tone === 'win' ? 'bg-gradient-to-b from-brand-50 to-white' : 'bg-gradient-to-b from-mint-50 to-white'
        }`}
      >
        {children}
      </div>
    </dialog>
  )
}

export async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const ta = document.createElement('textarea')
    ta.value = text
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    ta.remove()
  }
}

export function GiftIcon({ className = 'h-16 w-16' }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 64" className={className} aria-hidden="true">
      <rect x="8" y="26" width="48" height="30" rx="4" fill="#f9a8d4" />
      <rect x="6" y="18" width="52" height="12" rx="4" fill="#be185d" />
      <rect x="28" y="18" width="8" height="38" fill="#fbbf24" />
      <path d="M32 18c-6-12-18-10-14-3 2 3 8 3 14 3Zm0 0c6-12 18-10 14-3-2 3-8 3-14 3Z" fill="none" stroke="#be185d" strokeWidth="3" strokeLinejoin="round" />
    </svg>
  )
}

export function RulesLink({ href, label = 'Xem thể lệ' }: { href: string; label?: string }) {
  return (
    <a href={href} className="inline-flex min-h-11 items-center font-semibold">
      {label}
    </a>
  )
}
