import { useEffect, useRef, type ReactNode } from 'react'
import { cx } from './cx'
import { Icon } from './Icon'

/** Drawer trái dùng <dialog> native: có focus trap, Esc để đóng, nền mờ. */
export function Drawer({
  open,
  onClose,
  title,
  side = 'left',
  children,
}: {
  open: boolean
  onClose: () => void
  title: string
  side?: 'left' | 'bottom'
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) d.showModal?.()
    if (!open && d.open) d.close?.()
  }, [open])

  return (
    <dialog
      ref={ref}
      aria-label={title}
      onClose={onClose}
      onCancel={onClose}
      onClick={(e) => e.target === ref.current && onClose()}
      className={cx(
        'm-0 max-h-none max-w-none bg-white p-0 shadow-xl backdrop:bg-ink/40',
        side === 'left' ? 'h-dvh w-[min(300px,85vw)]' : 'top-auto bottom-0 w-full rounded-t-2xl',
      )}
    >
      <div className="flex h-full flex-col">
        <div className="flex items-center gap-2 border-b border-line px-4 py-2">
          <b className="flex-1 text-base">{title}</b>
          <button type="button" onClick={onClose} aria-label="Đóng" className="inline-flex size-11 items-center justify-center rounded-lg hover:bg-brand-50">
            <Icon name="close" />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto safe-bottom">{children}</div>
      </div>
    </dialog>
  )
}
