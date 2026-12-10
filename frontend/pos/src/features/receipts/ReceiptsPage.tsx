import { useDeferredValue, useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { call } from '../admin/http'
import { formatVND } from '../../lib/format'
import { Badge, Card, CardHeader, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { Icon } from '../../components/Icon'
import { normalizeFieldErrors, type FieldErrors } from '../products/units'
import { createKeyHolder } from './idempotency'
import { ScanReceipt } from './ScanReceipt'
import {
  applySuggestion, lineBaseQty, lineTotal, newLine, receiptTotal, toReceiptInput, validateReceipt, type ReceiptLine,
} from './receiptLogic'

type Sellable = Schemas['SellableUnit']
interface Saved {
  id: number
  code: string
  sig: string
}
interface Done {
  code: string
  total: number
  added: { name: string; qty: number; unit: string }[]
}

/** GET /inventory/receipts/{id} (openapi 0.7.2, response chưa vào spec của nhánh này). */
interface DraftReceipt {
  id: number; code: string; supplier_id: number | null; note: string | null; status: 'DRAFT' | 'COMPLETED' | 'CANCELLED'
  items: { product_id: number; product_name: string; unit_id: number; qty: number; unit_cost: number; batch_code: string; expiry_date: string | null }[]
}

const digits = (v: string) => v.replace(/\D/g, '')

/** Phiếu nhập hàng (F-02): tạo DRAFT → Lưu nháp / Hoàn tất. Chỉ OWNER (route guard ở nav). */
export function ReceiptsPage() {
  const qc = useQueryClient()
  const [lines, setLines] = useState<ReceiptLine[]>([])
  const [supplierId, setSupplierId] = useState('')
  const [note, setNote] = useState('')
  const [paid, setPaid] = useState('')
  const [errors, setErrors] = useState<FieldErrors>({})
  const [message, setMessage] = useState<{ tone: 'ok' | 'error'; text: string } | null>(null)
  const [saved, setSaved] = useState<Saved | null>(null)
  const [done, setDone] = useState<Done | null>(null)
  const [search, setSearch] = useState('')
  const [lookupError, setLookupError] = useState<string>()
  const dq = useDeferredValue(search.trim())
  const createKey = useRef(createKeyHolder())
  const completeKey = useRef(createKeyHolder())

  const [params] = useSearchParams()
  const draftId = Number(params.get('draft')) || 0
  const loadedDraft = useRef(0)
  // Mở phiếu nháp sinh từ đơn đặt hàng NCC / ảnh phiếu: /receipts?draft=ID
  useEffect(() => {
    if (!draftId || loadedDraft.current === draftId) return
    loadedDraft.current = draftId
    void (async () => {
      try {
        const r = await call<DraftReceipt>('GET', `/inventory/receipts/${draftId}`)
        if (r.status !== 'DRAFT') return setMessage({ tone: 'error', text: `Phiếu ${r.code} đã ${r.status === 'COMPLETED' ? 'hoàn tất' : 'hủy'}, không sửa được.` })
        const ls: ReceiptLine[] = []
        for (const it of r.items) {
          const p = await qc.fetchQuery({ queryKey: ['product', it.product_id], staleTime: 30_000, queryFn: () => unwrap(api.GET('/products/{id}', { params: { path: { id: it.product_id } } })) })
          const units = (p.units ?? []).map((u) => ({ id: u.id!, name: u.name ?? '', factor: u.factor ?? 1 }))
          ls.push({
            ...newLine({ productId: p.id!, productName: p.name ?? it.product_name, trackExpiry: p.track_expiry ?? true, baseUnitName: p.base_unit_name ?? '', units }, it.unit_id),
            qty: String(it.qty), unitCost: String(it.unit_cost), batchCode: it.batch_code ?? '', expiry: it.expiry_date ?? '',
          })
        }
        setLines(ls)
        setSupplierId(r.supplier_id ? String(r.supplier_id) : '')
        setNote(r.note ?? '')
        setSaved({ id: r.id, code: r.code, sig: '' }) // sig rỗng: lưu lại sẽ tạo phiếu mới nên chỉ cho Hoàn tất khi không sửa
        setMessage({ tone: 'ok', text: `Đã mở phiếu nháp ${r.code}. Kiểm số lượng, lô, HSD rồi Hoàn tất.` })
      } catch (e) {
        setMessage({ tone: 'error', text: e instanceof Error ? e.message : 'Không mở được phiếu nháp' })
      }
    })()
  }, [draftId, qc])

  const suppliers = useQuery({ queryKey: ['suppliers'], queryFn: () => unwrap(api.GET('/suppliers')) })
  const results = useQuery({
    queryKey: ['lookup', dq],
    enabled: dq.length >= 2,
    queryFn: () => unwrap(api.GET('/pos/lookup', { params: { query: { q: dq } } })),
  })

  const addUnit = async (s: Sellable) => {
    if (!s.product_id || !s.unit_id) return
    setLookupError(undefined)
    try {
      const p = await qc.fetchQuery({
        queryKey: ['product', s.product_id],
        staleTime: 30_000,
        queryFn: () => unwrap(api.GET('/products/{id}', { params: { path: { id: s.product_id! } } })),
      })
      const units = (p.units ?? []).map((u) => ({ id: u.id!, name: u.name ?? '', factor: u.factor ?? 1 }))
      const nl = newLine(
        { productId: p.id!, productName: p.name ?? '', trackExpiry: p.track_expiry ?? true, baseUnitName: p.base_unit_name ?? '', units },
        s.unit_id!,
      )
      let added = false
      setLines((cur) => {
        const same = cur.find((l) => l.productId === p.id && l.unitId === s.unit_id && !l.batchCode && !l.expiry)
        if (same) return cur.map((l) => (l === same ? { ...l, qty: String((Number(l.qty) || 0) + 1) } : l))
        added = true
        return [...cur, nl]
      })
      setSearch('')
      setSaved(null)
      // O-07: gợi ý từ lần nhập trước (lỗi/404 thì bỏ qua, người dùng tự nhập)
      queueMicrotask(() => {
        if (!added) return
        void unwrap(api.GET('/inventory/receipt-suggestions', { params: { query: { product_id: p.id!, supplier_id: supplierId ? Number(supplierId) : undefined } } }))
          .then((sg) => setLines((cur) => cur.map((l) => (l.key === nl.key ? applySuggestion(l, sg) : l))))
          .catch(() => undefined)
      })
    } catch (e) {
      setLookupError(e instanceof Error ? e.message : 'Không thêm được sản phẩm')
    }
  }

  const scan = async () => {
    const code = search.trim()
    if (!code) return
    if (/^\d{6,}$/.test(code)) {
      try {
        const r = await unwrap(api.GET('/pos/lookup', { params: { query: { barcode: code } } }))
        const first = r.items?.[0]
        if (first) return void (await addUnit(first))
      } catch {
        /* rơi xuống thông báo bên dưới */
      }
      return setLookupError(`Không tìm thấy mã vạch ${code}`)
    }
    const first = results.data?.items?.[0]
    if (first) await addUnit(first)
    else setLookupError('Không có kết quả')
  }

  const patch = (key: string, p: Partial<ReceiptLine>) => {
    setLines((cur) => cur.map((l) => (l.key === key ? { ...l, ...p } : l)))
    setSaved(null)
  }

  const run = useMutation({
    mutationFn: async (mode: 'draft' | 'complete') => {
      const input = toReceiptInput(lines, { supplierId: supplierId ? Number(supplierId) : undefined, note, paid })
      const sig = JSON.stringify(input)
      let rec = saved
      if (!rec || rec.sig !== sig) {
        const created = (await unwrap(
          api.POST('/inventory/receipts', { body: input, headers: { 'Idempotency-Key': createKey.current.keyFor(input) } }),
        )) as unknown as { id: number; code: string }
        rec = { id: created.id, code: created.code, sig }
        setSaved(rec)
      }
      if (mode === 'complete') {
        await unwrap(
          api.POST('/inventory/receipts/{id}/complete', {
            params: { path: { id: rec.id } },
            headers: { 'Idempotency-Key': completeKey.current.keyFor({ id: rec.id }) },
          }),
        )
      }
      return { mode, rec, total: receiptTotal(lines), added: lines.map((l) => ({ name: l.productName, qty: lineBaseQty(l), unit: l.baseUnitName })) }
    },
    onSuccess: async ({ mode, rec, total, added }) => {
      if (mode === 'draft') return setMessage({ tone: 'ok', text: `Đã lưu nháp phiếu ${rec.code}` })
      createKey.current.reset()
      completeKey.current.reset()
      setDone({ code: rec.code, total, added })
      setMessage(null)
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['products'] }),
        qc.invalidateQueries({ queryKey: ['product'] }),
        qc.invalidateQueries({ queryKey: ['inventory'] }),
      ])
    },
    onError: (e) => {
      if (e instanceof ApiError && e.status === 422) {
        const fe = normalizeFieldErrors(e.fieldErrors)
        setErrors(fe)
        setMessage({ tone: 'error', text: Object.keys(fe).length ? 'Vui lòng sửa các dòng báo lỗi.' : e.message })
      } else setMessage({ tone: 'error', text: e instanceof Error ? e.message : 'Thao tác thất bại, bấm lại để thử lại' })
    },
  })

  const submit = (mode: 'draft' | 'complete') => {
    const fe = validateReceipt(lines, mode === 'complete')
    setErrors(fe)
    if (Object.keys(fe).length) return setMessage({ tone: 'error', text: 'Phiếu chưa hợp lệ, vui lòng kiểm tra các dòng báo lỗi.' })
    setMessage(null)
    run.mutate(mode)
  }

  const reset = () => {
    setLines([])
    setSupplierId('')
    setNote('')
    setPaid('')
    setErrors({})
    setSaved(null)
    setDone(null)
    setMessage(null)
  }

  if (done) {
    return (
      <>
        <PageHeader title="Nhập hàng" />
        <Card>
          <div role="status" className="flex flex-col gap-3">
            <h2 className="m-0 text-lg font-semibold text-emerald-800">Đã nhập kho phiếu {done.code}</h2>
            <p className="m-0">Tổng tiền: <b>{formatVND(done.total)}đ</b></p>
            <ul className="m-0 list-none p-0">
              {done.added.map((a, i) => (
                <li key={i} className="py-1">{a.name}: <b>+{a.qty} {a.unit}</b></li>
              ))}
            </ul>
            <div className="flex flex-wrap gap-2">
              <Button onClick={reset}>Nhập phiếu mới</Button>
              <Link to="/products" className="inline-flex min-h-11 items-center rounded-[10px] border border-line px-4 font-semibold text-ink-2 no-underline">
                Xem sản phẩm
              </Link>
            </div>
          </div>
        </Card>
      </>
    )
  }

  const total = receiptTotal(lines)
  return (
    <>
      <PageHeader title="Nhập hàng" subtitle={saved ? `Đã lưu nháp ${saved.code}` : 'Phiếu nhập mới'} />
      {message && (
        <div
          role={message.tone === 'error' ? 'alert' : 'status'}
          className={`mb-4 rounded-card border p-3 ${message.tone === 'error' ? 'border-red-200 bg-red-50 text-red-800' : 'border-emerald-200 bg-emerald-50 text-emerald-800'}`}
        >
          {message.text}
        </div>
      )}
      <div className="flex flex-col gap-4 md:gap-5">
        {!saved && lines.length === 0 && <ScanReceipt supplierId={Number(supplierId) || undefined} />}
        <Card>
          <CardHeader title="Thông tin phiếu" />
          <FormGrid cols={3}>
            <SelectField label="Nhà cung cấp" hint={suppliers.error ? 'Chưa tải được danh sách NCC — có thể lưu phiếu không chọn NCC' : undefined} value={supplierId} onChange={(e) => { setSupplierId(e.target.value); setSaved(null) }}>
              <option value="">— Không chọn —</option>
              {suppliers.data?.items?.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
            </SelectField>
            <TextField label="Đã thanh toán NCC" inputMode="numeric" value={paid} onChange={(e) => { setPaid(digits(e.target.value)); setSaved(null) }} hint={paid ? `${formatVND(Number(paid))}đ` : 'Bỏ trống nếu chưa trả'} />
            <TextField label="Ghi chú" value={note} onChange={(e) => { setNote(e.target.value); setSaved(null) }} />
          </FormGrid>
        </Card>

        <Card>
          <CardHeader title="Sản phẩm nhập" />
          <div className="relative">
            <label className="relative block">
              <span className="sr-only">Quét mã hoặc tìm sản phẩm</span>
              <Icon name="search" className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted" />
              <input
                type="search"
                value={search}
                onChange={(e) => { setSearch(e.target.value); setLookupError(undefined) }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault()
                    void scan()
                  }
                }}
                placeholder="Quét mã vạch hoặc gõ tên (mej 0) rồi Enter"
                className="min-h-11 w-full rounded-[10px] border border-line bg-white pr-3 pl-10 text-base focus:border-brand-600 focus:outline-none"
              />
            </label>
            {dq.length >= 2 && (results.data?.items?.length ?? 0) > 0 && (
              <ul aria-label="Kết quả tìm" className="m-0 mt-2 flex list-none flex-col gap-1 rounded-card border border-line bg-white p-1">
                {results.data!.items!.map((s) => (
                  <li key={s.unit_id}>
                    <button
                      type="button"
                      onClick={() => void addUnit(s)}
                      className="flex min-h-11 w-full items-center justify-between gap-2 rounded-lg px-3 text-left hover:bg-brand-50"
                    >
                      <span className="min-w-0 flex-1">{s.product_name}</span>
                      <Badge tone="brand">{s.unit_name}{s.factor && s.factor > 1 ? ` ×${s.factor}` : ''}</Badge>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
          {lookupError && <p role="alert" className="mt-2 mb-0 text-sm text-red-700">{lookupError}</p>}
          {errors.items && <p role="alert" className="mt-2 mb-0 text-sm text-red-700">{errors.items}</p>}

          {lines.length === 0 ? (
            <p className="mt-4 mb-0 text-center text-muted">Chưa có sản phẩm. Quét mã hoặc tìm để thêm dòng.</p>
          ) : (
            <ul className="m-0 mt-4 flex list-none flex-col gap-3 p-0">
              {lines.map((l, i) => (
                <li
                  key={l.key}
                  role="group"
                  aria-label={`Dòng ${i + 1}: ${l.productName}`}
                  className="grid grid-cols-2 gap-3 rounded-card border border-line-soft p-3 md:grid-cols-3 xl:grid-cols-6"
                >
                  <div className="col-span-full flex items-start gap-2">
                    <div className="min-w-0 flex-1">
                      <b>{l.productName}</b>
                      {l.trackExpiry && <span className="ml-2"><Badge tone="warning">Theo dõi HSD</Badge></span>}
                    </div>
                    <Button
                      variant="ghost"
                      className="text-red-700"
                      aria-label={`Xóa dòng ${l.productName}`}
                      onClick={() => { setLines((c) => c.filter((x) => x.key !== l.key)); setSaved(null) }}
                    >
                      Xóa
                    </Button>
                  </div>
                  <SelectField label="Đơn vị" value={l.unitId} onChange={(e) => patch(l.key, { unitId: Number(e.target.value) })}>
                    {l.units.map((u) => <option key={u.id} value={u.id}>{u.name}{u.factor > 1 ? ` (×${u.factor})` : ''}</option>)}
                  </SelectField>
                  <TextField label="Số lượng" inputMode="numeric" value={l.qty} onChange={(e) => patch(l.key, { qty: digits(e.target.value) })} error={errors[`items.${i}.qty`]} />
                  <TextField
                    label="Giá nhập"
                    inputMode="numeric"
                    value={l.unitCost}
                    onChange={(e) => patch(l.key, { unitCost: digits(e.target.value) })}
                    error={errors[`items.${i}.unit_cost`]}
                    hint={l.unitCost ? `${formatVND(Number(l.unitCost))}đ / ${l.units.find((u) => u.id === l.unitId)?.name}` : undefined}
                  />
                  <TextField label="Số lô" value={l.batchCode} onChange={(e) => patch(l.key, { batchCode: e.target.value })} error={errors[`items.${i}.batch_code`]} autoComplete="off" />
                  <TextField
                    label="Hạn dùng (HSD)"
                    type="date"
                    required={l.trackExpiry}
                    value={l.expiry}
                    onChange={(e) => patch(l.key, { expiry: e.target.value })}
                    error={errors[`items.${i}.expiry_date`]}
                  />
                  <div className="flex flex-col justify-end gap-1 pb-1 text-sm">
                    <span className="text-muted">Thành tiền: <b className="text-ink">{formatVND(lineTotal(l))}đ</b></span>
                    <span className="text-muted">Nhập kho: <b className="text-ink">+{lineBaseQty(l)} {l.baseUnitName}</b></span>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>

        <Card className="flex flex-wrap items-center gap-3">
          <p data-testid="receipt-total" className="m-0 min-w-0 flex-1 text-lg">
            Tổng tiền: <b>{formatVND(total)}đ</b>
          </p>
          <div className="flex w-full gap-2 sm:w-auto [&>*]:flex-1">
            <Button variant="secondary" loading={run.isPending && run.variables === 'draft'} disabled={run.isPending} onClick={() => submit('draft')}>
              Lưu nháp
            </Button>
            <Button loading={run.isPending && run.variables === 'complete'} disabled={run.isPending} onClick={() => submit('complete')}>
              Hoàn tất
            </Button>
          </div>
        </Card>
      </div>
    </>
  )
}
