import type { APIRoute } from 'astro'
import { fetchCatalog } from '../../lib/data'
import { SHARD_SIZE } from '../../lib/catalog'

/** /catalog/{n}.json: dữ liệu thẻ đầy đủ của SHARD_SIZE sản phẩm (theo thứ tự phổ biến). */
export async function getStaticPaths() {
  const { items } = await fetchCatalog()
  const n = Math.max(1, Math.ceil(items.length / SHARD_SIZE))
  return Array.from({ length: n }, (_, i) => ({ params: { shard: String(i) }, props: { rows: items.slice(i * SHARD_SIZE, (i + 1) * SHARD_SIZE) } }))
}
export const GET: APIRoute = ({ props }) => new Response(JSON.stringify(props.rows), { headers: { 'Content-Type': 'application/json' } })
