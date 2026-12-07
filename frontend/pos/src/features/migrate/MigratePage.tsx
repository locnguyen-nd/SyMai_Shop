import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { newIdempotencyKey, unwrap, type Schemas } from '@symai/api'
import { Badge, Card, CardHeader, PageHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { formatDateTime } from '../../lib/format'
import { api } from '../../lib/api'
import { Modal } from '../pos/Modal'
import { errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import { canImport } from './logic'

type Run = Schemas['MigrationRun']
type Recon = NonNullable<Run['reconciliation']>[number]
type Kind = 'products' | 'stock' | 'customers' | 'suppliers' | 'loyalty' | 'supplier_debt'

const KINDS: { kind: Kind; label: string }[] = [
  { kind: 'products', label: 'Sản phẩm' },
  { kind: 'stock', label: 'Tồn kho theo lô' },
  { kind: 'customers', label: 'Khách hàng' },
  { kind: 'suppliers', label: 'Nhà cung cấp' },
  { kind: 'loyalty', label: 'Điểm khách hàng' },
  { kind: 'supplier_debt', label: 'Công nợ NCC' },
]
const STEP_LABEL: Record<NonNullable<Run['step']>, string> = { validate: 'Kiểm tra', dry_run: 'Chạy thử', import: 'Nhập thật' }
const STATUS_LABEL: Record<NonNullable<Run['status']>, string> = { QUEUED: 'Đang chờ', RUNNING: 'Đang chạy', SUCCEEDED: 'Hoàn tất', FAILED: 'Thất bại' }

const recCols: Column<Recon>[] = [
  { key: 'c', header: 'Chỉ tiêu', card: 'title', cell: (r) => r.check },
  { key: 'e', header: 'KiotViet', align: 'right', cell: (r) => r.expected },
  { key: 'a', header: 'Đã nhập', align: 'right', cell: (r) => r.actual },
  { key: 'o', header: 'Kết quả', card: 'aside', cell: (r) => (r.ok ? <Badge tone="success">Khớp</Badge> : <Badge tone="danger">Lệch</Badge>) },
]

/** Poll GET /migrate/kiotviet/runs/{id} đến khi SUCCEEDED/FAILED. */
function useRunPoll(id: number | undefined) {
  const qc = useQueryClient()
  const q = useQuery({
    queryKey: ['migrate', 'run', id],
    enabled: id !== undefined,
    queryFn: () => unwrap(api.GET('/migrate/kiotviet/runs/{id}', { params: { path: { id: id! } } })),
    refetchInterval: (query) => (query.state.data?.status === 'SUCCEEDED' || query.state.data?.status === 'FAILED' ? false : 700),
  })
  const done = q.data?.status === 'SUCCEEDED' || q.data?.status === 'FAILED'
  useEffect(() => {
    if (done) void qc.invalidateQueries({ queryKey: ['migrate', 'runs'] })
  }, [done, qc])
  return q.data
}

/** /migrate (OWNER): tải tệp theo loại → kiểm tra → chạy thử (rollback) → nhập thật → đối soát. */
export function MigratePage() {
  const [files, setFiles] = useState<Partial<Record<Kind, File>>>({})
  const [uploaded, setUploaded] = useState<Partial<Record<Kind, string>>>({})
  const [ack, setAck] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [runId, setRunId] = useState<number>()
  const keyRef = useRef<{ step: string; key: string } | null>(null)
  const runsQ = useQuery({ queryKey: ['migrate', 'runs'], queryFn: () => unwrap(api.GET('/migrate/kiotviet/runs')) })
  const current = useRunPoll(runId)
  const running = !!current && (current.status === 'QUEUED' || current.status === 'RUNNING')

  const upload = useMutation({
    mutationFn: async (kind: Kind) => {
      const file = files[kind]
      if (!file) throw new Error('Chưa chọn tệp')
      const fd = new FormData()
      fd.append('kind', kind)
      fd.append('file', file)
      await unwrap(api.POST('/migrate/kiotviet/uploads', { body: { kind }, bodySerializer: () => fd }))
      return kind
    },
    onSuccess: (kind) => setUploaded((u) => ({ ...u, [kind]: files[kind]?.name ?? '' })),
  })
  const start = useMutation({
    mutationFn: (step: NonNullable<Run['step']>) => {
      // Cùng một lần bấm (retry mạng) dùng chung Idempotency-Key.
      if (keyRef.current?.step !== step) keyRef.current = { step, key: newIdempotencyKey() }
      return unwrap(api.POST('/migrate/kiotviet/runs', { params: { header: { 'Idempotency-Key': keyRef.current.key } }, body: { step } }))
    },
    onSuccess: (r) => {
      keyRef.current = null
      setRunId(r.id)
    },
  })
  const downloadErrors = async (id: number) => {
    const text = await unwrap(api.GET('/migrate/kiotviet/runs/{id}/errors.csv', { params: { path: { id } }, parseAs: 'text' }))
    const url = URL.createObjectURL(new Blob([text as string], { type: 'text/csv;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = `migrate-errors-${id}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }

  const uploadedCount = Object.keys(uploaded).length
  const validated = (runsQ.data ?? []).find((r) => r.step === 'validate' && r.status === 'SUCCEEDED')
  const needAck = (validated?.error_count ?? 0) > 0
  const importOk = canImport(runsQ.data)
  const busy = running || start.isPending
  return (
    <div>
      <PageHeader title="Migrate KiotViet" subtitle="Chỉ chủ shop. Luôn chạy thử (dry-run, tự rollback) trước khi nhập thật." />
      <div className="flex flex-col gap-4">
        <Card>
          <CardHeader title="1. Tải tệp xuất từ KiotViet (mỗi loại một tệp, tải lại sẽ ghi đè)" />
          <div className="flex flex-col gap-3">
            {KINDS.map(({ kind, label }) => (
              <div key={kind} className="flex flex-col gap-2 sm:flex-row sm:items-center">
                <span className="min-w-40 text-[15px] font-medium">{label}</span>
                <input type="file" accept=".xlsx,.xls,.csv" aria-label={`Tệp KiotViet: ${label}`} className="min-h-11 text-sm file:mr-3 file:min-h-11 file:rounded-[10px] file:border file:border-line file:bg-white file:px-4"
                  onChange={(e) => { const f = e.target.files?.[0]; setFiles((p) => ({ ...p, [kind]: f })); setUploaded((u) => { const { [kind]: _x, ...rest } = u; return rest }) }} />
                <Button variant="secondary" onClick={() => upload.mutate(kind)} disabled={!files[kind]} loading={upload.isPending && upload.variables === kind}>Tải lên</Button>
                {uploaded[kind] !== undefined && <Badge tone="success">Đã tải</Badge>}
              </div>
            ))}
          </div>
          {upload.error && <div className="mt-3"><Notice tone="error">{errMsg(upload.error)}</Notice></div>}
        </Card>

        <Card>
          <CardHeader title="2. Kiểm tra → chạy thử → nhập thật" />
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => start.mutate('validate')} disabled={uploadedCount === 0 || busy} loading={start.isPending && start.variables === 'validate'}>Kiểm tra tệp</Button>
            <Button onClick={() => start.mutate('dry_run')} disabled={uploadedCount === 0 || busy || (needAck && !ack)} loading={start.isPending && start.variables === 'dry_run'}>Chạy thử (dry-run)</Button>
            <Button variant="danger" onClick={() => setConfirm(true)} disabled={!importOk || busy}>Nhập thật vào hệ thống</Button>
          </div>
          {needAck && (
            <label className="mt-3 flex min-h-11 items-center gap-2 text-[15px]">
              <input type="checkbox" className="size-5" checked={ack} onChange={(e) => setAck(e.target.checked)} />
              Tôi đã xem và đồng ý bỏ qua {validated?.error_count} dòng lỗi
            </label>
          )}
          {start.error && <div className="mt-3"><Notice tone="error">{errMsg(start.error)}</Notice></div>}
          {!importOk && <p className="mb-0 mt-3 text-sm text-muted">Chỉ nhập thật được khi lần chạy thử gần nhất đối soát khớp toàn bộ.</p>}
        </Card>

        {current && (
          <Card>
            <CardHeader title={`${STEP_LABEL[current.step ?? 'validate']} — ${STATUS_LABEL[current.status ?? 'QUEUED']}`} />
            <div role="status" aria-live="polite" className="text-[15px]">
              {running ? 'Đang xử lý nền…' : current.status === 'FAILED' ? <Notice tone="error">Lần chạy thất bại.</Notice> : current.step === 'import' ? <Notice tone="ok">Đã nhập xong. Hãy đối chiếu lại số liệu ở bảng dưới.</Notice> : 'Hoàn tất.'}
            </div>
            {(current.error_count ?? 0) > 0 && (
              <div className="mt-3 flex flex-wrap items-center gap-3">
                <Notice tone="error">{current.error_count} dòng có lỗi — các dòng này sẽ bị bỏ qua nếu bạn tiếp tục.</Notice>
                <Button variant="secondary" onClick={() => void downloadErrors(current.id!)}>Tải errors.csv</Button>
              </div>
            )}
            {!running && (current.reconciliation ?? []).length > 0 && (
              <div className="mt-4" data-testid="reconcile">
                <h3 className="m-0 mb-2 text-base font-semibold">Bảng đối soát</h3>
                <DataTable label="Đối soát" rows={current.reconciliation} columns={recCols} rowKey={(r) => r.check ?? ''} />
                {(current.reconciliation ?? []).some((c) => !c.ok)
                  ? <div className="mt-3"><Notice tone="error">Có chỉ tiêu chưa khớp — kiểm tra lại trước khi nhập thật.</Notice></div>
                  : <div className="mt-3"><Notice tone="ok">Tất cả chỉ tiêu khớp.</Notice></div>}
              </div>
            )}
          </Card>
        )}

        {(runsQ.data?.length ?? 0) > 0 && (
          <Card>
            <CardHeader title="Lịch sử các lần chạy" />
            <ul className="m-0 flex list-none flex-col gap-1 p-0 text-sm">
              {[...(runsQ.data ?? [])].reverse().map((r) => (
                <li key={r.id}>#{r.id} · {STEP_LABEL[r.step ?? 'validate']} · {STATUS_LABEL[r.status ?? 'QUEUED']} · {r.started_at ? formatDateTime(r.started_at) : ''}</li>
              ))}
            </ul>
          </Card>
        )}
      </div>
      <Modal open={confirm} title="Xác nhận nhập thật" onClose={() => setConfirm(false)}>
        <div className="flex flex-col gap-3">
          <p className="m-0">Thao tác này ghi dữ liệu thật và không hoàn tác được. Chỉ tiếp tục khi chủ shop đã xem bảng đối soát chạy thử.</p>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setConfirm(false)}>Hủy</Button>
            <Button variant="danger" onClick={() => { setConfirm(false); start.mutate('import') }}>Nhập thật</Button>
          </div>
        </div>
      </Modal>
    </div>
  )
}
