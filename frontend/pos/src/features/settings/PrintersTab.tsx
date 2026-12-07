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

import { env } from '../../lib/env'
import { waitJob, type PrinterKind as Kind, type PrinterRow as Printer } from '../../lib/print'

interface Agent { id: number; name: string; online?: boolean; last_seen_at?: string | null }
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
  const [f, setF] = useState<{ name: string; kind: Kind; paper_mm: 58 | 80; host: string; port: string; agent_id: string; ble_name: string }>({ name: '', kind: 'BROWSER', paper_mm: 80, host: '', port: '9100', agent_id: '', ble_name: '' })
  const [agentName, setAgentName] = useState('')
  const [newAgent, setNewAgent] = useState<{ name: string; token: string } | null>(null)
  const [addingAgent, setAddingAgent] = useState(false)
  const [printing, setPrinting] = useState<Printer | null>(null)
  const [msg, setMsg] = useState<string>()
  const q = useQuery({ queryKey: ['printers'], queryFn: () => call<Printer[]>('GET', '/print/printers') })
  const agents = useQuery({ queryKey: ['print-agents'], queryFn: () => call<Agent[]>('GET', '/print/agents'), refetchInterval: 15_000 })
  const add = useMutation({
    mutationFn: () => call('POST', '/print/printers', {
      body: {
        name: f.name, kind: f.kind, paper_mm: f.paper_mm, is_default: !q.data?.length,
        ...(f.kind === 'NETWORK_AGENT' ? { host: f.host.trim(), port: Number(f.port) || 9100, agent_id: Number(f.agent_id) || undefined } : {}),
        ...(f.kind === 'BLUETOOTH_WEB' && f.ble_name.trim() ? { ble_name: f.ble_name.trim() } : {}),
      },
    }),
    onSuccess: () => { setAdding(false); void qc.invalidateQueries({ queryKey: ['printers'] }) },
  })
  const addAgent = useMutation({
    mutationFn: () => call<{ id: number; token: string }>('POST', '/print/agents', { body: { name: agentName.trim() } }),
    onSuccess: (r) => { setAddingAgent(false); setNewAgent({ name: agentName.trim(), token: r.token }); setAgentName(''); void qc.invalidateQueries({ queryKey: ['print-agents'] }) },
  })
  const makeDefault = useMutation({
    mutationFn: (id: number) => call('PATCH', `/print/printers/${id}`, { body: { is_default: true } }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['printers'] }),
  })
  const del = useMutation({ mutationFn: (id: number) => call('DELETE', `/print/printers/${id}`), onSuccess: () => void qc.invalidateQueries({ queryKey: ['printers'] }) })
  const test = useMutation({
    mutationFn: async (p: Printer) => {
      if (p.kind !== 'NETWORK_AGENT') return { p, status: 'LOCAL' as string, error: null as string | null | undefined }
      const job = await call<{ id: number }>('POST', `/print/printers/${p.id}/test`)
      return { p, ...(await waitJob(job.id)) }
    },
    onSuccess: ({ p, status, error }) => {
      if (status === 'LOCAL') {
        // BLE/RawBT/Trình duyệt: in trang thử bằng hộp thoại in (BLE/RawBT thật chạy ở màn Bán hàng/Đơn hàng sau khi bật cờ).
        setMsg(`In thử "${p.name}" (${p.paper_mm === 58 ? 'K58' : 'K80'}) bằng hộp thoại in của trình duyệt`)
        setPrinting(p)
        setTimeout(() => { window.print(); setPrinting(null) }, 50)
      } else if (status === 'PRINTED') setMsg(`Đã in thử xong trên "${p.name}"`)
      else if (status === 'FAILED') setMsg(`In thử lỗi trên "${p.name}": ${error ?? 'không rõ nguyên nhân'}`)
      else setMsg(`Đã xếp lệnh in thử cho "${p.name}", chưa ra giấy: kiểm tra Print Agent có đang chạy không`)
    },
  })
  const bleOff = (f.kind === 'BLUETOOTH_WEB' && !flags?.print_ble) || (f.kind === 'BLUETOOTH_RAWBT' && !flags?.print_rawbt)
  const cols: Column<Printer>[] = [
    { key: 'n', header: 'Tên', card: 'title', cell: (p) => <>{p.name} {p.is_default && <Badge tone="brand">Mặc định</Badge>}</> },
    { key: 'k', header: 'Loại', card: 'subtitle', cell: (p) => KIND[p.kind] },
    { key: 'w', header: 'Khổ giấy', cell: (p) => (p.paper_mm === 58 ? 'K58' : 'K80') },
    { key: 'h', header: 'Kết nối', cell: (p) => (p.kind === 'NETWORK_AGENT' ? <>{p.host}:{p.port} {p.agent_online ? <Badge tone="success">Agent online</Badge> : <Badge tone="warning">Agent offline</Badge>}</> : p.kind === 'BLUETOOTH_WEB' ? (p.ble_name ?? '—') : '—') },
  ]
  return (
    <Card>
      <CardHeader title="Máy in" actions={<Button onClick={() => { add.reset(); setAdding(true) }}>Thêm máy in</Button>} />
      {msg && <div className="mb-3"><Notice tone="ok">{msg}</Notice></div>}
      <DataTable label="Máy in" rows={q.data} columns={cols} rowKey={(p) => p.id} loading={q.isLoading} error={q.error} empty="Chưa có máy in"
        actions={(p) => (<>
          <Button variant="secondary" onClick={() => test.mutate(p)} loading={test.isPending && test.variables?.id === p.id}>In thử</Button>
          {!p.is_default && <Button variant="ghost" onClick={() => makeDefault.mutate(p.id)}>Đặt mặc định</Button>}
          <Button variant="ghost" onClick={() => del.mutate(p.id)}>Xóa</Button>
        </>)} />
      <p className="mt-3 text-sm text-muted">Bluetooth BLE (Android Chrome) và RawBT chỉ hoạt động sau khi bật cờ <code>print_ble</code> / <code>print_rawbt</code> (tab Tính năng); chưa bật thì tự in bằng hộp thoại in của trình duyệt. Lần đầu in BLE trên điện thoại cần bấm nút in để chọn máy.</p>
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
            {f.kind === 'BLUETOOTH_WEB' && <TextField label="Tên Bluetooth của máy in (không bắt buộc)" full value={f.ble_name} onChange={(e) => setF({ ...f, ble_name: e.target.value })} />}
            {f.kind === 'NETWORK_AGENT' && (<>
              <SelectField label="Print Agent" required full value={f.agent_id} onChange={(e) => setF({ ...f, agent_id: e.target.value })}>
                <option value="">— Chọn agent —</option>
                {(agents.data ?? []).map((a) => <option key={a.id} value={a.id}>{a.name}{a.online ? ' (online)' : ''}</option>)}
              </SelectField>
              <TextField label="Địa chỉ IP máy in" required inputMode="decimal" value={f.host} onChange={(e) => setF({ ...f, host: e.target.value })} />
              <TextField label="Cổng" inputMode="numeric" value={f.port} onChange={(e) => setF({ ...f, port: e.target.value.replace(/\D/g, '') })} />
            </>)}
          </FormGrid>
          {bleOff && <p className="m-0 text-sm text-amber-800" role="note">Sau flag {f.kind === 'BLUETOOTH_WEB' ? 'print_ble' : 'print_rawbt'}: có thể lưu cấu hình trước, nhưng chỉ in được khi bật cờ.</p>}
          {add.error && <Notice tone="error">{errMsg(add.error)}</Notice>}
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setAdding(false)}>Hủy</Button>
            <Button type="submit" loading={add.isPending} disabled={!f.name.trim() || (f.kind === 'NETWORK_AGENT' && (!f.host.trim() || !f.agent_id))}>Lưu</Button>
          </div>
        </form>
      </Modal>
      <AgentsSection agents={agents} onAdd={() => { addAgent.reset(); setAddingAgent(true) }} />
      <Modal open={addingAgent} title="Thêm Print Agent" onClose={() => setAddingAgent(false)}>
        <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); addAgent.mutate() }}>
          <TextField label="Tên (ví dụ: PC quầy)" required full autoFocus value={agentName} onChange={(e) => setAgentName(e.target.value)} />
          {addAgent.error && <Notice tone="error">{errMsg(addAgent.error)}</Notice>}
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setAddingAgent(false)}>Hủy</Button>
            <Button type="submit" loading={addAgent.isPending} disabled={!agentName.trim()}>Tạo agent</Button>
          </div>
        </form>
      </Modal>
      <Modal open={!!newAgent} title="Cài Print Agent" onClose={() => setNewAgent(null)}>
        {newAgent && <AgentInstall name={newAgent.name} token={newAgent.token} onClose={() => setNewAgent(null)} />}
      </Modal>
      {printing && <PrintReceipt data={sample(shopName ?? 'Sỹ Mai Shop')} paper={printing.paper_mm === 58 ? 'K58' : 'K80'} />}
    </Card>
  )
}

