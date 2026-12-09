import { forwardRef, type TextareaHTMLAttributes, type ReactNode } from 'react'
import { FieldShell } from '../../components/Field'
import { cx } from '../../components/cx'

const control =
  'w-full min-h-11 rounded-[10px] border border-line bg-white px-3 py-2 text-base text-ink placeholder:text-muted/70 ' +
  'focus:border-brand-600 focus:outline-none focus:ring-2 focus:ring-brand-100 aria-[invalid=true]:border-red-600 disabled:bg-surface disabled:text-muted'

export const TextAreaField = forwardRef<HTMLTextAreaElement, TextareaHTMLAttributes<HTMLTextAreaElement> & { label: ReactNode; hint?: ReactNode; error?: string; full?: boolean }>(
  function TextAreaField({ label, hint, error, full, required, className, ...rest }, ref) {
    return (
      <FieldShell label={label} hint={hint} error={error} required={required} full={full}>
        {({ id, describedBy, invalid }) => <textarea ref={ref} id={id} aria-invalid={invalid} aria-describedby={describedBy} className={cx(control, 'min-h-28', className)} {...rest} />}
      </FieldShell>
    )
  },
)

export function Section({ title, hint, children }: { title: string; hint?: ReactNode; children: ReactNode }) {
  return (
    <fieldset className="m-0 flex flex-col gap-4 rounded-card border border-line bg-white p-4 md:p-5">
      <legend className="px-1 text-base font-semibold">{title}</legend>
      {hint && <p className="m-0 -mt-2 text-sm text-muted">{hint}</p>}
      {children}
    </fieldset>
  )
}
