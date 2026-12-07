import type { APIRoute } from 'astro'
import { fetchCatalog } from '../../lib/data'
import { buildIndex } from '../../lib/catalog'

/** /catalog/index.json: chỉ mục tìm kiếm gọn, tải lười ở trang danh mục khi khách lọc/tìm. */
export const GET: APIRoute = async () => {
  const { items } = await fetchCatalog()
  return new Response(JSON.stringify(buildIndex(items)), { headers: { 'Content-Type': 'application/json' } })
}
