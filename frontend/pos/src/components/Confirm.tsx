import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { Button } from './Button'
import { Icon } from './Icon'

export interface ConfirmOptions {
  title: string
  message?: ReactNode
  confirmLabel?: string
  cancelLabel?: string
  /** danger: thao tác xóa/hủy khó hoàn tác (nút đỏ). */
  tone?: 'default' | 'danger'
}

type Ask = (o: ConfirmOptions) => Promise<boolean>
const Ctx = createContext<Ask | null>(null)

/** Thay window.confirm: `const confirm = useConfirm(); if (await confirm({ title, message, tone: 'danger' })) ...` */
export function useConfirm(): Ask {
  const ask = useContext(Ctx)
  if (!ask) throw new Error('useConfirm cần ConfirmProvider')
  return ask
}

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [opts, setOpts] = useState<ConfirmOptions | null>(null)
  const resolver = useRef<((v: boolean) => void) | null>(null)
  const dlg = useRef<HTMLDialogElement>(null)

  const ask = useCallback<Ask>((o) => {
    resolver.current?.(false)
    setOpts(o)
    return new Promise<boolean>((res) => { resolver.current = res })
  }, [])
  const done = (v: boolean) => {
    resolver.current?.(v)
    resolver.current = null
    setOpts(null)
  }
  useEffect(() => {
    const d = dlg.current
    if (!d) return
    if (opts && !d.open) d.showModal?.()
    if (!opts && d.open) d.close?.()
  }, [opts])

  const danger = opts?.tone === 'danger'
  return (
    <Ctx.Provider value={ask}>
      {children}
      <dialog
        ref={dlg}
        aria-labelledby="confirm-title"
        onCancel={(e) => { e.preventDefault(); done(false) }}
        onClick={(e) => e.target === dlg.current && done(false)}
        className="m-auto w-[min(92vw,420px)] rounded-2xl border-0 bg-white p-0 shadow-xl backdrop:bg-ink/50"
      >
        {opts && (
          <div className="flex flex-col gap-3 p-5">
            <div className="flex items-start gap-3">
              <span className={`grid size-10 flex-none place-items-center rounded-full ${danger ? 'bg-red-50 text-red-700' : 'bg-brand-50 text-brand-700'}`}>
                <Icon name="alert" />
              </span>
              <div className="min-w-0">
                <h2 id="confirm-title" className="m-0 text-lg font-bold">{opts.title}</h2>
                {opts.message && <p className="mb-0 mt-1 text-[15px] text-muted">{opts.message}</p>}
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => done(false)}>{opts.cancelLabel ?? 'Quay lại'}</Button>
              <Button variant={danger ? 'danger' : 'primary'} autoFocus onClick={() => done(true)}>{opts.confirmLabel ?? 'Xác nhận'}</Button>
            </div>
          </div>
        )}
      </dialog>
    </Ctx.Provider>
  )
}
