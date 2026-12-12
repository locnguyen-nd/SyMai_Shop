import { useEffect, useState } from 'react'
import { env } from '../../lib/env'
import { useAuth } from '../../auth/store'
import { Button } from '../../components/Button'
import { Modal } from '../pos/Modal'
import type { Einvoice } from './api'

type Inv = Pick<Einvoice, 'id' | 'invoice_no' | 'series' | 'pdf_url' | 'lookup_url' | 'order_code'>

const title = (i: Inv) => `Hóa đơn ${i.series ?? ''} ${i.invoice_no ?? ''}`.replace(/\s+/g, ' ').trim()
/** Link khách mở được: ưu tiên link tra cứu, rồi PDF. */
export const shareUrl = (i: Inv) => i.lookup_url || i.pdf_url || ''

/** Tải PDF qua server của shop (nhà cung cấp chặn nhúng/CORS nên không gọi thẳng pdf_url). */
async function fetchPdf(id: number): Promise<Blob> {
  const go = (t: string | null) => fetch(`${env.apiBase}/einvoices/${id}/pdf?stream=1`, { headers: t ? { Authorization: `Bearer ${t}` } : {} })
  let r = await go(useAuth.getState().token)
  if (r.status === 401) r = await go(await useAuth.getState().refresh())
  if (!r.ok) throw new Error(`pdf ${r.status}`)
  return r.blob()
}

/** Chia sẻ: thử gửi file PDF (nếu máy chủ nhà cung cấp cho phép tải), sau đó gửi link; không hỗ trợ thì sao chép link. */
export async function shareInvoice(i: Inv): Promise<'shared' | 'copied' | 'cancelled' | 'failed'> {
  const url = shareUrl(i)
  if (!url) return 'failed'
  const text = `${title(i)}${i.order_code ? ` (đơn ${i.order_code})` : ''}`
  try {
    if (i.pdf_url && typeof navigator.canShare === 'function') {
      try {
        const blob = i.id ? await fetchPdf(i.id) : await fetch(i.pdf_url).then((r) => (r.ok ? r.blob() : null))
        if (blob) {
          const file = new File([blob], `${title(i).replace(/\s+/g, '-')}.pdf`, { type: 'application/pdf' })
          if (navigator.canShare({ files: [file] })) {
            await navigator.share({ files: [file], title: text, text })
            return 'shared'
          }
        }
      } catch (e) {
        if (e instanceof DOMException && e.name === 'AbortError') return 'cancelled'
        // CORS/không tải được file → gửi link
      }
    }
    if (typeof navigator.share === 'function') {
      await navigator.share({ title: text, text, url })
      return 'shared'
    }
    await navigator.clipboard.writeText(url)
    return 'copied'
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') return 'cancelled'
    try {
      await navigator.clipboard.writeText(url)
      return 'copied'
    } catch {
      return 'failed'
    }
  }
}

const MSG = { shared: 'Đã mở chia sẻ', copied: 'Đã sao chép link hóa đơn', cancelled: '', failed: 'Không chia sẻ được, thử mở PDF rồi gửi từ đó' } as const

/** Nút xem + chia sẻ hóa đơn đã xuất. Không hiện gì nếu chưa có PDF/link. */
export function InvoiceActions({ inv }: { inv: Inv }) {
  const [open, setOpen] = useState(false)
  const [msg, setMsg] = useState('')
  async function share() {
    setMsg(MSG[await shareInvoice(inv)])
  }
  const url = shareUrl(inv)
  const [blobUrl, setBlobUrl] = useState<string>()
  const [failed, setFailed] = useState(false)
  const id = inv.id
  useEffect(() => {
    if (!open || !id) return
    let alive = true
    let obj: string | undefined
    fetchPdf(id)
      .then((b) => { if (alive) { obj = URL.createObjectURL(b); setBlobUrl(obj) } })
      .catch(() => alive && setFailed(true))
    return () => { alive = false; if (obj) URL.revokeObjectURL(obj); setBlobUrl(undefined) }
  }, [open, id])
  const frameSrc = id ? blobUrl : inv.pdf_url
  if (!inv.pdf_url && !inv.lookup_url) return null
  return (
    <>
      <div className="flex flex-wrap items-center gap-2" data-testid="invoice-actions">
        <Button variant="secondary" onClick={() => setOpen(true)}>Xem hóa đơn</Button>
        <Button variant="secondary" onClick={() => void share()}>Chia sẻ</Button>
        {msg && <span role="status" className="text-sm text-muted">{msg}</span>}
      </div>
      <Modal open={open} title={title(inv)} onClose={() => setOpen(false)} wide>
        <div className="flex flex-col gap-3">
          <h2 className="m-0 text-xl font-bold">{title(inv)}</h2>
          {failed ? (
            <p className="m-0 text-muted">Không tải được PDF. Bấm Mở trong tab mới.</p>
          ) : inv.pdf_url && frameSrc ? (
            <iframe title={title(inv)} src={frameSrc} className="h-[65vh] w-full rounded-[10px] border border-line" />
          ) : inv.pdf_url ? (
            <p className="m-0 text-muted">Đang tải hóa đơn…</p>
          ) : (
            <p className="m-0 text-muted">Hóa đơn chưa có bản PDF. Dùng nút Mở trang tra cứu.</p>
          )}
          <p className="m-0 text-sm text-muted">Nếu khung trống (nhà cung cấp chặn nhúng), bấm Mở trong tab mới.</p>
          <div className="flex flex-wrap gap-2">
            <a className="inline-flex min-h-11 items-center rounded-[10px] border border-line px-4 font-semibold no-underline" href={blobUrl || inv.pdf_url || url} target="_blank" rel="noreferrer">Mở trong tab mới</a>
            <Button variant="secondary" onClick={() => void share()}>Chia sẻ</Button>
            <Button variant="secondary" onClick={() => void navigator.clipboard?.writeText(url).then(() => setMsg(MSG.copied))}>Sao chép link</Button>
            <a className="inline-flex min-h-11 items-center rounded-[10px] border border-line px-4 font-semibold no-underline" href={`https://zalo.me/share?url=${encodeURIComponent(url)}`} target="_blank" rel="noreferrer">Gửi Zalo</a>
            <Button className="ml-auto" onClick={() => setOpen(false)}>Đóng</Button>
          </div>
          {msg && <span role="status" className="text-sm text-muted">{msg}</span>}
        </div>
      </Modal>
    </>
  )
}
