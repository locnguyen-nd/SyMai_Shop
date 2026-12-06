import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { useAuth } from '../../auth/store'
import { can } from '../../auth/roles'
import { Button } from '../../components/Button'
import { FormGrid, TextField } from '../../components/Field'
import { custKeys, customerFieldErrors, updateCustomer, type Customer, type CustomerInput } from './api'

const digits = (v: string) => v.replace(/\D/g, '')

/** Form thêm/sửa khách. Hạn mức nợ chỉ OWNER chỉnh. PHONE_EXISTS → lỗi tại ô SĐT. */
export function CustomerForm({ customer, onDone, onCancel }: { customer?: Customer; onDone: (c: Customer) => void; onCancel: () => void }) {
  const qc = useQueryClient()
  const owner = can(useAuth((s) => s.user), 'settings')
  const [name, setName] = useState(customer?.name ?? '')
  const [phone, setPhone] = useState(customer?.phone ?? '')
  const [address, setAddress] = useState(customer?.address ?? '')
  const [limit, setLimit] = useState(String(customer?.debt_limit ?? 0))
  const [birthday, setBirthday] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})

  const save = useMutation({
    mutationFn: (body: CustomerInput) =>
      customer?.id ? updateCustomer(customer.id, body) : unwrap(api.POST('/customers', { body })).then((r) => r as unknown as Customer),
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: custKeys.all })
      onDone(c as Customer)
    },
    onError: (e) => {
      const fe = customerFieldErrors(e)
      setErrors(Object.keys(fe).length ? fe : { _form: e instanceof Error ? e.message : 'Không lưu được' })
    },
  })

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!name.trim()) errs.name = 'Nhập tên khách'
    if (!/^0\d{9}$/.test(phone)) errs.phone = 'SĐT gồm 10 số, bắt đầu bằng 0'
    setErrors(errs)
    if (Object.keys(errs).length) return
    save.mutate({
      name: name.trim(), phone, address: address.trim() || undefined,
      ...(owner ? { debt_limit: Number(limit) || 0 } : {}),
      ...(birthday ? { child_birthday: birthday } : {}),
    })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <h2 className="m-0 text-xl font-bold">{customer ? 'Sửa khách hàng' : 'Thêm khách hàng'}</h2>
      <FormGrid>
        <TextField label="Tên khách" required value={name} onChange={(e) => setName(e.target.value)} error={errors.name} autoComplete="off" />
        <TextField label="Số điện thoại" required inputMode="tel" maxLength={10} value={phone} onChange={(e) => setPhone(digits(e.target.value))} error={errors.phone} />
        <TextField label="Địa chỉ" full value={address} onChange={(e) => setAddress(e.target.value)} />
        <TextField
          label="Hạn mức nợ (đ)" inputMode="numeric" value={limit} disabled={!owner}
          hint={owner ? undefined : 'Chỉ chủ shop đổi hạn mức'} onChange={(e) => setLimit(digits(e.target.value))} error={errors.debt_limit}
        />
        <TextField label="Ngày sinh bé" type="date" value={birthday} onChange={(e) => setBirthday(e.target.value)} />
      </FormGrid>
      {errors._form && <p role="alert" className="m-0 text-red-700">{errors._form}</p>}
      <div className="flex gap-3">
        <Button variant="secondary" size="lg" className="flex-1" onClick={onCancel}>Hủy</Button>
        <Button type="submit" size="lg" className="flex-[2]" loading={save.isPending}>Lưu</Button>
      </div>
    </form>
  )
}
