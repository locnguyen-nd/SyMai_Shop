import type { ReactNode } from 'react'
import { cx } from '../../components/cx'

export interface TabDef<K extends string> {
  key: K
  label: string
}

/** Thanh tab cuộn ngang trong khung (không làm trang cuộn ngang), vùng chạm ≥ 44px. */
export function Tabs<K extends string>({ tabs, value, onChange, label }: { tabs: TabDef<K>[]; value: K; onChange: (k: K) => void; label: string }) {
  return (
    <div role="tablist" aria-label={label} className="mb-4 flex gap-1 overflow-x-auto border-b border-line">
      {tabs.map((t) => (
        <button
          key={t.key}
          type="button"
          role="tab"
          aria-selected={value === t.key}
          onClick={() => onChange(t.key)}
          className={cx(
            'min-h-11 shrink-0 whitespace-nowrap border-b-2 px-3 text-[15px]',
            value === t.key ? 'border-brand-700 font-semibold text-brand-800' : 'border-transparent text-ink-2 hover:bg-brand-50',
          )}
        >
          {t.label}
        </button>
      ))}
    </div>
  )
}

export function Notice({ tone, children }: { tone: 'ok' | 'error'; children: ReactNode }) {
  return (
    <p role={tone === 'error' ? 'alert' : 'status'} className={cx('m-0 rounded-lg px-3 py-2 text-sm', tone === 'error' ? 'bg-red-50 text-red-800' : 'bg-emerald-50 text-emerald-800')}>
      {children}
    </p>
  )
}

/** Ô bật/tắt có nhãn (vùng chạm cả hàng ≥ 44px). */
export function Toggle({ label, hint, checked, onChange, disabled }: { label: ReactNode; hint?: ReactNode; checked: boolean; onChange: (v: boolean) => void; disabled?: boolean }) {
  return (
    <label className="flex min-h-11 cursor-pointer items-start gap-3 py-1.5">
      <input type="checkbox" className="mt-1 size-5 accent-[var(--color-brand-700)]" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <span className="min-w-0 text-[15px]">
        {label}
        {hint && <span className="block text-sm text-muted">{hint}</span>}
      </span>
    </label>
  )
}

export const toNum = (v: string) => (v.trim() === '' ? 0 : Number(v.replace(/\D/g, '')))

/** `datetime-local` (giờ VN, không múi giờ) ⇄ ISO. */
export function isoToLocalInput(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(new Date(iso).getTime() + 7 * 3600_000)
  return d.toISOString().slice(0, 16)
}
export function localInputToIso(v: string): string | null {
  return v ? new Date(v + ':00+07:00').toISOString() : null
}
