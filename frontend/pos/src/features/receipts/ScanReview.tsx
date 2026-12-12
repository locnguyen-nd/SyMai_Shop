import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { call, errMsg } from '../admin/http'
import { Badge } from '../../components/Card'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'

export interface ScanLine {
  line_no: number
  raw_name: string
  qty: number | null
  unit_text: string | null
  unit_cost: number | null
  product_id: number | null
  product_name: string | null
  status: 'MATCHED' | 'UNMATCHED' | 'CONFIRMED' | 'SKIPPED'
  warnings: string[]
}
export interface ScanResult {
  id: number
  receipt_id?: number | null
  lines: ScanLine[]
}

export const WARNING_TEXT: Record<string, string> = {
  QTY_SCALED: 'Số lượng đã tự chia 1000 (phiếu in dạng 2,000 = 2) — kiểm lại',
  QTY_SUSPECT: 'Số lượng bất thường (nguyên nghìn) — kiểm lại',
  TOTAL_MISMATCH: 'Số lượng × đơn giá lệch thành tiền trên phiếu — kiểm lại',
}

/** "Đã đọc N dòng, M dòng chưa khớp." */
export const summaryText = (lines: ScanLine[]) => {
  const open = lines.filter((l) => l.status === 'UNMATCHED').length
  return `Đã đọc ${lines.length} dòng${open ? `, ${open} dòng chưa khớp sản phẩm` : ', tất cả đã khớp'}.`
}

/** Có gì cần người dùng xem lại trước khi mở phiếu nháp không (dòng chưa khớp hoặc số liệu bất thường). */
export const needsReview = (lines: ScanLine[]) => lines.some((l) => l.status === 'UNMATCHED' || l.warnings.some((w) => w in WARNING_TEXT))

type Sellable = Schemas['SellableUnit']

