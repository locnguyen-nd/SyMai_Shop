import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, unwrap } from '@symai/api'
import { Button } from '../../components/Button'
import { Card, CardHeader, ErrorState, PageHeader, Spinner } from '../../components/Card'
import { FormGrid, SelectField, TextField } from '../../components/Field'
import { formatVND } from '../../lib/format'
import { api } from '../../lib/api'
import { errMsg } from '../admin/http'
import { Notice, Tabs, Toggle, toNum } from '../admin/ui'
import { PrintersTab } from './PrintersTab'
import { OutboxTab } from './OutboxTab'
import { MenuTab } from './MenuTab'
import { LabelsAdmin } from '../labels/LabelsAdmin'
import { UsersTab } from './UsersTab'
import { EinvoiceSettingsTab } from '../einvoice/EinvoiceSettingsTab'
import { BRAND_PRESETS, DEFAULT_BRAND, brandPalette, isBrandHex } from '@symai/ui'
import { setBrand } from '../../lib/useBrandSync'
import { BANKS, SECRET_MASK, changedKeys, type Settings } from './types'

type Tab = 'shop' | 'bank' | 'users' | 'notify' | 'outbox' | 'menu' | 'limits' | 'loyalty' | 'printers' | 'labels' | 'flags' | 'einvoice'
const TABS = [
  { key: 'shop', label: 'Thông tin shop' },
  { key: 'bank', label: 'Ngân hàng VietQR' },
  { key: 'users', label: 'Người dùng' },
  { key: 'notify', label: 'Kênh thông báo' },
  { key: 'outbox', label: 'Zalo Bot & gửi lỗi' },
  { key: 'menu', label: 'Menu hiển thị' },
  { key: 'limits', label: 'Ngưỡng' },
  { key: 'loyalty', label: 'Điểm thưởng' },
  { key: 'printers', label: 'Máy in' },
  { key: 'labels', label: 'Nhãn' },
  { key: 'einvoice', label: 'Hóa đơn điện tử' },
  { key: 'flags', label: 'Tính năng' },
] as const

type NumKey =
  | 'staff_max_discount_pct' | 'return_window_days' | 'ocr_daily_limit' | 'receipt_price_variance_pct' | 'pin_max_attempts'
  | 'pin_lock_minutes' | 'reservation_hours' | 'loyalty_earn_per_vnd' | 'loyalty_redeem_vnd_per_point' | 'loyalty_redeem_max_pct'
  | 'voucher_max_per_phone_per_day' | 'zalo_paid_wait_seconds'

/** /settings (OWNER). GET /settings + PATCH /settings (chỉ gửi khóa đã đổi); khóa bí mật trả `***`. */
export function SettingsPage() {
  const [tab, setTab] = useState<Tab>('shop')
  const q = useQuery({ queryKey: ['settings'], queryFn: () => unwrap(api.GET('/settings')) })
  return (
    <div>
      <PageHeader title="Cài đặt" />
      <Tabs tabs={[...TABS]} value={tab} onChange={setTab} label="Nhóm cài đặt" />
      {tab === 'menu' ? <MenuTab hidden={q.data?.menu_hidden} /> : tab === 'outbox' ? <OutboxTab /> : tab === 'users' ? <UsersTab pinMax={q.data?.pin_max_attempts ?? 5} lockMin={q.data?.pin_lock_minutes ?? 15} /> : tab === 'labels' ? <LabelsAdmin /> : tab === 'einvoice' ? (q.data ? <EinvoiceSettingsTab key={JSON.stringify(q.data.einvoice_mode)} settings={q.data} /> : <Spinner />) : tab === 'printers' ? <PrintersTab flags={q.data?.feature_flags} shopName={q.data?.shop_name} /> : q.error ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : !q.data ? (
        <Spinner />
      ) : (
        <Section key={tab} tab={tab} settings={q.data} />
      )}
    </div>
  )
}

