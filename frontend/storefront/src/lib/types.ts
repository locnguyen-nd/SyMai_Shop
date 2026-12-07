import type { Schemas } from '@symai/api'

/** StoreProduct đã chuẩn hoá (schema OpenAPI để mọi field optional). */
export interface StoreUnit {
  unit_id: number
  name: string
  price: number
  compare_at_price: number | null
  in_stock: boolean
}
export type LabelColor = 'mint' | 'brand' | 'amber' | 'rose' | 'sky' | 'violet' | 'slate'
export interface Label {
  code: string
  name: string
  description: string | null
  icon_key: string
  color_key: LabelColor
}
/** Có khi SP đang flash; đồng hồ tính theo server_now (tránh lệch đồng hồ máy khách). */
export interface Flash {
  ends_at: string
  sold_qty: number
  qty_limit: number
  server_now: string
}
export interface Product {
  slug: string
  name: string
  brand: string
  size_label: string | null
  age_ranges: string[]
  tags: string[]
  image: string
  images: string[]
  description: string | null
  units: StoreUnit[]
  far_expiry_label: string | null
  labels: Label[]
  flash: Flash | null
}
export interface Facets {
  brands: { slug: string; name: string; count: number }[]
  sizes: string[]
}
export type StoreOrderResult = {
  code: string
  total: number
  status: string
  vietqr: Schemas['VietQR'] | null
  zalo_link: string
  messenger_link: string
}
