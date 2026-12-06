import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '../../components/Button'
import { Card, CardHeader, ErrorState, PageHeader, Spinner } from '../../components/Card'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { call, errMsg } from '../admin/http'
import { Notice, Tabs, Toggle, toNum } from '../admin/ui'
import { PrintersTab } from './PrintersTab'
import { UsersTab } from './UsersTab'
import { BANKS, type Settings } from './types'

type Tab = 'shop' | 'bank' | 'users' | 'notify' | 'limits' | 'loyalty' | 'printers' | 'flags'
const TABS = [
  { key: 'shop', label: 'Thông tin shop' },
  { key: 'bank', label: 'Ngân hàng VietQR' },
  { key: 'users', label: 'Người dùng' },
  { key: 'notify', label: 'Kênh thông báo' },
  { key: 'limits', label: 'Ngưỡng' },
  { key: 'loyalty', label: 'Hạng & điểm' },
  { key: 'printers', label: 'Máy in' },
  { key: 'flags', label: 'Tính năng' },
] as const

/** /settings (OWNER). Mỗi tab sửa 1 nhánh của GET/PUT /settings. */
export function SettingsPage() {
  const [tab, setTab] = useState<Tab>('shop')
  const q = useQuery({ queryKey: ['settings'], queryFn: () => call<Settings>('GET', '/settings') })
  return (
    <div>
      <PageHeader title="Cài đặt" />
      <Tabs tabs={[...TABS]} value={tab} onChange={setTab} label="Nhóm cài đặt" />
      {tab === 'users' ? <UsersTab pinMax={q.data?.thresholds.pin_max_attempts ?? 5} lockMin={q.data?.thresholds.pin_lock_minutes ?? 15} /> : tab === 'printers' ? <PrintersTab flags={q.data?.flags} shop={q.data?.shop} /> : q.error ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : !q.data ? (
        <Spinner />
      ) : (
        <Section key={tab} tab={tab} settings={q.data} />
      )}
    </div>
  )
}

