import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { newIdempotencyKey, unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { formatDate } from '../../lib/format'
import { Badge, Card, ErrorState, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { TextField } from '../../components/Field'
import { BarcodeScanner } from '../../components/scanner/BarcodeScanner'
import { STATUS_LABEL, STATUS_TONE, sendScan, stKeys, useStocktake, useVariance } from './api'
import {
  deviceId, dequeue, enqueue, flushQueue, loadQueue, overlayPending, pendingOf, planUndo, summarize, type Line, type PendingScan,
} from './logic'

type Sellable = Schemas['SellableUnit']
type Product = Schemas['Product']

const linkBtn =
  'inline-flex min-h-11 items-center justify-center rounded-[10px] border border-line bg-white px-4 text-[15px] font-semibold text-ink-2 hover:bg-brand-50'

export function StocktakeScanPage() {
  const id = Number(useParams().id)
  const qc = useQueryClient()
  const st = useStocktake(id)
  const variance = useVariance(id)
  const [pending, setPending] = useState<PendingScan[]>(() => pendingOf(id))
  const [product, setProduct] = useState<Product | null>(null)
  const [pickedUnit, setPickedUnit] = useState<number | null>(null)
  const [choices, setChoices] = useState<Sellable[]>([])
  const [text, setText] = useState('')
  const [looking, setLooking] = useState(false)
  const [cam, setCam] = useState(false)
  const [msg, setMsg] = useState<{ tone: 'error' | 'info'; text: string } | null>(null)
  const [last, setLast] = useState<PendingScan | null>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const [autoPlus, setAutoPlus] = useState(true)
  const panelApi = useRef<PanelApi | null>(null)

  const refreshPending = useCallback(() => setPending(pendingOf(id)), [id])

  const flush = useCallback(async () => {
    const r = await flushQueue(id, sendScan)
    refreshPending()
    if (r.sent > 0) {
      void qc.invalidateQueries({ queryKey: stKeys.variance(id) })
      void qc.invalidateQueries({ queryKey: stKeys.one(id) })
    }
    if (r.rejected.length) setMsg({ tone: 'error', text: `${r.rejected.length} lượt đếm bị từ chối: ${r.rejected[0].message}` })
  }, [id, qc, refreshPending])

  // Gửi lại khi có mạng / định kỳ khi còn hàng đợi.
  useEffect(() => {
    const on = () => void flush()
    const t = window.setTimeout(on, 0) // gửi nốt hàng đợi còn sót từ lần trước
    window.addEventListener('online', on)
    return () => {
      window.clearTimeout(t)
      window.removeEventListener('online', on)
    }
  }, [flush])
  useEffect(() => {
    if (pending.length === 0) return
    const t = window.setInterval(() => void flush(), 8000)
    return () => window.clearInterval(t)
  }, [pending.length, flush])

  const lines: Line[] = useMemo(() => overlayPending(variance.data?.items ?? [], pending), [variance.data, pending])
  const prog = summarize(lines)

  async function lookup(raw: string, fromCam = false) {
    const code = raw.trim()
    if (!code) return
    setMsg(null)
    setLooking(true)
    setChoices([])
    try {
      const isBarcode = /^\d{6,}$/.test(code)
      const res = await unwrap(api.GET('/pos/lookup', { params: { query: isBarcode ? { barcode: code } : { q: code } } }))
      const items = res.items ?? []
      if (items.length === 0) setMsg({ tone: 'error', text: `Không tìm thấy “${code}”` })
      else if (items.length === 1) {
        // Camera liên tục: cùng SP đã chọn lô → cộng +1 ngay, không đổi panel.
        if (fromCam && autoPlus && product && items[0].product_id === product.id && panelApi.current?.quickAdd(items[0].unit_id!)) return
        await choose(items[0])
      }
      else setChoices(items)
    } catch (e) {
      const status = (e as { status?: number }).status
      setMsg({ tone: 'error', text: status === 404 ? `Không tìm thấy “${code}”` : e instanceof Error ? e.message : 'Lỗi tra cứu' })
    } finally {
      setLooking(false)
      setText('')
    }
  }

  async function choose(s: Sellable) {
    setChoices([])
    const p = await unwrap(api.GET('/products/{id}', { params: { path: { id: s.product_id! } } }))
    setProduct(p)
    setPickedUnit(s.unit_id ?? null)
  }

  async function addScan(p: Omit<PendingScan, 'client_scan_id' | 'stocktake_id' | 'device_id' | 'queued_at'>) {
    const scan: PendingScan = { ...p, client_scan_id: newIdempotencyKey(), stocktake_id: id, device_id: deviceId(), queued_at: Date.now() }
    enqueue(scan)
    setLast(scan)
    setMsg(null)
    refreshPending()
    await flush()
  }

  async function undo() {
    if (!last) return
    const plan = planUndo(last, loadQueue(), newIdempotencyKey())
    if (plan.kind === 'cancel') dequeue(plan.id)
    else enqueue(plan.scan)
    setLast(null)
    refreshPending()
    await flush()
  }

  if (!Number.isFinite(id)) return <ErrorState error={new Error('Mã phiên không hợp lệ')} />
  if (st.isLoading || variance.isLoading) return <Spinner />
  if (st.error || !st.data) return <ErrorState error={st.error ?? new Error('Không tìm thấy phiên')} onRetry={() => void st.refetch()} />
  const counting = st.data.status === 'COUNTING'
  const pct = prog.lines ? Math.round((prog.counted / prog.lines) * 100) : 0

  return (
    <div className="mx-auto flex max-w-2xl flex-col gap-3">
      <header className="flex flex-wrap items-center gap-2">
        <Link to="/stocktakes" className={linkBtn} aria-label="Về danh sách phiên">←</Link>
        <div className="min-w-0 flex-1">
          <h1 className="m-0 truncate text-lg font-bold">{st.data.name}</h1>
          <p className="m-0 text-sm text-muted">{st.data.code}</p>
        </div>
        <Badge tone={STATUS_TONE[st.data.status!]}>{STATUS_LABEL[st.data.status!]}</Badge>
      </header>

      <Card className="!p-3">
        <div className="flex items-center gap-2">
          <span className="flex-1 text-base font-semibold" aria-live="polite">Đã đếm {prog.counted}/{prog.lines} lô</span>
          {pending.length > 0 && <Badge tone="warning">Chờ gửi {pending.length} lượt</Badge>}
          <Link to={`/stocktakes/${id}/variance`} className={linkBtn}>Xem lệch →</Link>
        </div>
        <div className="mt-2 h-2 overflow-hidden rounded-full bg-line-soft" role="progressbar" aria-label="Tiến độ đếm" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}>
          <div className="h-full bg-brand-600" style={{ width: `${pct}%` }} />
        </div>
      </Card>

      {!counting && (
        <p role="status" className="m-0 rounded-card border border-amber-300 bg-amber-100 p-3 text-amber-800">
          Phiên đã khóa đếm ({STATUS_LABEL[st.data.status!]}). Xem bảng lệch để đối chiếu.
        </p>
      )}

      {counting && cam && (
        <div className="sticky top-0 z-10 flex flex-col gap-1 bg-surface pb-1">
          <BarcodeScanner
            compact
            onClose={() => setCam(false)}
            onDetect={(code) => void lookup(code, true)}
          />
          <label className="flex min-h-11 items-center gap-2 text-[15px] font-medium">
            <input type="checkbox" checked={autoPlus} onChange={(e) => setAutoPlus(e.target.checked)} className="size-5 accent-brand-700" />
            Cộng +1 mỗi lần quét (SP đã chọn lô)
          </label>
        </div>
      )}

      {counting && (
        <Card className="!p-3">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              void lookup(text)
            }}
            className="flex flex-col gap-2"
          >
            <TextField
              ref={inputRef}
              label="Mã vạch hoặc tên sản phẩm"
              hint="Máy quét Bluetooth: quét thẳng vào ô này (tự Enter)"
              value={text}
              onChange={(e) => setText(e.target.value)}
              autoComplete="off"
              enterKeyHint="search"
              autoFocus
            />
            <div className="flex gap-2">
              <Button type="submit" loading={looking} className="flex-1">Tìm</Button>
              {!cam && <Button variant="secondary" onClick={() => setCam(true)} className="flex-1">Quét camera</Button>}
            </div>
          </form>
          {msg && <p role="alert" className={`mt-2 mb-0 ${msg.tone === 'error' ? 'text-red-800' : 'text-ink-2'}`}>{msg.text}</p>}
          {choices.length > 0 && (
            <ul aria-label="Chọn sản phẩm" className="m-0 mt-2 flex list-none flex-col gap-2 p-0">
              {choices.map((c) => (
                <li key={c.unit_id}>
                  <button type="button" onClick={() => void choose(c)} className="min-h-11 w-full rounded-[10px] border border-line bg-white px-3 py-2 text-left">
                    <b>{c.product_name}</b> <span className="text-muted">· {c.unit_name}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Card>
      )}

      {counting && product && (
        <CountPanel
          key={`${product.id}-${pickedUnit}`}
          product={product}
          initialUnit={pickedUnit}
          lines={lines}
          apiRef={panelApi}
          onAdd={addScan}
          onDone={() => {
            setProduct(null)
            setTimeout(() => inputRef.current?.focus(), 0)
          }}
        />
      )}

      {last && counting && (
        <div role="status" className="sticky bottom-2 flex items-center gap-2 rounded-card border border-line bg-white p-2 pl-3 shadow-md">
          <span className="min-w-0 flex-1 truncate text-[15px]">
            Vừa quét: {last.product_name} <b>{last.qty > 0 ? '+' : ''}{last.qty} {last.unit_name}</b>
          </span>
          <Button variant="secondary" onClick={() => void undo()}>Hoàn tác</Button>
        </div>
      )}
    </div>
  )
}

interface PanelApi {
  quickAdd(unitId: number): boolean
}

function CountPanel({
  product, initialUnit, lines, onAdd, onDone, apiRef,
}: {
  product: Product
  initialUnit: number | null
  lines: Line[]
  onAdd: (p: Omit<PendingScan, 'client_scan_id' | 'stocktake_id' | 'device_id' | 'queued_at'>) => Promise<void>
  onDone: () => void
  apiRef: React.MutableRefObject<PanelApi | null>
}) {
  const units = product.units ?? []
  const [unitId, setUnitId] = useState<number>(initialUnit ?? units[0]?.id ?? 0)
  const unit = units.find((u) => u.id === unitId) ?? units[0]
  const mine = lines.filter((l) => l.product_id === product.id)
  const key = (l: Line) => (l.batch_id != null ? `b:${l.batch_id}` : `n:${l.batch_code}|${l.expiry_date ?? ''}`)
  const [sel, setSel] = useState<string>(mine.length === 1 ? key(mine[0]) : mine.length === 0 ? 'new' : '')
  const [code, setCode] = useState('')
  const [exp, setExp] = useState('')
  const [qty, setQty] = useState(1)
  const [busy, setBusy] = useState(false)

  const chosen = mine.find((l) => key(l) === sel)
  const isNew = sel === 'new'
  const needExpiry = product.track_expiry !== false
  const validNew = isNew && code.trim() !== '' && (!needExpiry || exp !== '')
  const canAdd = !!unit && qty !== 0 && (chosen != null || validNew)
  const target = isNew ? code.trim() || '…' : chosen?.batch_code ?? '…'
  const base = product.base_unit_name ?? ''

  // Cho màn quét camera liên tục gọi: cộng +1 theo đơn vị vừa quét nếu đã chọn được lô.
  useEffect(() => {
    apiRef.current = {
      quickAdd(uid) {
        const u = units.find((x) => x.id === uid)
        if (!u || !(chosen != null || validNew)) return false
        void onAdd({
          product_id: product.id!, product_name: product.name ?? '', unit_id: u.id!, unit_name: u.name ?? '', factor: u.factor ?? 1,
          batch_id: chosen ? (chosen.batch_id ?? null) : null, batch_code: chosen ? (chosen.batch_code ?? '') : code.trim(),
          expiry_date: chosen ? (chosen.expiry_date ?? null) : exp || null, qty: 1, barcode: u.barcodes?.[0],
        })
        return true
      },
    }
    return () => {
      apiRef.current = null
    }
  })

  async function add() {
    if (!unit || !canAdd) return
    setBusy(true)
    await onAdd({
      product_id: product.id!, product_name: product.name ?? '', unit_id: unit.id!, unit_name: unit.name ?? '', factor: unit.factor ?? 1,
      batch_id: chosen ? (chosen.batch_id ?? null) : null,
      batch_code: chosen ? (chosen.batch_code ?? '') : code.trim(),
      expiry_date: chosen ? (chosen.expiry_date ?? null) : exp || null,
      qty, barcode: unit.barcodes?.[0],
    })
    setQty(1)
    setBusy(false)
  }

  return (
    <Card className="!p-3" aria-label="Đếm sản phẩm">
      <h2 className="m-0 text-base font-bold">{product.name}</h2>
      <p className="m-0 mb-3 text-sm text-muted">{product.sku} · đơn vị gốc {base}</p>

      <p className="m-0 mb-1 text-sm font-medium text-ink-2">Chọn lô đang cầm trên tay</p>
      <div role="radiogroup" aria-label="Lô" className="flex flex-col gap-2">
        {mine.map((l) => (
          <Opt key={key(l)} checked={sel === key(l)} onSelect={() => setSel(key(l))}>
            <span className="flex-1">
              <b>{l.batch_code}</b> · HSD {formatDate(l.expiry_date)}
              {l.batch_id == null && <span className="text-muted"> (lô mới)</span>}
            </span>
            <span className={l.counted_qty != null ? 'font-semibold text-emerald-800' : 'text-muted'}>
              {l.counted_qty != null ? `đã đếm ${l.counted_qty}` : 'chưa đếm'}
            </span>
          </Opt>
        ))}
        <Opt checked={isNew} onSelect={() => setSel('new')}>
          <span className="flex-1">+ Lô khác (nhập số lô, HSD)</span>
        </Opt>
      </div>
      {isNew && (
        <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2">
          <TextField label="Số lô" value={code} onChange={(e) => setCode(e.target.value)} autoComplete="off" />
          <TextField label={needExpiry ? 'HSD' : 'HSD (nếu có)'} type="date" value={exp} onChange={(e) => setExp(e.target.value)} />
        </div>
      )}

      {units.length > 1 && (
        <div role="radiogroup" aria-label="Đơn vị đếm" className="mt-3 flex flex-wrap gap-2">
          {units.map((u) => (
            <button
              key={u.id}
              type="button"
              role="radio"
              aria-checked={u.id === unit?.id}
              onClick={() => setUnitId(u.id!)}
              className={`min-h-11 rounded-[10px] border px-4 text-[15px] font-semibold ${u.id === unit?.id ? 'border-brand-600 bg-brand-50 text-brand-800' : 'border-line bg-white text-ink-2'}`}
            >
              {u.name}{(u.factor ?? 1) > 1 ? ` ×${u.factor}` : ''}
            </button>
          ))}
        </div>
      )}

      <div className="mt-3 flex items-center gap-2">
        <button type="button" aria-label="Giảm số lượng" onClick={() => setQty((q) => q - 1)} className="size-12 rounded-[10px] border border-line bg-white text-2xl font-bold">−</button>
        <input
          aria-label="Số lượng"
          inputMode="numeric"
          value={qty}
          onChange={(e) => {
            const n = parseInt(e.target.value.replace(/[^\d-]/g, ''), 10)
            setQty(Number.isFinite(n) ? n : 0)
          }}
          className="h-12 min-w-0 flex-1 rounded-[10px] border border-line bg-white text-center text-2xl font-bold"
        />
        <button type="button" aria-label="Tăng số lượng" onClick={() => setQty((q) => q + 1)} className="size-12 rounded-[10px] border border-line bg-white text-2xl font-bold">+</button>
      </div>
      <Button size="lg" block className="mt-3" disabled={!canAdd} loading={busy} onClick={() => void add()}>
        Cộng {qty} {unit?.name} vào lô {target}
      </Button>
      <Button variant="ghost" block className="mt-1" onClick={onDone}>Xong, quét mã khác</Button>
    </Card>
  )
}

function Opt({ checked, onSelect, children }: { checked: boolean; onSelect: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={checked}
      onClick={onSelect}
      className={`flex min-h-12 w-full items-center gap-2 rounded-[10px] border px-3 py-2 text-left text-[15px] ${checked ? 'border-brand-600 bg-brand-50' : 'border-line bg-white'}`}
    >
      {children}
    </button>
  )
}
