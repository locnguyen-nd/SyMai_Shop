import { describe, expect, it, vi } from 'vitest'
import { fitWithin, resizeToWebp, type ImageSource } from './image'

describe('fitWithin', () => {
  it('thu nhỏ theo cạnh dài, giữ tỉ lệ', () => {
    expect(fitWithin(2400, 1200, 1200)).toEqual({ width: 1200, height: 600 })
    expect(fitWithin(3000, 4000, 400)).toEqual({ width: 300, height: 400 })
  })
  it('không phóng to ảnh nhỏ', () => {
    expect(fitWithin(300, 200, 1200)).toEqual({ width: 300, height: 200 })
  })
  it('kích thước 0 → lỗi', () => {
    expect(() => fitWithin(0, 10, 400)).toThrow()
  })
})

function fakeCanvas(type = 'image/webp') {
  const c = {
    width: 0,
    height: 0,
    getContext: () => ({}),
    toBlob: (cb: (b: Blob | null) => void) => cb(new Blob(['x'], { type })),
  }
  return c as unknown as HTMLCanvasElement
}

describe('resizeToWebp', () => {
  const draw = vi.fn()
  const close = vi.fn()
  const load = async (): Promise<ImageSource> => ({ width: 3000, height: 1500, draw, close })

  it('vẽ đúng kích thước, trả WebP và giải phóng bitmap', async () => {
    const canvas = fakeCanvas()
    const out = await resizeToWebp(new Blob(['a'], { type: 'image/png' }), 1200, { load, makeCanvas: () => canvas })
    expect(out.type).toBe('image/webp')
    expect(canvas.width).toBe(1200)
    expect(canvas.height).toBe(600)
    expect(draw).toHaveBeenCalledWith(expect.anything(), 1200, 600)
    expect(close).toHaveBeenCalled()
  })
  it('trình duyệt không xuất được WebP → lỗi rõ ràng', async () => {
    await expect(
      resizeToWebp(new Blob(['a'], { type: 'image/png' }), 400, { load, makeCanvas: () => fakeCanvas('image/png') }),
    ).rejects.toThrow(/WebP/)
  })
  it('tệp không phải ảnh bị từ chối', async () => {
    await expect(resizeToWebp(new Blob(['a'], { type: 'text/plain' }), 400, { load })).rejects.toThrow(/không phải ảnh/)
  })
})