function AgentsSection({ agents, onAdd }: { agents: { data?: Agent[]; isLoading: boolean; error: unknown }; onAdd: () => void }) {
  return (
    <section className="mt-6" aria-label="Print Agent">
      <CardHeader title="Print Agent (máy in mạng LAN)" actions={<Button variant="secondary" onClick={onAdd}>Thêm Print Agent</Button>} />
      <p className="mt-0 text-sm text-muted">Chương trình nhỏ chạy trên máy tính ở quầy, kéo lệnh in từ máy chủ rồi gửi tới máy in K80/K58 có cổng mạng. Không cần mở cổng mạng vào cửa hàng.</p>
      <DataTable label="Print Agent" rows={agents.data} columns={[
        { key: 'n', header: 'Tên', card: 'title', cell: (a: Agent) => a.name },
        { key: 's', header: 'Trạng thái', card: 'subtitle', cell: (a: Agent) => (a.online ? <Badge tone="success">Online</Badge> : <Badge tone="warning">Offline</Badge>) },
        { key: 'l', header: 'Lần cuối thấy', cell: (a: Agent) => (a.last_seen_at ? new Date(a.last_seen_at).toLocaleString('vi-VN') : 'Chưa kết nối') },
      ]} rowKey={(a) => a.id} loading={agents.isLoading} error={agents.error as Error | null} empty="Chưa có Print Agent" />
    </section>
  )
}

