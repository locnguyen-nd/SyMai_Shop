import { useEffect, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Badge, Card, CardHeader, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { formatVND } from '../../lib/format'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import { diff, mismatches, type ReconcileRow } from './reconcile'

interface Preview { filename: string; rows: Record<'products' | 'customers' | 'suppliers' | 'batches', number>; errors: { sheet: string; row: number; field: string; message: string }[] }
interface RunResult { dry_run: boolean; steps: string[]; reconcile: ReconcileRow[] }
type PreviewErr = Preview['errors'][number]

const errCols: Column<PreviewErr>[] = [
  { key: 's', header: 'Sheet', card: 'subtitle', cell: (e) => e.sheet },
  { key: 'r', header: 'Dòng', align: 'right', card: 'aside', cell: (e) => e.row },
  { key: 'f', header: 'Cột', cell: (e) => e.field },
  { key: 'm', header: 'Lỗi', card: 'title', cell: (e) => e.message },
]
const recCols: Column<ReconcileRow>[] = [
  { key: 'm', header: 'Chỉ tiêu', card: 'title', cell: (r) => r.metric },
  { key: 's', header: 'KiotViet', align: 'right', cell: (r) => formatVND(r.source) },
  { key: 'i', header: 'Đã nhập', align: 'right', cell: (r) => formatVND(r.imported) },
  { key: 'd', header: 'Chênh', align: 'right', card: 'aside', cell: (r) => (diff(r) === 0 ? <Badge tone="success">Khớp</Badge> : <Badge tone="danger">{diff(r) > 0 ? '+' : ''}{formatVND(diff(r))}</Badge>) },
]

/** Chạy tiến trình mock: bật từng bước theo thời gian để thấy thanh tiến độ. */
function useProgress(steps: string[] | undefined, running: boolean) {
  const [n, setN] = useState(0)
  useEffect(() => {
    if (!steps || !running) return
    const t = setInterval(() => setN((c) => (c < steps.length ? c + 1 : c)), 350)
    return () => clearInterval(t)
  }, [steps, running])
  return n
}

/** /migrate (OWNER): upload → preview lỗi → dry-run → import → đối soát. */
export function MigratePage() {
  const [file, setFile] = useState<File | null>(null)
  const [ack, setAck] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [result, setResult] = useState<RunResult | null>(null)
  const [done, setDone] = useState(0)
  const preview = useMutation({ mutationFn: (f: File) => call<Preview>('POST', '/migrate/kiotviet/preview', { body: { filename: f.name, size: f.size } }), onSuccess: () => { setResult(null); setAck(false) } })
  const run = useMutation({ mutationFn: (dry: boolean) => call<RunResult>('POST', '/migrate/kiotviet/run', { body: { dry_run: dry, filename: file?.name } }), onSuccess: (r) => { setResult(r); setDone(0) } })
  const shown = useProgress(result?.steps, !!result && done < (result?.steps.length ?? 0))
  const p = preview.data
  const finished = !!result && shown >= result.steps.length
  const hasErrors = (p?.errors.length ?? 0) > 0
  const dryOk = finished && result?.dry_run
  return (
    <div>
      <PageHeader title="Migrate KiotViet" subtitle="Chỉ chủ shop. Luôn chạy thử (dry-run) trước khi nhập thật." />
      <div className="flex flex-col gap-4">
        <Card>
          <CardHeader title="1. Tải tệp xuất từ KiotViet" />
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
            <input type="file" accept=".xlsx,.xls,.csv" aria-label="Tệp KiotViet" className="min-h-11 text-sm file:mr-3 file:min-h-11 file:rounded-[10px] file:border file:border-line file:bg-white file:px-4"
              onChange={(e) => { setFile(e.target.files?.[0] ?? null); preview.reset(); setResult(null) }} />
            <Button onClick={() => file && preview.mutate(file)} disabled={!file} loading={preview.isPending}>Kiểm tra tệp</Button>
          </div>
          {preview.error && <div className="mt-3"><Notice tone="error">{errMsg(preview.error)}</Notice></div>}
        </Card>

        {p && (
          <Card>
            <CardHeader title="2. Kết quả kiểm tra" />
            <div className="mb-3 grid grid-cols-2 gap-3 md:grid-cols-4" data-testid="preview-counts">
              {([['Sản phẩm', p.rows.products], ['Khách hàng', p.rows.customers], ['Nhà cung cấp', p.rows.suppliers], ['Lô hàng', p.rows.batches]] as const).map(([l, v]) => (
                <div key={l} className="rounded-card border border-line p-3"><p className="m-0 text-sm text-muted">{l}</p><p className="m-0 text-xl font-bold">{formatVND(v)}</p></div>
              ))}
            </div>
            {hasErrors ? <Notice tone="error">{p.errors.length} dòng có lỗi — các dòng này sẽ bị bỏ qua nếu bạn tiếp tục.</Notice> : <Notice tone="ok">Không có lỗi.</Notice>}
            {hasErrors && <div className="mt-3"><DataTable label="Lỗi dữ liệu" rows={p.errors} columns={errCols} rowKey={(e) => `${e.sheet}${e.row}${e.field}`} /></div>}
            {hasErrors && (
              <label className="mt-3 flex min-h-11 items-center gap-2 text-[15px]">
                <input type="checkbox" className="size-5" checked={ack} onChange={(e) => setAck(e.target.checked)} />
                Tôi đã xem và đồng ý bỏ qua {p.errors.length} dòng lỗi
              </label>
            )}
            <div className="mt-3"><Button onClick={() => run.mutate(true)} loading={run.isPending && run.variables === true} disabled={hasErrors && !ack}>Chạy thử (dry-run)</Button></div>
          </Card>
        )}

        {result && (
          <Card>
            <CardHeader title={result.dry_run ? '3. Tiến trình chạy thử' : '4. Tiến trình nhập thật'} />
            <ol className="m-0 flex list-none flex-col gap-2 p-0" aria-label="Tiến trình">
              {result.steps.map((s, i) => (
                <li key={s} className="flex min-h-9 items-center gap-2 text-[15px]">
                  <span className={`inline-flex size-6 items-center justify-center rounded-full text-sm font-bold ${i < shown ? 'bg-emerald-100 text-emerald-800' : 'bg-line-soft text-muted'}`} aria-hidden>{i < shown ? '✓' : i + 1}</span>
                  {s}
                </li>
              ))}
            </ol>
            <div className="mt-2 h-2 rounded-full bg-line-soft" role="progressbar" aria-valuenow={Math.round((shown / result.steps.length) * 100)} aria-valuemin={0} aria-valuemax={100}>
              <div className="h-2 rounded-full bg-brand-600 transition-all" style={{ width: `${(shown / result.steps.length) * 100}%` }} />
            </div>
            {finished && (
              <div className="mt-4" data-testid="reconcile">
                <h3 className="m-0 mb-2 text-base font-semibold">Bảng đối soát</h3>
                <DataTable label="Đối soát" rows={result.reconcile} columns={recCols} rowKey={(r) => r.metric} />
                {mismatches(result.reconcile).length > 0
                  ? <div className="mt-3"><Notice tone="error">{mismatches(result.reconcile).length} chỉ tiêu chưa khớp — kiểm tra lại trước khi nhập thật.</Notice></div>
                  : <div className="mt-3"><Notice tone="ok">Tất cả chỉ tiêu khớp.</Notice></div>}
              </div>
            )}
            {dryOk && <div className="mt-4"><Button variant="danger" onClick={() => setConfirm(true)}>Nhập thật vào hệ thống</Button></div>}
            {!result.dry_run && finished && <div className="mt-4"><Notice tone="ok">Đã nhập xong. Hãy đối chiếu lại số liệu ở bảng trên.</Notice></div>}
          </Card>
        )}
      </div>
      <Modal open={confirm} title="Xác nhận nhập thật" onClose={() => setConfirm(false)}>
        <div className="flex flex-col gap-3">
          <p className="m-0">Thao tác này ghi dữ liệu thật và không hoàn tác được. Chỉ tiếp tục khi chủ shop đã xem bảng đối soát chạy thử.</p>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setConfirm(false)}>Hủy</Button>
            <Button variant="danger" onClick={() => { setConfirm(false); run.mutate(false) }}>Nhập thật</Button>
          </div>
        </div>
      </Modal>
    </div>
  )
}
