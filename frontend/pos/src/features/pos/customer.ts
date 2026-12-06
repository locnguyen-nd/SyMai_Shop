import type { Schemas } from '@symai/api'
import type { CartCustomer } from './cartStore'

export function toCartCustomer(c: Schemas['Customer']): CartCustomer {
  return {
    id: c.id ?? 0,
    code: c.code,
    name: c.name ?? '',
    phone: c.phone ?? '',
    debt_balance: c.debt_balance ?? 0,
    debt_limit: c.debt_limit ?? 0,
  }
}
