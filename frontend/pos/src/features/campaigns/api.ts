import { createCampaignApi } from '@symai/api'
import { api } from '../../lib/api'
import { useAuth } from '../../auth/store'
import { env } from '../../lib/env'

export const campaignApi = createCampaignApi(api)

export const campaignKeys = {
  all: ['admin', 'campaigns'] as const,
  one: (id: number) => ['admin', 'campaigns', id] as const,
  stats: (id: number) => ['admin', 'campaigns', id, 'stats'] as const,
  numbers: (id: number, search: string) => ['admin', 'campaigns', id, 'numbers', search] as const,
  spins: (id: number, phone: string) => ['admin', 'campaigns', id, 'spins', phone] as const,
}

/** Tải CSV số đã cấp (OWNER, có SĐT thật) bằng bearer hiện tại rồi lưu file. */
export async function downloadNumbersCsv(id: number, filename: string): Promise<void> {
  const token = useAuth.getState().token
  const res = await fetch(`${env.apiBase}/admin/campaigns/${id}/numbers.csv`, { headers: token ? { Authorization: `Bearer ${token}` } : {}, credentials: 'include' })
  if (!res.ok) throw new Error(res.status === 403 ? 'Chỉ chủ shop được xuất CSV' : 'Không xuất được CSV')
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.append(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
}
