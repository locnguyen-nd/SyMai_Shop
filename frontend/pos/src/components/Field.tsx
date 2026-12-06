import { forwardRef, useId, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes } from 'react'
import { cx } from './cx'

const control =
  'w-full min-h-11 rounded-[10px] border border-line bg-white px-3 text-base text-ink placeholder:text-muted/70 ' +
  'focus:border-brand-600 focus:outline-none focus:ring-2 focus:ring-brand-100 aria-[invalid=true]:border-red-600'

interface FieldShellProps {
  label: ReactNode
  hint?: ReactNode
  error?: string
  required?: boolean
  /** Chiếm toàn bộ hàng trong FormGrid. */
  full?: boolean
  children: (props: { id: string; describedBy?: string; invalid: boolean }) => ReactNode
}

export function FieldShell({ label, hint, error, required, full, children }: FieldShellProps) {
  const id = useId()
  const hintId = hint ? `${id}-hint` : undefined
  const errId = error ? `${id}-err` : undefined
  return (
    <div className={cx('flex flex-col gap-1.5', full && 'sm:col-span-full')}>
      <label htmlFor={id} className="text-sm font-medium text-ink-2">
        {label}
        {required && <span className="ml-0.5 text-red-700" aria-hidden>*</span>}
      </label>
      {children({ id, describedBy: [hintId, errId].filter(Boolean).join(' ') || undefined, invalid: !!error })}
      {hint && !error && <p id={hintId} className="text-sm text-muted">{hint}</p>}
      {error && <p id={errId} role="alert" className="text-sm text-red-700">{error}</p>}
    </div>
  )
}

export interface TextFieldProps extends InputHTMLAttributes<HTMLInputElement> {
  label: ReactNode
  hint?: ReactNode
  error?: string
  full?: boolean
}

export const TextField = forwardRef<HTMLInputElement, TextFieldProps>(function TextField(
  { label, hint, error, full, required, className, ...rest },
  ref,
) {
  return (
    <FieldShell label={label} hint={hint} error={error} required={required} full={full}>
      {({ id, describedBy, invalid }) => (
        <input
          ref={ref}
          id={id}
          required={required}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          className={cx(control, className)}
          {...rest}
        />
      )}
    </FieldShell>
  )
})

export interface SelectFieldProps extends SelectHTMLAttributes<HTMLSelectElement> {
  label: ReactNode
  hint?: ReactNode
  error?: string
  full?: boolean
}

export const SelectField = forwardRef<HTMLSelectElement, SelectFieldProps>(function SelectField(
  { label, hint, error, full, required, className, children, ...rest },
  ref,
) {
  return (
    <FieldShell label={label} hint={hint} error={error} required={required} full={full}>
      {({ id, describedBy, invalid }) => (
        <select
          ref={ref}
          id={id}
          required={required}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          className={cx(control, 'pr-8', className)}
          {...rest}
        >
          {children}
        </select>
      )}
    </FieldShell>
  )
})

/**
 * Lưới form responsive (wireframe: điện thoại 1 cột, tablet 2 cột, desktop 2–3 cột).
 * `cols={3}` để dùng 3 cột từ xl.
 */
export function FormGrid({ cols = 2, className, children }: { cols?: 2 | 3; className?: string; children: ReactNode }) {
  return (
    <div className={cx('grid grid-cols-1 gap-4 sm:grid-cols-2', cols === 3 && 'xl:grid-cols-3', className)}>{children}</div>
  )
}
