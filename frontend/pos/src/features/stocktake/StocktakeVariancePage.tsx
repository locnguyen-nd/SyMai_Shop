import { errMsg } from '../admin/http'
import { useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { newIdempotencyKey, unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatDate, formatDateTime, formatVND } from '../../lib/format'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { Badge, Card, ErrorState, Spinner } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { STATUS_LABEL, STATUS_TONE, sendScan, stKeys, useStocktake, useVariance } from './api'
import { filterLines, flushQueue, fmtDelta, overlayPending, pendingOf, summarize, type Line, type VarFilter } from './logic'
import { useConfirm } from '../../components/Confirm'

const linkBtn =
  'inline-flex min-h-11 items-center justify-center rounded-[10px] border border-line bg-white px-4 text-[15px] font-semibold text-ink-2 hover:bg-brand-50'

export function StocktakeVariancePage() {
  const confirm = useConfirm()
  const id = Number(useParams().id)
  const user = useAuth((s) => s.user)
  const qc = useQueryClient()
  const st = useStocktake(id)
  const variance = useVariance(id)
  const [filter, setFilter] = useState<VarFilter>('diff')
  const [rule, setRule] = useState<'KEEP' | 'ZERO'>('KEEP')
  const applyKey = useRef(newIdempotencyKey()) // tái dùng khi bấm lại sau timeout
  const showCost = can(user, 'viewCost')

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: stKeys.one(id) })
    void qc.invalidateQueries({ queryKey: stKeys.variance(id) })
    void qc.invalidateQueries({ queryKey: stKeys.list })
  }
  const submit = useMutation({
    mutationFn: async () => {
      const r = await flushQueue(id, sendScan)
      if (r.remaining > 0) throw new Error(`Còn ${r.remaining} lượt đếm chưa gửi được (mất mạng?). Kết nối lại rồi gửi duyệt.`)
      return unwrap(api.POST('/inventory/stocktakes/{id}/submit', { params: { path: { id } } }))
    },
    onSuccess: invalidate,
  })
  const apply = useMutation({
    mutationFn: () =>
      unwrap(api.POST('/inventory/stocktakes/{id}/apply', {
        params: { path: { id }, header: { 'Idempotency-Key': applyKey.current } },
        body: { uncounted_rule: rule },
      })),
    onSuccess: () => {
      applyKey.current = newIdempotencyKey()
      invalidate()
      void qc.invalidateQueries({ queryKey: ['products'] })
    },
  })

  const cancel = useMutation({
    mutationFn: () => unwrap(api.POST('/inventory/stocktakes/{id}/cancel', { params: { path: { id } } })),
    onSuccess: invalidate,
  })
  const askCancel = () => {
    void confirm({ title: 'Hủy phiên kiểm kho này?', message: 'Số đã đếm bị bỏ, tồn kho không đổi.', confirmLabel: 'Hủy phiên', cancelLabel: 'Giữ lại', tone: 'danger' }).then((ok) => { if (ok) cancel.mutate() })
  }

  if (!Number.isFinite(id)) return <ErrorState error={new Error('Mã phiên không hợp lệ')} />
  if (st.isLoading || variance.isLoading) return <Spinner />
  if (st.error || !st.data) return <ErrorState error={st.error ?? new Error('Không tìm thấy phiên')} onRetry={() => void st.refetch()} />

  const status = st.data.status!
  // Khi đang đếm, chồng các lượt chưa gửi để bảng lệch khớp màn quét.
  const all = status === 'COUNTING' ? overlayPending(variance.data?.items ?? [], pendingOf(id)) : (variance.data?.items ?? [])
  const sum = summarize(all)
  const rows = filterLines(all, filter)
  const sv = variance.data?.summary

  const cols: Column<Line>[] = [
    { key: 'name', header: 'Sản phẩm', cell: (l) => l.product_name, card: 'title' },
    {
      key: 'batch', header: 'Lô / HSD', card: 'subtitle',
      cell: (l) => <>Lô {l.batch_code} · HSD {formatDate(l.expiry_date)}{l.batch_id == null && ' · lô mới (chưa có trong hệ thống)'}</>,
    },
    { key: 'snap', header: 'Snapshot', align: 'right', cell: (l) => l.qty_snapshot },
    { key: 'moved', header: 'Bán/nhập sau snapshot', align: 'right', cell: (l) => fmtDelta(l.moved_since) },
    { key: 'exp', header: 'Dự kiến', align: 'right', cell: (l) => l.expected_qty },
    { key: 'cnt', header: 'Đếm được', align: 'right', cell: (l) => l.counted_qty ?? 'Chưa đếm' },
    {
      key: 'var', header: 'Chênh lệch', align: 'right', card: 'aside',
      cell: (l) =>
        l.counted_qty == null ? <Badge>Chưa đếm</Badge> : (
          <Badge tone={(l.variance ?? 0) === 0 ? 'success' : (l.variance ?? 0) < 0 ? 'danger' : 'warning'}>{fmtDelta(l.variance)}</Badge>
        ),
    },
    ...(showCost
      ? [{ key: 'val', header: 'Giá trị lệch (đ)', align: 'right' as const, cell: (l: Line) => (l.variance_value == null ? '—' : formatVND(l.variance_value)) }]
      : []),
  ]

  const err = (submit.error ?? apply.error ?? cancel.error) as Error | null
  const chips: { f: VarFilter; label: string; n: number }[] = [
    { f: 'diff', label: 'Chỉ lệch', n: sum.short + sum.over },
    { f: 'uncounted', label: 'Chưa đếm', n: sum.uncounted },
    { f: 'all', label: 'Tất cả', n: sum.lines },
  ]

  return (
    <div className="flex flex-col gap-3">
      <header className="flex flex-wrap items-center gap-2">
        <Link to="/stocktakes" className={linkBtn} aria-label="Về danh sách phiên">←</Link>
        <div className="min-w-0 flex-1">
          <h1 className="m-0 truncate text-xl font-bold">Lệch kiểm kê · {st.data.code}</h1>
          <p className="m-0 text-sm text-muted">{st.data.name} · snapshot {formatDateTime(st.data.snapshot_at)} · vẫn bán trong lúc đếm</p>
        </div>
        <Badge tone={STATUS_TONE[status]}>{STATUS_LABEL[status]}</Badge>
      </header>

      <Card className="!p-3">
        <dl className="m-0 grid grid-cols-2 gap-3 md:grid-cols-4">
          <Stat label="Đã đếm" value={`${sum.counted}/${sum.lines} lô`} />
          <Stat label={`Thiếu ${sum.short} lô`} value={showCost ? `${formatVND(sv?.short_value ?? 0)}đ` : '—'} tone="text-red-800" />
          <Stat label={`Thừa ${sum.over} lô`} value={showCost ? `${formatVND(sv?.over_value ?? 0)}đ` : '—'} tone="text-amber-800" />
          <Stat label="Chưa đếm" value={`${sum.uncounted} lô`} />
        </dl>
      </Card>

      <div role="group" aria-label="Lọc bảng lệch" className="flex flex-wrap gap-2">
        {chips.map((c) => (
          <button
            key={c.f}
            type="button"
            aria-pressed={filter === c.f}
            onClick={() => setFilter(c.f)}
            className={`min-h-11 rounded-full border px-4 text-[15px] font-semibold ${filter === c.f ? 'border-brand-600 bg-brand-50 text-brand-800' : 'border-line bg-white text-ink-2'}`}
          >
            {c.label} ({c.n})
          </button>
        ))}
      </div>

      <Card>
        <DataTable
          label="Bảng lệch theo lô"
          rows={rows}
          columns={cols}
          rowKey={(l) => `${l.product_id}-${l.batch_id ?? `n${l.batch_code}${l.expiry_date}`}`}
          empty={filter === 'diff' ? 'Chưa có lô nào lệch' : 'Không có dòng nào'}
        />
      </Card>

      {err && <p role="alert" className="m-0 text-red-800">{errMsg(err)}</p>}

      <Card className="!p-3">
        {status === 'COUNTING' && (
          <div className="flex flex-wrap items-center gap-2">
            <p className="m-0 flex-1 text-[15px]">Gửi duyệt sẽ khóa đếm; {sum.uncounted} lô chưa đếm sẽ do người duyệt quyết định.</p>
            <Link to={`/stocktakes/${id}`} className={linkBtn}>Đếm tiếp</Link>
            <Button loading={submit.isPending} onClick={() => submit.mutate()}>Gửi duyệt</Button>
            {can(user, 'stocktakeApply') && <Button variant="danger" loading={cancel.isPending} onClick={askCancel}>Hủy phiên</Button>}
          </div>
        )}
        {status === 'REVIEW' && can(user, 'stocktakeApply') && (
          <div className="flex flex-col gap-3">
            <fieldset className="m-0 border-0 p-0">
              <legend className="mb-1 text-sm font-medium text-ink-2">Lô chưa đếm ({sum.uncounted})</legend>
              <div role="radiogroup" className="flex flex-wrap gap-2">
                <Radio checked={rule === 'KEEP'} onSelect={() => setRule('KEEP')}>Giữ nguyên tồn</Radio>
                <Radio checked={rule === 'ZERO'} onSelect={() => setRule('ZERO')}>Đặt tồn về 0</Radio>
              </div>
            </fieldset>
            <div className="flex flex-wrap gap-2">
              <Button loading={apply.isPending} onClick={() => apply.mutate()}>Duyệt & cập nhật tồn</Button>
              <Button variant="danger" loading={cancel.isPending} onClick={askCancel}>Hủy phiên</Button>
            </div>
          </div>
        )}
        {status === 'REVIEW' && !can(user, 'stocktakeApply') && (
          <p className="m-0 text-[15px]">Đã gửi duyệt. Chờ chủ shop duyệt để cập nhật tồn.</p>
        )}
        {status === 'APPLIED' && <p role="status" className="m-0 text-[15px] text-emerald-800">Đã cập nhật tồn kho theo kết quả kiểm.</p>}
        {status === 'CANCELLED' && <p className="m-0 text-[15px]">Phiên đã hủy.</p>}
      </Card>
    </div>
  )
}

function Stat({ label, value, tone }: { label: string; value: string; tone?: string }) {
  return (
    <div>
      <dt className="text-sm text-muted">{label}</dt>
      <dd className={`m-0 text-lg font-bold ${tone ?? ''}`}>{value}</dd>
    </div>
  )
}

function Radio({ checked, onSelect, children }: { checked: boolean; onSelect: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={checked}
      onClick={onSelect}
      className={`min-h-11 rounded-[10px] border px-4 text-[15px] font-semibold ${checked ? 'border-brand-600 bg-brand-50 text-brand-800' : 'border-line bg-white text-ink-2'}`}
    >
      {children}
    </button>
  )
}