function Picker({ scanId, line, onDone }: { scanId: number; line: ScanLine; onDone: (s: ScanResult) => void }) {
  const qc = useQueryClient()
  const [q, setQ] = useState('')
  const [err, setErr] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [creating, setCreating] = useState(false)
  const [unit, setUnit] = useState(line.unit_text ?? '')
  const [price, setPrice] = useState(String(Math.ceil(((line.unit_cost ?? 0) * 1.3) / 1000) * 1000))
  const [name, setName] = useState(line.raw_name)
  const text = q.trim()
  const res = useQuery({ queryKey: ['scan-lookup', text], enabled: text.length >= 2, queryFn: () => unwrap(api.GET('/pos/lookup', { params: { query: { q: text } } })) })

  const patch = async (body: Record<string, unknown>) => {
    setBusy(true)
    setErr(undefined)
    try {
      onDone(await call<ScanResult>('PATCH', `/inventory/receipt-scans/${scanId}/lines/${line.line_no}`, { body }))
    } catch (e) {
      setErr(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  const pick = (s: Sellable) => void patch({ product_id: s.product_id, unit_id: s.unit_id })
  const create = async () => {
    if (!name.trim() || !unit.trim()) return setErr('Nhập tên và đơn vị tính')
    setBusy(true)
    setErr(undefined)
    try {
      const sku = `SP${Date.now().toString().slice(-8)}`
      const p = (await call<{ id: number }>('POST', '/products', {
        body: { sku, name: name.trim(), base_unit_name: unit.trim(), track_expiry: true, is_web_visible: false, units: [{ name: unit.trim(), factor: 1, is_base: true, price: Number(price) || 0 }] },
      }))
      void qc.invalidateQueries({ queryKey: ['products'] })
      await patch({ product_id: p.id })
    } catch (e) {
      setErr(errMsg(e))
      setBusy(false)
    }
  }

  return (
    <div className="mt-2 flex flex-col gap-2">
      {!creating ? (
        <>
          <input
            aria-label={`Tìm sản phẩm cho dòng ${line.line_no}`}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Tìm sản phẩm có sẵn (tên hoặc mã vạch)"
            className="min-h-11 w-full rounded-[10px] border border-line bg-white px-3 text-base focus:border-brand-600 focus:outline-none"
          />
          {text.length >= 2 && (res.data?.items?.length ?? 0) > 0 && (
            <ul className="m-0 flex list-none flex-col gap-1 rounded-card border border-line bg-white p-1">
              {res.data!.items!.slice(0, 6).map((s) => (
                <li key={s.unit_id}>
                  <button type="button" disabled={busy} onClick={() => pick(s)} className="flex min-h-11 w-full items-center justify-between gap-2 rounded-lg px-3 text-left hover:bg-brand-50">
                    <span className="min-w-0 flex-1">{s.product_name}</span>
                    <Badge tone="brand">{s.unit_name}</Badge>
                  </button>
                </li>
              ))}
            </ul>
          )}
          {text.length >= 2 && res.isSuccess && (res.data?.items?.length ?? 0) === 0 && <p className="m-0 text-sm text-muted">Không thấy sản phẩm phù hợp.</p>}
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" disabled={busy} onClick={() => setCreating(true)}>+ Tạo sản phẩm mới từ dòng này</Button>
            <Button variant="ghost" disabled={busy} onClick={() => void patch({ skip: true })}>Bỏ qua dòng</Button>
          </div>
        </>
      ) : (
        <div className="flex flex-col gap-2 rounded-card border border-line-soft p-3">
          <TextField label="Tên sản phẩm" value={name} onChange={(e) => setName(e.target.value)} />
          <TextField label="Đơn vị tính" value={unit} onChange={(e) => setUnit(e.target.value)} placeholder="Lon, Hộp, Bịch..." />
          <TextField label="Giá bán tạm (đ)" inputMode="numeric" value={price} onChange={(e) => setPrice(e.target.value.replace(/\D/g, ''))} hint="Chưa hiện trên web. Chỉnh lại ở trang Sản phẩm." />
          <div className="flex gap-2">
            <Button loading={busy} onClick={() => void create()}>Tạo và thêm vào phiếu</Button>
            <Button variant="secondary" disabled={busy} onClick={() => setCreating(false)}>Quay lại</Button>
          </div>
        </div>
      )}
      {err && <p role="alert" className="m-0 text-sm text-red-700">{err}</p>}
    </div>
  )
}

/** Sau khi quét phiếu: liệt kê dòng đọc được, xử lý dòng chưa khớp, rồi mở phiếu nháp. */
export function ScanReview({ scan, onChange, onOpen }: { scan: ScanResult; onChange: (s: ScanResult) => void; onOpen: () => void }) {
  return (
    <section aria-label="Kết quả đọc phiếu" className="flex flex-col gap-3 rounded-card border border-line bg-white p-3">
      <p role="status" className="m-0 font-semibold">{summaryText(scan.lines)}</p>
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {scan.lines.map((l) => (
          <li key={l.line_no} className="rounded-card border border-line-soft p-3">
            <div className="flex flex-wrap items-center gap-2">
              <b className="min-w-0 flex-1">{l.raw_name}</b>
              {l.status === 'UNMATCHED' && <Badge tone="warning">Chưa khớp</Badge>}
              {(l.status === 'MATCHED' || l.status === 'CONFIRMED') && <Badge tone="success">Đã khớp</Badge>}
              {l.status === 'SKIPPED' && <Badge tone="neutral">Đã bỏ qua</Badge>}
            </div>
            <div className="text-sm text-muted">
              SL {l.qty ?? '—'}{l.unit_text ? ` ${l.unit_text}` : ''} · Đơn giá {l.unit_cost != null ? formatVND(l.unit_cost, true) : '—'}
              {l.product_name ? ` → ${l.product_name}` : ''}
            </div>
            {l.warnings.filter((w) => w in WARNING_TEXT).map((w) => <p key={w} role="note" className="m-0 mt-1 text-sm text-amber-800">{WARNING_TEXT[w]}</p>)}
            {l.status === 'UNMATCHED' && <Picker scanId={scan.id} line={l} onDone={onChange} />}
          </li>
        ))}
      </ul>
      <p className="m-0 text-sm text-muted">Dòng chưa khớp hoặc đã bỏ qua sẽ không có trong phiếu nháp. Số lượng, lô, HSD vẫn sửa được ở bước sau.</p>
      <div><Button onClick={onOpen} disabled={!scan.receipt_id}>Mở phiếu nháp</Button></div>
    </section>
  )
}
