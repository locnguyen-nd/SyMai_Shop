import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Button } from '../../components/Button'
import { Spinner } from '../../components/Card'
import { Receipt } from '../../components/receipt/Receipt'
import type { PaperSize } from '../../components/receipt/config'
import type { ReceiptData } from '../../components/receipt/receiptData'
import {
  chatUrl, downloadBlob, fetchReceiptFile, receiptFileName, receiptShareText, shareReceiptFile, type ChatApp,
} from '../../lib/receiptFile'

const mm = (p: PaperSize) => (p === 'K58' ? 58 : 80)

/**
 * Hộp "Hóa đơn" sau thanh toán: xem trước đúng bản in (ảnh do server vẽ), In / Chia sẻ / Lưu ảnh / Lưu PDF.
 * Server là nguồn duy nhất của bố cục nên ảnh lưu/chia sẻ giống hệt bản in nhiệt (kể cả QR thanh toán).
 */
export function ReceiptActions({
  orderId, data, customerPhone, paper, onPaper, onPrint, printMsg,
}: {
  orderId: number
  data: ReceiptData
  customerPhone?: string | null
  paper: PaperSize
  onPaper: (p: PaperSize) => void
  onPrint: () => void
  printMsg: { ok: boolean; text: string } | null
}) {
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const png = useQuery({
    queryKey: ['receipt-png', orderId, paper],
    queryFn: async () => {
      const blob = await fetchReceiptFile(orderId, 'png', mm(paper))
      const url = await new Promise<string>((res, rej) => {
        const fr = new FileReader()
        fr.onload = () => res(String(fr.result))
        fr.onerror = () => rej(fr.error)
        fr.readAsDataURL(blob)
      })
      return { blob, url }
    },
    staleTime: 60_000,
    retry: false,
  })
  const src = png.data?.url ?? null

  const text = receiptShareText(data.code, data.total)

  async function blob(fmt: 'png' | 'pdf'): Promise<Blob> {
    if (fmt === 'png' && png.data) return png.data.blob
    return fetchReceiptFile(orderId, fmt, mm(paper))
  }
  async function run(key: string, fn: () => Promise<void>) {
    setBusy(key)
    setNote(null)
    try {
      await fn()
    } catch {
      setNote({ ok: false, text: 'Không tạo được file hóa đơn. Kiểm tra mạng rồi thử lại.' })
    } finally {
      setBusy(null)
    }
  }
  const save = (fmt: 'png' | 'pdf') =>
    run(fmt, async () => {
      downloadBlob(await blob(fmt), receiptFileName(data.code, fmt))
      setNote({ ok: true, text: fmt === 'png' ? 'Đã lưu ảnh hóa đơn về máy' : 'Đã lưu PDF hóa đơn về máy' })
    })
  const share = () =>
    run('share', async () => {
      const b = await blob('png')
      const r = await shareReceiptFile(b, data.code, text)
      if (r === 'shared') return setNote({ ok: true, text: 'Đã mở chia sẻ' })
      if (r === 'cancelled') return
      // Trình duyệt máy tính không chia sẻ được file: lưu ảnh + chép nội dung để dán vào Zalo/Messenger.
      downloadBlob(b, receiptFileName(data.code, 'png'))
      await navigator.clipboard?.writeText(text).catch(() => undefined)
      setNote({ ok: true, text: 'Trình duyệt này không chia sẻ trực tiếp: đã lưu ảnh và chép lời nhắn, hãy gửi vào Zalo/Messenger.' })
    })
  const chat = (app: ChatApp) =>
    run(app, async () => {
      const b = await blob('png')
      const r = await shareReceiptFile(b, data.code, text)
      if (r === 'shared' || r === 'cancelled') return
      downloadBlob(b, receiptFileName(data.code, 'png'))
      await navigator.clipboard?.writeText(text).catch(() => undefined)
      window.open(chatUrl(app, customerPhone), '_blank', 'noopener,noreferrer')
      setNote({ ok: true, text: `Đã lưu ảnh và mở ${app === 'zalo' ? 'Zalo' : 'Messenger'}: đính kèm ảnh vào cuộc trò chuyện để gửi khách.` })
    })

  return (
    <div className="flex flex-wrap items-start gap-4" data-testid="receipt-actions">
      <div className="max-h-80 overflow-auto rounded-lg border border-line bg-white p-2">
        {png.isLoading && <Spinner label="Đang vẽ hóa đơn…" />}
        {src && <img src={src} alt={`Hóa đơn ${data.code}`} data-testid="receipt-preview" className="mx-auto block" style={{ width: paper === 'K58' ? 192 : 288 }} />}
        {png.isError && <Receipt data={data} paper={paper} className="mx-auto" />}
      </div>
      <div className="flex min-w-56 flex-1 flex-col gap-2">
        <div role="group" aria-label="Khổ giấy" className="grid grid-cols-2 gap-1 rounded-[10px] bg-surface p-1">
          {(['K80', 'K58'] as const).map((p) => (
            <button key={p} type="button" aria-pressed={paper === p} onClick={() => onPaper(p)}
              className={`min-h-11 rounded-lg text-base font-semibold ${paper === p ? 'bg-white text-brand-800 shadow-sm' : 'text-ink-2'}`}>
              {p}
            </button>
          ))}
        </div>
        <Button size="lg" onClick={onPrint}>In hóa đơn {paper}</Button>
        <Button variant="secondary" size="lg" disabled={busy !== null} onClick={() => void share()}>{busy === 'share' ? 'Đang chuẩn bị…' : 'Chia sẻ'}</Button>
        <div className="grid grid-cols-2 gap-2">
          <Button variant="secondary" disabled={busy !== null} onClick={() => void chat('zalo')}>Zalo</Button>
          <Button variant="secondary" disabled={busy !== null} onClick={() => void chat('messenger')}>Messenger</Button>
          <Button variant="secondary" disabled={busy !== null} onClick={() => void save('png')}>Lưu ảnh</Button>
          <Button variant="secondary" disabled={busy !== null} onClick={() => void save('pdf')}>Lưu PDF</Button>
        </div>
        {printMsg && <p role="status" data-testid="print-msg" className={`m-0 text-sm ${printMsg.ok ? 'text-emerald-700' : 'text-red-800'}`}>{printMsg.text}</p>}
        {note && <p role="status" className={`m-0 text-sm ${note.ok ? 'text-emerald-700' : 'text-red-800'}`}>{note.text}</p>}
      </div>
    </div>
  )
}
