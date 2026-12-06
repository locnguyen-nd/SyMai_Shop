import { useQuery } from '@tanstack/react-query'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'

export type Customer = Schemas['Customer']
export type CustomerInput = Schemas['CustomerInput']
export type DebtEntry = { id: number; type: 'OPENING' | 'SALE_ON_CREDIT' | 'PAYMENT' | 'RETURN' | 'ADJUST'; amount: number; order_code: string | null; created_at: string }

type Raw = { response: Response; data?: unknown; error?: unknown }
// Spec thiếu GET/PUT /customers/{id} (Spec issue) → gọi qua client không kiểm kiểu đường dẫn.
const raw = api as unknown as Record<'GET' | 'PUT', (path: string, init?: unknown) => Promise<Raw>>

export const getCustomer = (id: number) => unwrap(raw.GET('/customers/{id}', { params: { path: { id } } }) as Promise<Raw & { data?: Customer }>)
export const updateCustomer = (id: number, body: CustomerInput) =>
  unwrap(raw.PUT('/customers/{id}', { params: { path: { id } }, body }) as Promise<Raw & { data?: Customer }>)

export const custKeys = { all: ['customers'] as const, one: (id: number) => ['customers', id] as const }

export const useCustomer = (id: number) => useQuery({ queryKey: custKeys.one(id), queryFn: () => getCustomer(id) })

/** Ánh xạ lỗi API → lỗi theo field của form khách. */
export function customerFieldErrors(e: unknown): Record<string, string> {
  const err = e as { code?: string; status?: number; fieldErrors?: Record<string, string>; message?: string }
  const out = { ...(err.fieldErrors ?? {}) }
  if (err.code === 'PHONE_EXISTS') out.phone = out.phone ?? 'SĐT này đã có khách khác'
  return out
}
