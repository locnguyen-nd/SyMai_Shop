import { defineConfig } from 'astro/config'
import react from '@astrojs/react'
import sitemap from '@astrojs/sitemap'
import tailwindcss from '@tailwindcss/vite'
import { rmSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const isMock = process.argv.some((a, i, all) => a === 'mock' && all[i - 1] === '--mode') || process.argv.includes('--mode=mock')

/**
 * Bản production không được chứa MSW: `public/mockServiceWorker.js` chỉ để dev/e2e (`--mode mock`).
 * Xóa khỏi dist sau build; cảnh báo nếu build thật mà thiếu sitekey Turnstile (checkout sẽ bị backend từ chối).
 */
const stripMock = {
  name: 'strip-mock-sw',
  hooks: {
    'astro:build:done': ({ dir, logger }) => {
      if (!isMock) {
        rmSync(fileURLToPath(new URL('mockServiceWorker.js', dir)), { force: true })
        if (process.env.PUBLIC_API_URL && !process.env.PUBLIC_TURNSTILE_SITEKEY) {
          logger.warn('PUBLIC_API_URL đã đặt nhưng thiếu PUBLIC_TURNSTILE_SITEKEY: đặt hàng sẽ bị backend từ chối (C-07).')
        }
      }
    },
  },
}

// Storefront SSG (ADR-11): HTML dựng sẵn, React islands cho giỏ/lọc/checkout.
export default defineConfig({
  site: 'https://shop.symaishop.vn',
  output: 'static',
  trailingSlash: 'never',
  build: { format: 'file' },
  integrations: [
    react(),
    // Trang giỏ/đặt hàng/tra cứu là trang người dùng, không đưa vào sitemap.
    sitemap({
      filter: (page) => !/\/(gio-hang|dat-hang-thanh-cong|tra-cuu-don|diem-cua-toi)$/.test(page),
      lastmod: new Date(),
    }),
    stripMock,
  ],
  vite: { plugins: [tailwindcss()] },
  server: { port: 4329 },
})
