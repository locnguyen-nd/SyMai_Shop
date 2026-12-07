import type { Schemas } from '@symai/api'

export type ProductLabel = Schemas['ProductLabel']
export type ProductLabelInput = Schemas['ProductLabelInput']

/** Chuyển phần tử `from` tới vị trí `to` (không đổi mảng gốc; chỉ số ngoài khoảng → trả bản sao). */
export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  const out = [...list]
  if (from === to || from < 0 || from >= out.length || to < 0 || to >= out.length) return out
  const [x] = out.splice(from, 1)
  out.splice(to, 0, x)
  return out
}

/**
 * Ô kế tiếp trong lưới icon khi bấm phím mũi tên / Home / End (điều hướng bàn phím AC7).
 * Trả về chỉ số mới, không vòng lại ở rìa trên/dưới nhưng vòng ở rìa trái/phải theo hàng.
 */
export function nextGridIndex(index: number, key: string, cols: number, total: number): number {
  const last = total - 1
  switch (key) {
    case 'ArrowRight':
      return index >= last ? 0 : index + 1
    case 'ArrowLeft':
      return index <= 0 ? last : index - 1
    case 'ArrowDown':
      return Math.min(index + cols, last)
    case 'ArrowUp':
      return Math.max(index - cols, 0)
    case 'Home':
      return 0
    case 'End':
      return last
    default:
      return index
  }
}

/** "Date xa 12T" → "DATE_XA_12T" (A–Z, 0–9, _; tối đa 32 ký tự). */
export function codeFromName(name: string): string {
  return name
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/đ/gi, 'd')
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .slice(0, 32)
}

export interface LabelForm {
  code: string
  name: string
  description: string
  icon_key: string
  color_key: NonNullable<ProductLabelInput['color_key']>
  is_active: boolean
}

export const blankLabelForm = (): LabelForm => ({ code: '', name: '', description: '', icon_key: 'tag', color_key: 'brand', is_active: true })

export function labelToForm(l: ProductLabel): LabelForm {
  return { code: l.code ?? '', name: l.name ?? '', description: l.description ?? '', icon_key: l.icon_key ?? 'tag', color_key: l.color_key ?? 'brand', is_active: l.is_active ?? true }
}

export function validateLabelForm(f: LabelForm, isNew: boolean, existingCodes: readonly string[]): Record<string, string> {
  const e: Record<string, string> = {}
  if (!f.name.trim()) e.name = 'Nhập tên nhãn'
  else if (f.name.trim().length > 40) e.name = 'Tối đa 40 ký tự'
  if (isNew) {
    if (!/^[A-Z0-9_]{2,32}$/.test(f.code)) e.code = 'Mã gồm 2–32 ký tự A–Z, 0–9, _'
    else if (existingCodes.includes(f.code)) e.code = 'Mã đã tồn tại'
  }
  if (f.description.length > 120) e.description = 'Tối đa 120 ký tự'
  return e
}

export type DeleteMode = 'DISABLE' | 'DELETE'

/** Nhãn hệ thống không có nút xóa; nhãn đang gán SP thì mặc định "Tắt nhãn" (AC3). */
export function deletePlan(l: Pick<ProductLabel, 'is_system' | 'product_count'>): { canDelete: boolean; needsWarning: boolean; defaultMode: DeleteMode } {
  if (l.is_system) return { canDelete: false, needsWarning: false, defaultMode: 'DISABLE' }
  const n = l.product_count ?? 0
  return { canDelete: true, needsWarning: n > 0, defaultMode: n > 0 ? 'DISABLE' : 'DELETE' }
}

export const assignedMessage = (n: number, mode: 'ADD' | 'REMOVE') => (mode === 'ADD' ? `Đã gán cho ${n} sản phẩm` : `Đã gỡ khỏi ${n} sản phẩm`)

/** Mỗi sản phẩm tối đa 6 nhãn (spec). */
export const MAX_LABELS_PER_PRODUCT = 6

/** Chọn/bỏ nhãn trong form sản phẩm; trả `null` nếu vượt giới hạn. */
export function toggleLabelId(selected: readonly number[], id: number, autoCount: number): number[] | null {
  if (selected.includes(id)) return selected.filter((x) => x !== id)
  if (selected.length + autoCount + 1 > MAX_LABELS_PER_PRODUCT) return null
  return [...selected, id]
}

/** Spec dùng ProductLabelInput (code/name/icon_key bắt buộc) cho cả PATCH → luôn gửi đủ trường, ghi đè phần đổi. */
export function fullInput(l: ProductLabel, over: Partial<ProductLabelInput> = {}): ProductLabelInput {
  return { code: l.code ?? '', name: l.name ?? '', description: l.description ?? undefined, icon_key: l.icon_key ?? 'tag', color_key: l.color_key, is_active: l.is_active, ...over }
}
