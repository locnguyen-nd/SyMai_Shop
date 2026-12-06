import type { Schemas } from '@symai/api'

/** StoreProduct đã chuẩn hoá (schema OpenAPI để mọi field optional). */
export interface StoreUnit {
  unit_id: number
  name: string
  price: number
  compare_at_price: number | null
  in_stock: boolean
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