function Section({ tab, settings }: { tab: Exclude<Tab, 'users' | 'printers' | 'labels' | 'outbox' | 'menu' | 'einvoice'>; settings: Settings }) {
  const qc = useQueryClient()
  const [draft, setDraft] = useState<Settings>(structuredClone(settings))
  const [saved, setSaved] = useState(false)
  const save = useMutation({
    mutationFn: () => unwrap(api.PATCH('/settings', { body: changedKeys(settings, draft) as Settings })),
    onSuccess: (s) => {
      setSaved(true)
      qc.setQueryData(['settings'], s)
      setBrand(s.brand_color) // áp màu mới ngay trên POS; storefront nhận sau lần build kế tiếp hoặc khi khách tải lại
    },
  })
  const set = (p: Partial<Settings>) => {
    setSaved(false)
    setDraft((d) => ({ ...d, ...p }))
  }
  const num = (k: NumKey, label: string, hint?: string) => (
    <TextField label={label} hint={hint} inputMode="numeric" value={String(draft[k])} onChange={(e) => set({ [k]: toNum(e.target.value) })} />
  )
  const flags = draft.feature_flags ?? {}
  const setFlag = (k: keyof NonNullable<Settings['feature_flags']>, v: boolean) => set({ feature_flags: { ...flags, [k]: v } })
  const bankNo = draft['bank.account_no'] ?? ''
  let body: ReactNode
  if (tab === 'shop')
    body = (
      <FormGrid>
        <TextField label="Tên shop" required value={draft.shop_name ?? ''} onChange={(e) => set({ shop_name: e.target.value })} />
        <TextField label="Điện thoại" inputMode="tel" value={draft.shop_phone ?? ''} onChange={(e) => set({ shop_phone: e.target.value })} />
        <TextField label="Địa chỉ" full value={draft.shop_address ?? ''} onChange={(e) => set({ shop_address: e.target.value })} />
        <BrandColorField value={draft.brand_color} onChange={(v) => set({ brand_color: v })} />
      </FormGrid>
    )
  else if (tab === 'bank')
    body = (
      <FormGrid>
        <SelectField label="Ngân hàng" value={draft['bank.bin'] ?? ''} onChange={(e) => set({ 'bank.bin': e.target.value })}>
          {!BANKS.some((b) => b.bin === draft['bank.bin']) && <option value={draft['bank.bin'] ?? ''}>{draft['bank.bin'] || '— Chọn ngân hàng —'}</option>}
          {BANKS.map((b) => <option key={b.bin} value={b.bin}>{b.name} ({b.bin})</option>)}
        </SelectField>
        <TextField label="Số tài khoản" required inputMode="numeric" value={bankNo} error={bankNo && !/^\d{6,20}$/.test(bankNo) ? 'Số tài khoản gồm 6–20 chữ số' : undefined} onChange={(e) => set({ 'bank.account_no': e.target.value.replace(/\D/g, '') })} />
        <TextField label="Tên chủ tài khoản (không dấu, IN HOA)" full required value={draft['bank.account_name'] ?? ''} onChange={(e) => set({ 'bank.account_name': e.target.value.toUpperCase() })} />
        <p className="m-0 text-sm text-muted sm:col-span-full">Mã VietQR hiển thị khi thanh toán chuyển khoản dùng thông tin này. Webhook SePay/Casso đối soát theo nội dung chuyển khoản.</p>
      </FormGrid>
    )
  else if (tab === 'notify')
    body = (
      <FormGrid>
        <TextField label="Token Zalo Bot (chỉ ghi)" type="password" autoComplete="off" value={draft.notify_zalo_bot_token ?? ''} onFocus={(e) => { if (e.target.value === SECRET_MASK) set({ notify_zalo_bot_token: '' }) }} onChange={(e) => set({ notify_zalo_bot_token: e.target.value })} hint="Giá trị đã lưu hiển thị ***" />
        {num('zalo_paid_wait_seconds', 'Chờ tiền về trước khi báo Zalo (giây)', 'Đơn web chuyển khoản: chờ N giây; trả kịp thì chỉ gửi 1 tin ĐƠN MỚI – ĐÃ THANH TOÁN, quá hạn gửi tin CHƯA nhận rồi thêm 1 tin khi tiền về. Mặc định 30; 0 = gửi ngay')}
        <TextField label="Giờ gửi báo cáo ngày (HH:mm)" placeholder="21:00" value={draft.daily_report_time ?? ''} error={draft.daily_report_time && !/^([01]\d|2[0-3]):[0-5]\d$/.test(draft.daily_report_time) ? 'Định dạng HH:mm' : undefined} onChange={(e) => set({ daily_report_time: e.target.value })} />
        <SelectField label="Nhà cung cấp OCR" value={draft.ocr_provider ?? 'gemini'} onChange={(e) => set({ ocr_provider: e.target.value as NonNullable<Settings['ocr_provider']> })}>
          <option value="gemini">Gemini</option>
          <option value="anthropic">Anthropic</option>
          <option value="openai_compat">Tương thích OpenAI</option>
        </SelectField>
        <TextField label="Model OCR" placeholder="gemini-3.1-flash-lite" value={draft.ocr_model ?? ''} onChange={(e) => set({ ocr_model: e.target.value.trim() })} hint="Bỏ trống = model mặc định của nhà cung cấp (Gemini: gemini-3.1-flash-lite). Đổi khi Google ngừng model cũ." />
        <TextField label="Khóa API OCR (chỉ ghi)" type="password" autoComplete="off" value={draft.ocr_api_key ?? ''} onFocus={(e) => { if (e.target.value === SECRET_MASK) set({ ocr_api_key: '' }) }} onChange={(e) => set({ ocr_api_key: e.target.value })} />
        <p className="m-0 text-sm text-muted sm:col-span-full">Thông báo được xếp hàng (outbox) và gửi nền, không làm chậm bán hàng.</p>
      </FormGrid>
    )
  else if (tab === 'limits')
    body = (
      <FormGrid cols={3}>
        {num('staff_max_discount_pct', 'Giảm giá tối đa của nhân viên (%)', 'Mặc định 5%. Vượt mức cần PIN chủ shop.')}
        {num('return_window_days', 'Số ngày cho đổi trả', 'Mặc định 30 ngày')}
        {num('ocr_daily_limit', 'Giới hạn ảnh OCR nhập hàng / ngày')}
        {num('receipt_price_variance_pct', 'Ngưỡng lệch giá nhập (%)', 'Cảnh báo khi giá nhập lệch so với lần trước')}
        {num('pin_max_attempts', 'Số lần nhập sai PIN tối đa', 'Tối thiểu 3')}
        {num('pin_lock_minutes', 'Thời gian khóa sau khi sai (phút)')}
        {num('reservation_hours', 'Giữ hàng đơn web chưa thanh toán (giờ)')}
        {num('voucher_max_per_phone_per_day', 'Số mã giảm giá / khách / ngày', 'Tính theo SĐT, giờ Việt Nam. Mặc định 1; 0 = không giới hạn')}
      </FormGrid>
    )
  else if (tab === 'loyalty')
    body = (
      <FormGrid>
        <TextField label="Chi tiêu để được 1 điểm (VND)" inputMode="numeric" value={String(draft.loyalty_earn_per_vnd)} onChange={(e) => set({ loyalty_earn_per_vnd: toNum(e.target.value) })} hint={`Ví dụ đơn 1.000.000đ ≈ ${draft.loyalty_earn_per_vnd > 0 ? Math.floor(1_000_000 / draft.loyalty_earn_per_vnd) : 0} điểm`} />
        <TextField label="Giá trị 1 điểm khi đổi (VND)" inputMode="numeric" value={String(draft.loyalty_redeem_vnd_per_point)} onChange={(e) => set({ loyalty_redeem_vnd_per_point: toNum(e.target.value) })} hint={formatVND(draft.loyalty_redeem_vnd_per_point, true)} />
        {num('loyalty_redeem_max_pct', 'Đổi điểm tối đa (% giá trị đơn)')}
        <p className="m-0 text-sm text-muted sm:col-span-full">Hạng thành viên và hệ số tích điểm do hệ thống quản lý (BR-14); chưa chỉnh được ở đây.</p>
      </FormGrid>
    )
  else
    body = (
      <div className="flex flex-col">
        <Toggle label="Voucher" hint="Cho phép mã giảm giá ở POS và web" checked={!!flags.voucher} onChange={(v) => setFlag('voucher', v)} />
        <Toggle label="Flash sale" hint="Chương trình giới hạn suất, theo giờ" checked={!!flags.flash_sale} onChange={(v) => setFlag('flash_sale', v)} />
        <Toggle label="Đổi điểm trên web" hint="Khách tự dùng điểm khi đặt hàng online" checked={!!flags.web_redeem} onChange={(v) => setFlag('web_redeem', v)} />
        <Toggle label="OCR phiếu nhập (ocr_receipt)" hint="Chụp ảnh phiếu nhập để tự điền dòng hàng" checked={!!flags.ocr_receipt} onChange={(v) => setFlag('ocr_receipt', v)} />
        <Toggle label="In Bluetooth BLE (print_ble)" hint="Web Bluetooth — cần Chrome/Android" checked={!!flags.print_ble} onChange={(v) => setFlag('print_ble', v)} />
        <Toggle label="In qua RawBT (print_rawbt)" hint="Ứng dụng RawBT trên Android" checked={!!flags.print_rawbt} onChange={(v) => setFlag('print_rawbt', v)} />
      </div>
    )

  const invalid = (tab === 'bank' && !/^\d{6,20}$/.test(bankNo)) || (tab === 'shop' && !(draft.shop_name ?? '').trim())
  const fieldErr = save.error instanceof ApiError ? Object.values(save.error.fieldErrors).join('; ') : ''
  return (
    <Card>
      <CardHeader title={TABS.find((t) => t.key === tab)?.label} />
      <form onSubmit={(e) => { e.preventDefault(); save.mutate() }} className="flex flex-col gap-4">
        {body}
        {save.error && <Notice tone="error">{fieldErr || errMsg(save.error)}</Notice>}
        {saved && <Notice tone="ok">Đã lưu cài đặt</Notice>}
        <div><Button type="submit" loading={save.isPending} disabled={invalid}>Lưu</Button></div>
      </form>
    </Card>
  )
}

