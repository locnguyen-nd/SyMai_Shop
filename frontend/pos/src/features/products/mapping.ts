import type { Schemas } from '@symai/api'
import { newKey, parseIntStrict, type ProductDraft } from './units'

type Product = Schemas['Product']
type ProductInput = Schemas['ProductInput']

export function productToDraft(p: Product): ProductDraft {
  const units = [...(p.units ?? [])].sort((a, b) => (a.factor ?? 0) - (b.factor ?? 0))
  return {
    sku: p.sku ?? '',
    name: p.name ?? '',
    brandId: p.brand?.id ? String(p.brand.id) : '',
    categoryId: p.category?.id ? String(p.category.id) : '',
    sizeLabel: p.size_label ?? '',
    baseUnitName: p.base_unit_name ?? '',
    description: (p as Product & { description?: string }).description ?? '',
    minStock: String(p.min_stock ?? 0),
    trackExpiry: p.track_expiry ?? true,
    ageRanges: [...(p.age_ranges ?? [])],
    tags: [...(p.tags ?? [])],
    units: units.map((u) => ({
      key: newKey(),
      id: u.id,
      name: u.name ?? '',
      factor: String(u.factor ?? ''),
      price: String(u.price ?? ''),
      webPrice: u.web_price == null ? '' : String(u.web_price),
      barcodes: [...(u.barcodes ?? [])],
      isBase: !!u.is_base,
    })),
  }
}

/** Gọi sau validateProduct (các chuỗi số đã hợp lệ). Đơn vị gốc luôn mang tên base_unit_name, factor 1. */
export function draftToInput(d: ProductDraft): ProductInput {
  const base = d.baseUnitName.trim()
  return {
    sku: d.sku.trim(),
    name: d.name.trim(),
    ...(d.brandId ? { brand_id: Number(d.brandId) } : {}),
    ...(d.categoryId ? { category_id: Number(d.categoryId) } : {}),
    age_ranges: d.ageRanges,
    size_label: d.sizeLabel.trim(),
    base_unit_name: base,
    description: d.description.trim(),
    tags: d.tags,
    min_stock: parseIntStrict(d.minStock) ?? 0,
    track_expiry: d.trackExpiry,
    units: d.units.map((u) => {
      const web = parseIntStrict(u.webPrice)
      return {
        ...(u.id ? { id: u.id } : {}),
        name: u.isBase ? base : u.name.trim(),
        factor: u.isBase ? 1 : (parseIntStrict(u.factor) ?? 1),
        is_base: u.isBase,
        price: parseIntStrict(u.price) ?? 0,
        ...(web !== null ? { web_price: web } : {}),
        barcodes: u.barcodes,
      }
    }),
  }
}
