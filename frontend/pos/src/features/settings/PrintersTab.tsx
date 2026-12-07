import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Card, CardHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { PrintReceipt } from '../../components/receipt/Receipt'
import type { ReceiptData } from '../../components/receipt/receiptData'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import type { Settings } from './types'

type Kind = 'NETWORK_AGENT' | 'BLUETOOTH_WEB' | 'BLUETOOTH_RAWBT' | 'BROWSER'
interface Printer { id: number; name: string; kind: Kind; paper_mm: 58 | 80; host: string | null; port: number; is_default: boolean }
const KIND: Record<Kind, string> = {
  NETWORK_AGENT: 'Máy in mạng (Print Agent)',
  BLUETOOTH_WEB: 'Bluetooth (Web Bluetooth)',
  BLUETOOTH_RAWBT: 'Bluetooth qua RawBT',
  BROWSER: 'Trình duyệt (hộp thoại in)',
}

const sample = (shop: string): ReceiptData => ({
  code: 'TEST-IN-THU', createdAt: new Date().toISOString(), cashier: shop, customerName: null,
  lines: [{ name: 'Sữa Meiji số 0 800g (in thử)', unit: 'Hộp', qty: 1, unitPrice: 480000, discount: 0, lineTotal: 480000 }],
  subtotal: 480000, discount: 0, total: 480000, cashReceived: 500000, change: 20000, transfer: 0, debt: 0, debtBefore: null, debtAfter: null,
})

export function PrintersTab({ flags, shopName }: { flags?: Settings['feature_flags']; shopName?: string }) {
  const qc = useQueryClient()
  const [adding, setAdding] = useState(false)
  const [f, setF] = useState<{ name: string; kind: Kind; paper_mm: 58 | 80; host: string; port: string }>({ name: '', kind: 'BROWSER', paper_mm: 80, host: '', port: '9100' })
  const [printing, setPrinting] = useState<Printer | null>(null)
  const [msg, setMsg] = useState<string>()
  const q = useQuery({ queryKey: ['printers'], queryFn: () => call<Printer[]>('GET', '/print/printers') })
  const add = useMutation({
    mutationFn: () => call('POST', '/print/printers', { body: { name: f.name, kind: f.kind, paper_mm: f.paper_mm, host: f.host || undefined, port: Number(f.port) || 9100, is_default: !q.data?.length } }),
    onSuccess: () => { setAdding(false); void qc.invalidateQueries({ queryKey: ['printers'] }) },
  })
  const del = useMutation({ mutationFn: (id: number) => call('DELETE', `/print/printers/${id}`), onSuccess: () => void qc.invalidateQueries({ queryKey: ['printers'] }) })
  const test = useMutation({
    mutationFn: async (p: Printer) => {
      await call('POST', `/print/printers/${p.id}/test`)
      return p
    },
    onSuccess: (p) => {
      setMsg(`Đã gửi lệnh in thử tới "${p.name}" (${p.paper_mm === 58 ? 'K58' : 'K80'})`)
      // Mock: dùng hộp thoại in của trình duyệt cho mọi loại máy in.
      setPrinting(p)
      setTimeout(() => { window.print(); setPrinting(null) }, 50)
    },
  })
  const bleOff = (f.kind === 'BLUETOOTH_WEB' && !flags?.print_ble) || (f.kind === 'BLUETOOTH_RAWBT' && !flags?.print_rawbt)
  const cols: Column<Printer>[] = [
    { key: 'n', header: 'Tên', card: 'title', cell: (p) => <>{p.name} {p.is_default && <Badge tone="brand">Mặc định</Badge>}</> },
    { key: 'k', header: 'Loại', card: 'subtitle', cell: (p) => KIND[p.kind] },
    { key: 'w', header: 'Khổ giấy', cell: (p) => (p.paper_mm === 58 ? 'K58' : 'K80') },
    { key: 'h', header: 'Kết nối', cell: (p) => (p.kind === 'NETWORK_AGENT' ? `${p.host}:${p.port}` : '—') },
  ]
  return (
    <Card>
      <CardHeader title="Máy in" actions={<Button onClick={() => { add.reset(); setAdding(true) }}>Thêm máy in</Button>} />
      {msg && <div className="mb-3"><Notice tone="ok">{msg}</Notice></div>}
      <DataTable label="Máy in" rows={q.data} columns={cols} rowKey={(p) => p.id} loading={q.isLoading} error={q.error} empty="Chưa có máy in"
        actions={(p) => (<>
          <Button variant="secondary" onClick={() => test.mutate(p)} loading={test.isPending && test.variables?.id === p.id}>In thử</Button>
          <Button variant="ghost" onClick={() => del.mutate(p.id)}>Xóa</Button>
        </>)} />
      <p className="mt-3 text-sm text-muted">Bluetooth BLE và RawBT chỉ hoạt động sau khi bật cờ tính năng <code>print_ble</code> / <code>print_rawbt</code> (tab Tính năng). Hiện nút In thử dùng hộp thoại in của trình duyệt (mock).</p>
      <Modal open={adding} title="Thêm máy in" onClose={() => setAdding(false)}>
        <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); add.mutate() }}>
          <FormGrid>
            <TextField label="Tên máy in" required full value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
            <SelectField label="Loại kết nối" full value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value as Kind })}>
              {(Object.keys(KIND) as Kind[]).map((k) => <option key={k} value={k}>{KIND[k]}</option>)}
            </SelectField>
            <SelectField label="Khổ giấy" value={String(f.paper_mm)} onChange={(e) => setF({ ...f, paper_mm: Number(e.target.value) as 58 | 80 })}>
              <option value="80">K80 (80mm)</option>
              <option value="58">K58 (58mm)</option>
            </SelectField>
            {f.kind === 'NETWORK_AGENT' && (<>
              <TextField label="Địa chỉ IP máy in" required inputMode="decimal" value={f.host} onChange={(e) => setF({ ...f, host: e.target.value })} />
              <TextField label="Cổng" inputMode="numeric" value={f.port} onChange={(e) => setF({ ...f, port: e.target.value.replace(/\D/g, '') })} />
            </>)}
          </FormGrid>
          {bleOff && <p className="m-0 text-sm text-amber-800" role="note">Sau flag {f.kind === 'BLUETOOTH_WEB' ? 'print_ble' : 'print_rawbt'}: có thể lưu cấu hình trước, nhưng chỉ in được khi bật cờ.</p>}
          {add.error && <Notice tone="error">{errMsg(add.error)}</Notice>}
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setAdding(false)}>Hủy</Button>
            <Button type="submit" loading={add.isPending} disabled={!f.name.trim() || (f.kind === 'NETWORK_AGENT' && !f.host.trim())}>Lưu</Button>
          </div>
        </form>
      </Modal>
      {printing && <PrintReceipt data={sample(shopName ?? 'Sỹ Mai Shop')} paper={printing.paper_mm === 58 ? 'K58' : 'K80'} />}
    </Card>
  )
}
