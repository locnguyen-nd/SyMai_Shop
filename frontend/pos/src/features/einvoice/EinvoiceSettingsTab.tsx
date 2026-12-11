import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { Button } from '../../components/Button'
import { Card, CardHeader } from '../../components/Card'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { Notice, Toggle } from '../admin/ui'
import { SECRET_MASK, changedKeys, type Settings } from '../settings/types'
import { einvoiceKeys } from './api'

const MODES = [
  ['OFF', 'Tắt — không xuất hóa đơn'],
  ['ON_REQUEST', 'Khi khách yêu cầu'],
  ['ALL', 'Xuất cho mọi đơn hoàn tất'],
] as const

/** Tab "Hóa đơn điện tử" trong Cài đặt (OWNER). Khóa bí mật chỉ ghi, đọc lại là ***. */
export function EinvoiceSettingsTab({ settings }: { settings: Settings }) {
  const qc = useQueryClient()
  const [draft, setDraft] = useState<Settings>(structuredClone(settings))
  const [saved, setSaved] = useState(false)
  const [conn, setConn] = useState<{ ok: boolean; text: string } | null>(null)
  const set = (p: Partial<Settings>) => { setSaved(false); setDraft((d) => ({ ...d, ...p })) }
  const flags = draft.feature_flags ?? {}
  const prod = draft.einvoice_env === 'prod'
  const save = useMutation({
    mutationFn: () => unwrap(api.PATCH('/settings', { body: changedKeys(settings, draft) as Settings })),
    onSuccess: (s) => { setSaved(true); qc.setQueryData(['settings'], s); void qc.invalidateQueries({ queryKey: einvoiceKeys.mode }) },
  })
  const test = useMutation({
    mutationFn: () => unwrap(api.POST('/einvoices/test-connection')),
    onSuccess: (r) => setConn(r.ok ? { ok: true, text: `Kết nối ${r.provider}/${r.env} OK, còn ${r.quota_remaining ?? '?'} hóa đơn` } : { ok: false, text: r.error ?? 'Không kết nối được' }),
    onError: (e) => setConn({ ok: false, text: e instanceof Error ? e.message : 'Lỗi' }),
  })
  const secret = (k: 'einvoice_client_id' | 'einvoice_client_secret', label: string) => (
    <TextField label={`${label} (chỉ ghi)`} type="password" autoComplete="off" value={draft[k] ?? ''} hint="Giá trị đã lưu hiển thị ***. Nhập thẳng ở đây, không gửi qua chat."
      onFocus={(e) => { if (e.target.value === SECRET_MASK) set({ [k]: '' }) }} onChange={(e) => set({ [k]: e.target.value })} />
  )
  const fieldErr = save.error instanceof ApiError ? Object.values(save.error.fieldErrors).join('; ') : ''
  const dirty = Object.keys(changedKeys(settings, draft)).length > 0
  return (
    <Card>
      <CardHeader title="Hóa đơn điện tử" />
      <form onSubmit={(e) => { e.preventDefault(); save.mutate() }} className="flex flex-col gap-4">
        <Toggle label="Bật tính năng hóa đơn điện tử (cờ einvoice)" hint="Tắt = không phát sinh hóa đơn, POS và web ẩn mọi tùy chọn" checked={!!flags.einvoice} onChange={(v) => set({ feature_flags: { ...flags, einvoice: v } })} />
        <FormGrid>
          <SelectField label="Chế độ xuất" value={draft.einvoice_mode ?? 'OFF'} onChange={(e) => set({ einvoice_mode: e.target.value as Settings['einvoice_mode'] })}>
            {MODES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
          </SelectField>
          <SelectField label="Nhà cung cấp" value={draft.einvoice_provider ?? 'sepay'} onChange={(e) => set({ einvoice_provider: e.target.value as Settings['einvoice_provider'] })}>
            <option value="sepay">SePay eInvoice</option>
            <option value="mock">Giả lập (chỉ thử nghiệm)</option>
          </SelectField>
          <SelectField label="Môi trường" value={draft.einvoice_env ?? 'sandbox'} onChange={(e) => set({ einvoice_env: e.target.value as Settings['einvoice_env'] })}>
            <option value="sandbox">Sandbox (thử nghiệm)</option>
            <option value="prod">Production (hóa đơn thật)</option>
          </SelectField>
          <SelectField label="Loại hóa đơn" value={draft.einvoice_model ?? 'CASH_REGISTER'} onChange={(e) => set({ einvoice_model: e.target.value as Settings['einvoice_model'] })}>
            <option value="CASH_REGISTER">Khởi tạo từ máy tính tiền (không ký số)</option>
            <option value="CODED">Có mã của cơ quan thuế</option>
            <option value="ENTERPRISE">Không mã</option>
          </SelectField>
          {prod && <p role="alert" className="m-0 rounded-[10px] bg-red-50 px-3 py-2 text-base font-semibold text-red-800 sm:col-span-full">Môi trường Production: mỗi đơn sẽ phát hành hóa đơn thật và tốn 1 lượt trong gói. Kiểm tra kỹ MST, ký hiệu trước khi bật.</p>}
          {secret('einvoice_client_id', 'Client ID')}
          {secret('einvoice_client_secret', 'Client Secret')}
          <TextField label="Mã tài khoản nhà cung cấp" value={draft.einvoice_provider_account_id ?? ''} onChange={(e) => set({ einvoice_provider_account_id: e.target.value })} />
          <TextField label="Mã số thuế người bán" inputMode="numeric" value={draft.einvoice_seller_tax_code ?? ''} error={draft.einvoice_seller_tax_code && !/^(\d{10}|\d{13})$/.test(draft.einvoice_seller_tax_code) ? 'MST gồm 10 hoặc 13 chữ số' : undefined} onChange={(e) => set({ einvoice_seller_tax_code: e.target.value.replace(/\D/g, '') })} />
          <TextField label="Mẫu số (template)" value={draft.einvoice_template_code ?? ''} onChange={(e) => set({ einvoice_template_code: e.target.value })} hint="Hóa đơn bán hàng = 2" />
          <TextField label="Ký hiệu hóa đơn" value={draft.einvoice_series ?? ''} onChange={(e) => set({ einvoice_series: e.target.value.toUpperCase() })} hint="Ví dụ C27TYY; hệ thống tự đổi 2 số năm khi sang năm mới" />
          <TextField label="Chỉ xuất cho đơn từ ngày" type="date" value={draft.einvoice_start_date ?? ''} onChange={(e) => set({ einvoice_start_date: e.target.value })} hint="Đơn trước ngày này không bị đối soát/bù hóa đơn" />
        </FormGrid>
        {save.error && <Notice tone="error">{fieldErr || (save.error instanceof Error ? save.error.message : 'Không lưu được')}</Notice>}
        {saved && <Notice tone="ok">Đã lưu cài đặt</Notice>}
        {conn && <Notice tone={conn.ok ? 'ok' : 'error'}>{conn.text}</Notice>}
        <div className="flex flex-wrap gap-2">
          <Button type="submit" loading={save.isPending} disabled={!dirty}>Lưu</Button>
          <Button variant="secondary" loading={test.isPending} disabled={dirty} onClick={() => test.mutate()}>Kiểm tra kết nối</Button>
        </div>
        {dirty && <p className="m-0 text-sm text-muted">Lưu trước khi kiểm tra kết nối.</p>}
      </form>
    </Card>
  )
}
