import { describe, expect, it } from 'vitest'
import { bannerCategory, bannersFor } from './categoryBanners'

const A = { title: 'A', image_url: 'a.webp', link_url: '/danh-muc/sua-bot' }
const B = { title: 'B', image_url: 'b.webp', link_url: '/danh-muc?category=bim-ta' }
const C = { title: 'C', link_url: '/danh-muc/an-dam' }

describe('categoryBanners', () => {
  it('đọc slug từ link', () => {
    expect(bannerCategory('/danh-muc/sua-bot')).toBe('sua-bot')
    expect(bannerCategory('/danh-muc?category=bim-ta')).toBe('bim-ta')
    expect(bannerCategory('/khuyen-mai')).toBeNull()
    expect(bannerCategory(null)).toBeNull()
  })
  it('Tất cả: mọi banner có ảnh; có chọn: chỉ banner khớp', () => {
    expect(bannersFor([A, B, C], '')).toEqual([A, B])
    expect(bannersFor([A, B, C], 'bim-ta')).toEqual([B])
    expect(bannersFor([A, B, C], 'sua-nuoc')).toEqual([])
  })
})
