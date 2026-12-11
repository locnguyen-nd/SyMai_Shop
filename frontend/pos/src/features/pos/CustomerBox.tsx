import { useEffect, useState, type RefObject } from 'react'
import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { api } from '../../lib/api'
import { formatVND } from '../../lib/format'
import { Button } from '../../components/Button'
import type { CartCustomer } from './cartStore'
import { toCartCustomer } from './customer'
import { QuickCustomerDialog } from './QuickCustomerDialog'

/** Chọn khách theo SĐT/tên (F4). Hiển thị nợ + hạn mức; khách lẻ (không SĐT) không ghi nợ được. */
export function CustomerBox({
  customer,
  onChange,
  inputRef,
}: {
  customer: CartCustomer | null
  onChange: (c: CartCustomer | null) => void
  inputRef: RefObject<HTMLInputElement>
}) {
  const [text, setText] = useState('')
  const [q, setQ] = useState('')
  const [adding, setAdding] = useState(false)
  useEffect(() => {
    const t = window.setTimeout(() => setQ(text.trim()), 200)
    return () => window.clearTimeout(t)
  }, [text])

  const res = useQuery({
    queryKey: ['pos-customers', q],
    queryFn: () => unwrap(api.GET('/customers', { params: { query: { q } } })),
    enabled: q.length >= 2 && !customer,
    staleTime: 15_000,
  })
  const items = q === text.trim() ? (res.data?.items ?? []) : []

  if (customer) {
    const overLimit = customer.debt_balance > customer.debt_limit
    return (
      <section aria-label="Khách hàng" className="flex items-center gap-3 rounded-xl border border-line bg-white p-3">
        <div className="min-w-0 flex-1 text-base">
          <b className="block truncate" data-testid="customer-name">{customer.name}</b>
          <span className="text-muted">{customer.phone || 'Chưa có SĐT'}</span>
          <span className={`ml-2 font-semibold ${customer.debt_balance > 0 ? (overLimit ? 'text-red-800' : 'text-amber-800') : 'text-muted'}`}>
            Nợ: {formatVND(customer.debt_balance)}
          </span>
          <span className="block text-muted">Hạn mức nợ {formatVND(customer.debt_limit)}</span>
        </div>
        <Button variant="secondary" onClick={() => onChange(null)} aria-label="Bỏ chọn khách">
          Đổi
        </Button>
      </section>
    )
  }

  return (
    <section aria-label="Khách hàng" className="relative rounded-xl border border-line bg-white p-3">
      <label htmlFor="pos-customer" className="mb-1 block text-base font-medium text-ink-2">Khách (F4) — khách lẻ nếu bỏ trống</label>
      <input
        id="pos-customer"
        ref={inputRef}
        type="text"
        inputMode="search"
        autoComplete="off"
        placeholder="SĐT hoặc tên khách"
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && items[0]) {
            e.preventDefault()
            onChange(toCartCustomer(items[0]))
            setText('')
          }
        }}
        className="min-h-11 w-full rounded-[10px] border border-line bg-white px-3 text-base focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
      />
      {items.length > 0 && (
        <ul role="listbox" aria-label="Kết quả khách hàng" className="absolute inset-x-3 z-30 mt-1 max-h-64 list-none overflow-y-auto rounded-xl border border-line bg-white p-1 shadow-lg">
          {items.map((c) => (
            <li key={c.id} role="option" aria-selected={false}>
              <button
                type="button"
                onClick={() => {
                  onChange(toCartCustomer(c))
                  setText('')
                }}
                className="flex min-h-12 w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-base hover:bg-brand-50"
              >
                <span className="min-w-0 flex-1">
                  <b className="block truncate">{c.name}</b>
                  <span className="text-muted">{c.phone}</span>
                </span>
                {(c.debt_balance ?? 0) > 0 && <span className="shrink-0 text-amber-800">Nợ {formatVND(c.debt_balance)}</span>}
              </button>
            </li>
          ))}
        </ul>
      )}
      {q.length >= 2 && q === text.trim() && res.isSuccess && items.length === 0 && (
        <p className="m-0 mt-1 flex flex-wrap items-center gap-2 text-base text-muted">
          Không tìm thấy khách "{q}"
          <Button variant="secondary" onClick={() => setAdding(true)}>+ Tạo khách mới</Button>
        </p>
      )}
      <QuickCustomerDialog
        open={adding}
        initialText={text}
        onClose={() => setAdding(false)}
        onCreated={(c) => {
          setAdding(false)
          onChange(toCartCustomer(c))
          setText('')
        }}
      />
    </section>
  )
}
