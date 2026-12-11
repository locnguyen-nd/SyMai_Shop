import { FormGrid, TextField } from '../../components/Field'
import { isTaxCode } from './api'

export interface BuyerDraft { name: string; tax_code: string; address: string; email: string }
export const EMPTY_BUYER: BuyerDraft = { name: '', tax_code: '', address: '', email: '' }

/** Lỗi theo trường; rỗng = hợp lệ. MST để trống được (bán cho người tiêu dùng). */
export function buyerErrors(b: BuyerDraft): Partial<Record<keyof BuyerDraft, string>> {
  const e: Partial<Record<keyof BuyerDraft, string>> = {}
  if (b.tax_code.trim() && !isTaxCode(b.tax_code)) e.tax_code = 'MST gồm 10 hoặc 13 chữ số'
  if (b.tax_code.trim() && !b.name.trim()) e.name = 'Nhập tên đơn vị khi có MST'
  if (b.email.trim() && !/^\S+@\S+\.\S+$/.test(b.email.trim())) e.email = 'Email chưa đúng'
  return e
}

/** Thông tin người mua. Để trống = "Bán cho người tiêu dùng". */
export function BuyerFields({ value, onChange, disabled }: { value: BuyerDraft; onChange: (b: BuyerDraft) => void; disabled?: boolean }) {
  const err = buyerErrors(value)
  const set = (p: Partial<BuyerDraft>) => onChange({ ...value, ...p })
  return (
    <FormGrid>
      <TextField label="Mã số thuế" inputMode="numeric" maxLength={13} disabled={disabled} value={value.tax_code} error={err.tax_code} onChange={(e) => set({ tax_code: e.target.value.replace(/\D/g, '') })} hint="Để trống nếu khách không lấy hóa đơn công ty" />
      <TextField label="Tên đơn vị / người mua" disabled={disabled} value={value.name} error={err.name} onChange={(e) => set({ name: e.target.value })} />
      <TextField label="Địa chỉ" full disabled={disabled} value={value.address} onChange={(e) => set({ address: e.target.value })} />
      <TextField label="Email nhận hóa đơn" type="email" disabled={disabled} value={value.email} error={err.email} onChange={(e) => set({ email: e.target.value })} />
    </FormGrid>
  )
}
