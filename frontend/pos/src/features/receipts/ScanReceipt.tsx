import { useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { newIdempotencyKey } from '@symai/api'
import { call, errMsg } from '../admin/http'
import { Button } from '../../components/Button'
import { resizeToWebp } from '../products/image'
import { ScanReview, needsReview, type ScanResult } from './ScanReview'

const MAX_IMAGES = 5
const POLL_MS = 2000
const POLL_MAX = 45 // ~90 giây

interface ScanOut {
  id: number
  status: 'PENDING' | 'PROCESSING' | 'DONE' | 'FAILED'
  receipt_id?: number | null
  error?: string | null
  lines?: ScanResult['lines']
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** Chụp/chọn ảnh phiếu NCC → upload R2 (presign) → tạo scan → đợi OCR → mở phiếu nhập nháp để kiểm tra (O-08). */
export function ScanReceipt({ supplierId }: { supplierId?: number }) {
  const nav = useNavigate()
  const input = useRef<HTMLInputElement>(null)
  const [step, setStep] = useState<string>()
  const [error, setError] = useState<string>()
  const [review, setReview] = useState<ScanResult | null>(null)

  const run = async (files: File[]) => {
    setError(undefined)
    setReview(null)
    try {
      const picked = files.slice(0, MAX_IMAGES)
      setStep('Đang xử lý ảnh…')
      const blobs = await Promise.all(picked.map((f) => resizeToWebp(f, 1600)))
      setStep('Đang tải ảnh lên…')
      const p = await call<{ uploads: { key: string; put_url: string; content_type: string }[] }>('POST', '/inventory/receipt-scans/presign', {
        body: { count: blobs.length, content_type: 'image/webp' },
      })
      await Promise.all(
        p.uploads.map(async (u, i) => {
          const res = await fetch(u.put_url, { method: 'PUT', headers: { 'Content-Type': u.content_type }, body: blobs[i] })
          if (!res.ok) throw new Error(`Tải ảnh lên thất bại (${res.status})`)
        }),
      )
      setStep('Đang đọc phiếu…')
      const body = { image_keys: p.uploads.map((u) => u.key), ...(supplierId ? { supplier_id: supplierId } : {}) }
      let scan = await call<ScanOut>('POST', '/inventory/receipt-scans', { body, idempotencyKey: newIdempotencyKey() })
      for (let i = 0; i < POLL_MAX && (scan.status === 'PENDING' || scan.status === 'PROCESSING'); i++) {
        await sleep(POLL_MS)
        scan = await call<ScanOut>('GET', `/inventory/receipt-scans/${scan.id}`)
      }
      if (scan.status === 'DONE' && scan.receipt_id) {
        const lines = scan.lines ?? []
        // Có dòng chưa khớp / số liệu bất thường: dừng lại cho người dùng xử lý, không mở phiếu trống.
        if (lines.length > 0 && needsReview(lines)) return void setReview({ id: scan.id, receipt_id: scan.receipt_id, lines })
        nav(`/receipts?draft=${scan.receipt_id}`)
        return
      }
      setError(scan.status === 'FAILED' ? `Không đọc được phiếu${scan.error ? `: ${scan.error}` : ''}. Hãy chụp lại rõ hơn hoặc nhập tay.` : 'Đọc phiếu quá lâu, thử lại sau ít phút.')
    } catch (e) {
      const msg = errMsg(e)
      setError(/not found|disabled|404/i.test(msg) ? 'Chức năng chụp phiếu chưa bật. Chủ shop bật "OCR phiếu nhập" trong Cài đặt.' : msg)
    } finally {
      setStep(undefined)
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <input
        ref={input}
        type="file"
        accept="image/*"
        capture="environment"
        multiple
        className="sr-only"
        aria-label="Chọn ảnh phiếu nhà cung cấp"
        onChange={(e) => {
          const f = Array.from(e.target.files ?? [])
          e.target.value = ''
          if (f.length) void run(f)
        }}
      />
      <Button variant="secondary" loading={!!step} onClick={() => input.current?.click()}>
        {step ?? 'Chụp phiếu NCC (tự điền)'}
      </Button>
      {error && <p role="alert" className="m-0 text-sm text-red-700">{error}</p>}
      {review && <ScanReview scan={review} onChange={(r) => setReview({ ...r, receipt_id: r.receipt_id ?? review.receipt_id })} onOpen={() => nav(`/receipts?draft=${review.receipt_id}`)} />}
    </div>
  )
}
