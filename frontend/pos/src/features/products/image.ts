/** Resize ảnh sản phẩm sang WebP ở client (400 + 1200) trước khi PUT lên presigned URL. */

export const IMAGE_SIZES = [400, 1200] as const
export const MAX_SOURCE_BYTES = 15 * 1024 * 1024

/** Cạnh dài nhất ≤ `size`, giữ tỉ lệ, không phóng to ảnh nhỏ hơn. */
export function fitWithin(width: number, height: number, size: number): { width: number; height: number } {
  if (width <= 0 || height <= 0) throw new Error('Kích thước ảnh không hợp lệ')
  const scale = Math.min(1, size / Math.max(width, height))
  return { width: Math.max(1, Math.round(width * scale)), height: Math.max(1, Math.round(height * scale)) }
}

export interface ImageSource {
  width: number
  height: number
  draw: (ctx: CanvasRenderingContext2D, w: number, h: number) => void
  close?: () => void
}

async function loadSource(file: Blob): Promise<ImageSource> {
  const bmp = await createImageBitmap(file)
  return {
    width: bmp.width,
    height: bmp.height,
    draw: (ctx, w, h) => ctx.drawImage(bmp, 0, 0, w, h),
    close: () => bmp.close(),
  }
}

/** Trả Blob image/webp có cạnh dài nhất ≤ size. `load`/`makeCanvas` cho phép thay khi test. */
export async function resizeToWebp(
  file: Blob,
  size: number,
  opts: { quality?: number; load?: (f: Blob) => Promise<ImageSource>; makeCanvas?: () => HTMLCanvasElement } = {},
): Promise<Blob> {
  if (file.size > MAX_SOURCE_BYTES) throw new Error('Ảnh quá lớn (tối đa 15 MB)')
  if (file.type && !file.type.startsWith('image/')) throw new Error('Tệp không phải ảnh')
  const src = await (opts.load ?? loadSource)(file)
  try {
    const { width, height } = fitWithin(src.width, src.height, size)
    const canvas = (opts.makeCanvas ?? (() => document.createElement('canvas')))()
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('Trình duyệt không hỗ trợ xử lý ảnh')
    src.draw(ctx, width, height)
    const blob = await new Promise<Blob | null>((res) => canvas.toBlob(res, 'image/webp', opts.quality ?? 0.85))
    if (!blob || blob.type !== 'image/webp') throw new Error('Trình duyệt không hỗ trợ xuất WebP')
    return blob
  } finally {
    src.close?.()
  }
}
