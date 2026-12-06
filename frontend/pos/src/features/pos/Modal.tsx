import { useEffect, useRef, type ReactNode } from 'react'
import { cx } from '../../components/cx'

/**
 * Hộp thoại <dialog> native (focus trap + Esc). Điện thoại: bám đáy như bottom sheet; ≥ sm: giữa màn hình.
 * `dismissible=false` chặn Esc/nhấp nền (khi đang gửi đơn).
 */
export function Modal({
  open,
  title,
  onClose,
  dismissible = true,
  wide,
  children,
}: {
  open: boolean
  title: string
  onClose: () => void
  dismissible?: boolean
  wide?: boolean
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) d.showModal?.()
    if (!open && d.open) d.close?.()
  }, [open])

  if (!open) return <dialog ref={ref} aria-label={title} className="hidden" />
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        if (dismissible) onClose()
      }}
      onClick={(e) => e.target === ref.current && dismissible && onClose()}
      className={cx(
        'm-0 max-h-dvh w-full max-w-none overflow-y-auto bg-white p-0 shadow-xl backdrop:bg-ink/50',
        'mt-auto rounded-t-2xl sm:m-auto sm:rounded-2xl',
        wide ? 'sm:max-w-3xl' : 'sm:max-w-md',
      )}
    >
      <div className="p-4 sm:p-6">{children}</div>
    </dialog>
  )
}
