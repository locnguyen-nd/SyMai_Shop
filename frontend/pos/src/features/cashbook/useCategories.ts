import { useQuery } from '@tanstack/react-query'
import { listOf } from '../../lib/listOf'
import { call } from '../admin/http'
import type { CashCategory } from './types'

export function useCategories() {
  return useQuery({ queryKey: ['cash', 'categories'], queryFn: async () => listOf(await call<CashCategory[] | { items: CashCategory[] }>('GET', '/cash/categories')) })
}
