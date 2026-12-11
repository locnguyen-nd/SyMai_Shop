import { useEffect } from 'react'
import { BRAND_STORAGE_KEY, DEFAULT_BRAND, applyBrand, isBrandHex } from '@symai/ui'
import { env } from './env'

/** Lưu + áp màu chủ đạo ngay (dùng sau khi lưu Cài đặt, không cần tải lại trang). */
export function setBrand(hex: string | null | undefined) {
  try {
    if (isBrandHex(hex)) localStorage.setItem(BRAND_STORAGE_KEY, hex)
    else localStorage.removeItem(BRAND_STORAGE_KEY)
  } catch {
    /* localStorage bị chặn */
  }
  applyBrand(isBrandHex(hex) ? hex : DEFAULT_BRAND)
}

/** Màu chủ đạo: áp bản đã lưu ngay khi mở app (tránh nháy), rồi đồng bộ từ /settings/public (STAFF cũng đọc được). */
export function useBrandSync() {
  useEffect(() => {
    try {
      const cached = localStorage.getItem(BRAND_STORAGE_KEY)
      if (isBrandHex(cached)) applyBrand(cached)
    } catch {
      /* bỏ qua */
    }
    if (env.mock) return
    let alive = true
    fetch(`${env.apiBase}/settings/public`)
      .then((r) => (r.ok ? r.json() : null))
      .then((j: { brand_color?: string } | null) => {
        if (alive && j) setBrand(j.brand_color)
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])
}