/** Chọn 1 màu chủ đạo cho cả storefront và POS/quản trị (settings.brand_color; rỗng = đỏ logo). */
function BrandColorField({ value, onChange }: { value: string | undefined; onChange: (v: string) => void }) {
  const cur = isBrandHex(value) ? value : DEFAULT_BRAND
  const p = brandPalette(cur)
  return (
    <fieldset className="m-0 flex flex-col gap-2 border-0 p-0 sm:col-span-full" data-testid="brand-color">
      <legend className="mb-1 p-0 text-sm font-medium">Màu chủ đạo (dùng chung cho website bán hàng và POS)</legend>
      <div className="flex flex-wrap items-center gap-2">
        {BRAND_PRESETS.map((c) => (
          <button
            key={c.hex}
            type="button"
            aria-label={c.name}
            aria-pressed={cur.toLowerCase() === c.hex}
            title={c.name}
            onClick={() => onChange(c.hex)}
            className="size-11 rounded-full border-2 border-white shadow outline-offset-2 aria-pressed:outline-2 aria-pressed:outline-ink"
            style={{ background: c.hex }}
          />
        ))}
        <label className="ml-2 inline-flex min-h-11 items-center gap-2 text-sm">
          Màu khác
          <input type="color" aria-label="Chọn màu tùy ý" value={cur} onChange={(e) => onChange(e.target.value)} className="h-11 w-14 cursor-pointer rounded border border-line bg-white p-1" />
        </label>
        <button type="button" onClick={() => onChange('')} className="min-h-11 px-2 text-sm underline">Về màu logo</button>
      </div>
      <div className="flex flex-wrap items-center gap-2 text-sm" aria-hidden="true">
        <span className="rounded-lg px-3 py-2 font-semibold text-white" style={{ background: p['700'] }}>Nút mẫu</span>
        <span className="rounded-lg px-3 py-2 font-semibold" style={{ background: p['50'], color: p['800'] }}>Nhãn mẫu</span>
        <span className="font-semibold" style={{ color: p['700'] }}>{cur}</span>
      </div>
      <p className="m-0 text-sm text-muted">Màu được tự điều chỉnh để chữ trắng trên nút luôn đọc rõ. Bấm Lưu để áp dụng; website cập nhật sau lần build kế tiếp (hoặc khi khách tải lại trang).</p>
    </fieldset>
  )
}
