import type { HTMLAttributes, ReactNode } from 'react'
import { cx } from './cx'

export function Card({ className, ...rest }: HTMLAttributes<HTMLElement>) {
  return <section className={cx('rounded-card border border-line bg-white p-4 md:p-5', className)} {...rest} />
}

export function CardHeader({ title, actions, children }: { title: ReactNode; actions?: ReactNode; children?: ReactNode }) {
  return (
    <div className="mb-3 flex flex-wrap items-center gap-2">
      <h2 className="m-0 flex-1 text-base font-semibold md:text-lg">{title}</h2>
      {actions}
      {children}
    </div>
  )
}

export function PageHeader({ title, subtitle, actions }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-4 flex flex-wrap items-center gap-3 md:mb-5">
      <div className="min-w-0 flex-1">
        <h1 className="m-0 text-xl font-bold md:text-2xl">{title}</h1>
        {subtitle && <p className="mt-0.5 text-sm text-muted">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  )
}

type Tone = 'neutral' | 'danger' | 'warning' | 'success' | 'brand'
const TONE: Record<Tone, string> = {
  neutral: 'bg-line-soft text-ink-2',
  danger: 'bg-red-100 text-red-800',
  warning: 'bg-amber-100 text-amber-800',
  success: 'bg-emerald-100 text-emerald-800',
  brand: 'bg-brand-100 text-brand-800',
}

export function Badge({ tone = 'neutral', children }: { tone?: Tone; children: ReactNode }) {
  return (
    <span className={cx('inline-flex items-center whitespace-nowrap rounded-full px-2 py-0.5 text-sm font-semibold', TONE[tone])}>
      {children}
    </span>
  )
}

export function Spinner({ label = 'Đang tải…' }: { label?: string }) {
  return (
    <div role="status" className="flex items-center justify-center gap-2 p-6 text-muted">
      <span className="size-5 animate-spin rounded-full border-2 border-brand-600 border-r-transparent" aria-hidden />
      <span>{label}</span>
    </div>
  )
}

export function EmptyState({ children }: { children: ReactNode }) {
  return <div className="p-6 text-center text-muted">{children}</div>
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const msg = error instanceof Error ? error.message : 'Có lỗi xảy ra'
  return (
    <div role="alert" className="flex flex-col items-center gap-3 p-6 text-center text-red-800">
      <p className="m-0">{msg}</p>
      {onRetry && (
        <button type="button" onClick={onRetry} className="min-h-11 rounded-[10px] border border-line bg-white px-4 font-semibold text-ink-2">
          Thử lại
        </button>
      )}
    </div>
  )
}