function Section({ tab, settings }: { tab: Exclude<Tab, 'users' | 'printers'>; settings: Settings }) {
  const qc = useQueryClient()
  const [draft, setDraft] = useState<Settings>(structuredClone(settings))
  const [saved, setSaved] = useState(false)
  const save = useMutation({
    mutationFn: () => call<Settings>('PUT', '/settings', { body: draft }),
    onSuccess: (s) => {
      setSaved(true)
      qc.setQueryData(['settings'], s)
    },
  })
  const patch = <K extends keyof Settings>(k: K, p: Partial<Settings[K]>) => {
    setSaved(false)
    setDraft((d) => ({ ...d, [k]: { ...d[k], ...p } }))
  }
  const num = (k: 'thresholds', f: keyof Settings['thresholds'], label: string, hint?: string) => (
    <TextField label={label} hint={hint} inputMode="numeric" value={String(draft[k][f])} onChange={(e) => patch(k, { [f]: toNum(e.target.value) })} />
  )
  const { shop, bank, notifications: n, flags: f, loyalty } = draft
  let body: ReactNode
  if (tab === 'shop')
    body = (
      <FormGrid>
        <TextField label="Tên shop" required value={shop.name} onChange={(e) => patch('shop', { name: e.target.value })} />
        <TextField label="Điện thoại" inputMode="tel" value={shop.phone} onChange={(e) => patch('shop', { phone: e.target.value })} />
        <TextField label="Địa chỉ" full value={shop.address} onChange={(e) => patch('shop', { address: e.target.value })} />
        <TextField label="Mã số thuế" value={shop.tax_code} onChange={(e) => patch('shop', { tax_code: e.target.value })} />
        <TextField label="Lời cảm ơn cuối hóa đơn" full value={shop.receipt_footer} onChange={(e) => patch('shop', { receipt_footer: e.target.value })} />
      </FormGrid>
    )
  else if (tab === 'bank')
    body = (
      <FormGrid>
        <SelectField label="Ngân hàng" value={bank.bank_bin} onChange={(e) => patch('bank', { bank_bin: e.target.value, bank_name: BANKS.find((b) => b.bin === e.target.value)?.name ?? '' })}>
          {BANKS.map((b) => <option key={b.bin} value={b.bin}>{b.name} ({b.bin})</option>)}
        </SelectField>
        <TextField label="Số tài khoản" required inputMode="numeric" value={bank.account_no} error={bank.account_no && !/^\d{6,20}$/.test(bank.account_no) ? 'Số tài khoản gồm 6–20 chữ số' : undefined} onChange={(e) => patch('bank', { account_no: e.target.value.replace(/\D/g, '') })} />
        <TextField label="Tên chủ tài khoản (không dấu, IN HOA)" full required value={bank.account_name} onChange={(e) => patch('bank', { account_name: e.target.value.toUpperCase() })} />
        <p className="m-0 text-sm text-muted sm:col-span-full">Mã VietQR hiển thị khi thanh toán chuyển khoản dùng thông tin này. Webhook SePay/Casso đối soát theo nội dung chuyển khoản.</p>
      </FormGrid>
    )
  else if (tab === 'notify')
    body = (
      <div className="flex flex-col">
        <Toggle label="Gửi qua Zalo (ZNS)" checked={n.zalo_enabled} onChange={(v) => patch('notifications', { zalo_enabled: v })} />
        <Toggle label="Gửi qua Messenger" checked={n.messenger_enabled} onChange={(v) => patch('notifications', { messenger_enabled: v })} />
        <Toggle label="Báo khi có đơn web mới" checked={n.notify_new_web_order} onChange={(v) => patch('notifications', { notify_new_web_order: v })} />
        <Toggle label="Báo khi sắp hết hàng" checked={n.notify_low_stock} onChange={(v) => patch('notifications', { notify_low_stock: v })} />
        <Toggle label="Báo lô cận date" checked={n.notify_near_expiry} onChange={(v) => patch('notifications', { notify_near_expiry: v })} />
        <div className="mt-2 max-w-sm"><TextField label="Số Zalo nhận thông báo (chủ shop)" inputMode="tel" value={n.owner_zalo_phone} onChange={(e) => patch('notifications', { owner_zalo_phone: e.target.value })} /></div>
        <p className="mt-2 text-sm text-muted">Thông báo được xếp hàng (outbox) và gửi nền, không làm chậm bán hàng.</p>
      </div>
    )
  else if (tab === 'limits')
    body = (
      <FormGrid cols={3}>
        {num('thresholds', 'staff_max_discount_pct', 'Giảm giá tối đa của nhân viên (%)', 'Mặc định 5%. Vượt mức cần PIN chủ shop.')}
        {num('thresholds', 'return_days', 'Số ngày cho đổi trả', 'Mặc định 30 ngày')}
        {num('thresholds', 'ocr_daily_limit', 'Giới hạn ảnh OCR nhập hàng / ngày')}
        {num('thresholds', 'cost_variance_pct', 'Ngưỡng lệch giá nhập (%)', 'Cảnh báo khi giá nhập lệch so với lần trước')}
        {num('thresholds', 'pin_max_attempts', 'Số lần nhập sai PIN tối đa', 'Tối thiểu 3')}
        {num('thresholds', 'pin_lock_minutes', 'Thời gian khóa sau khi sai (phút)')}
      </FormGrid>
    )
  else if (tab === 'loyalty')
    body = (
      <div className="flex flex-col gap-4">
        <FormGrid>
          <TextField label="Chi tiêu để được 1 điểm (VND)" inputMode="numeric" value={String(loyalty.points_per_vnd)} onChange={(e) => patch('loyalty', { points_per_vnd: toNum(e.target.value) })} hint={`Ví dụ đơn 1.000.000đ ≈ ${loyalty.points_per_vnd > 0 ? Math.floor(1_000_000 / loyalty.points_per_vnd) : 0} điểm`} />
          <TextField label="Giá trị 1 điểm khi đổi (VND)" inputMode="numeric" value={String(loyalty.redeem_value)} onChange={(e) => patch('loyalty', { redeem_value: toNum(e.target.value) })} />
        </FormGrid>
        <div className="flex flex-col gap-3" role="group" aria-label="Các hạng">
          {loyalty.tiers.map((t, i) => (
            <fieldset key={t.code} className="m-0 grid grid-cols-1 gap-3 rounded-card border border-line p-3 sm:grid-cols-3">
              <legend className="px-1 text-sm font-semibold">{t.name}</legend>
              <TextField label="Chi tiêu 12 tháng từ (VND)" inputMode="numeric" disabled={i === 0} value={String(t.min_spend_12m)} onChange={(e) => patch('loyalty', { tiers: loyalty.tiers.map((x, j) => (j === i ? { ...x, min_spend_12m: toNum(e.target.value) } : x)) })} hint={formatVND(t.min_spend_12m, true)} />
              <TextField label="Hệ số tích điểm" inputMode="decimal" value={String(t.earn_multiplier)} onChange={(e) => patch('loyalty', { tiers: loyalty.tiers.map((x, j) => (j === i ? { ...x, earn_multiplier: Number(e.target.value.replace(',', '.')) || 0 } : x)) })} />
            </fieldset>
          ))}
        </div>
      </div>
    )
  else
    body = (
      <div className="flex flex-col">
        <Toggle label="Voucher" hint="Cho phép mã giảm giá ở POS và web" checked={f.voucher} onChange={(v) => patch('flags', { voucher: v })} />
        <Toggle label="Flash sale" hint="Chương trình giới hạn suất, theo giờ" checked={f.flash_sale} onChange={(v) => patch('flags', { flash_sale: v })} />
        <Toggle label="Đổi điểm trên web" hint="Khách tự dùng điểm khi đặt hàng online" checked={f.web_redeem} onChange={(v) => patch('flags', { web_redeem: v })} />
        <Toggle label="In Bluetooth BLE (print_ble)" hint="Web Bluetooth — cần Chrome/Android" checked={f.print_ble} onChange={(v) => patch('flags', { print_ble: v })} />
        <Toggle label="In qua RawBT (print_rawbt)" hint="Ứng dụng RawBT trên Android" checked={f.print_rawbt} onChange={(v) => patch('flags', { print_rawbt: v })} />
      </div>
    )

  const invalid = (tab === 'bank' && !/^\d{6,20}$/.test(bank.account_no)) || (tab === 'shop' && !shop.name.trim())
  return (
    <Card>
      <CardHeader title={TABS.find((t) => t.key === tab)?.label} />
      <form onSubmit={(e) => { e.preventDefault(); save.mutate() }} className="flex flex-col gap-4">
        {body}
        {save.error && <Notice tone="error">{errMsg(save.error)}</Notice>}
        {saved && <Notice tone="ok">Đã lưu cài đặt</Notice>}
        <div><Button type="submit" loading={save.isPending} disabled={invalid}>Lưu</Button></div>
      </form>
    </Card>
  )
}