/** Cấu hình agent (config.json) tạo sẵn đúng URL + token; token chỉ hiện một lần. */
function AgentInstall({ name, token, onClose }: { name: string; token: string; onClose: () => void }) {
  const base = env.apiBase.startsWith('http') ? env.apiBase : `${window.location.origin}${env.apiBase}`
  const cfg = JSON.stringify({ url: base, token }, null, 2)
  function download() {
    const url = URL.createObjectURL(new Blob([cfg], { type: 'application/json' }))
    const a = Object.assign(document.createElement('a'), { href: url, download: 'config.json' })
    a.click()
    URL.revokeObjectURL(url)
  }
  return (
    <div className="flex flex-col gap-3">
      <Notice tone="ok">Đã tạo agent "{name}". Token chỉ hiện một lần: tải file cấu hình ngay, mất thì phải tạo agent mới.</Notice>
      <label className="flex flex-col gap-1 text-sm font-semibold">config.json
        <textarea readOnly rows={4} value={cfg} className="rounded-[10px] border border-line p-2 font-mono text-xs" onFocus={(e) => e.currentTarget.select()} />
      </label>
      <div className="flex flex-wrap gap-2">
        <Button onClick={download}>Tải config.json</Button>
        <Button variant="secondary" onClick={() => void navigator.clipboard?.writeText(cfg)}>Sao chép</Button>
      </div>
      <ol className="m-0 pl-5 text-sm leading-relaxed">
        <li>Lấy <code>print-agent.exe</code> (Windows) hoặc bản Linux/Raspberry từ người triển khai; cách build: <code>deploy/print-agent/README.md</code>.</li>
        <li>Tạo thư mục <code>C:\SymaiPrintAgent</code>, chép <code>print-agent.exe</code> và <code>config.json</code> vào đó.</li>
        <li>PowerShell (Administrator): <code>.\print-agent.exe install</code> rồi <code>.\print-agent.exe start</code>. Máy chạy agent nên tắt chế độ ngủ.</li>
        <li>Quay lại đây: trạng thái agent chuyển <b>Online</b> → thêm máy in loại "Máy in mạng" (IP máy in, cổng 9100) → In thử.</li>
      </ol>
      <div className="flex justify-end"><Button onClick={onClose}>Đã lưu cấu hình</Button></div>
    </div>
  )
}
