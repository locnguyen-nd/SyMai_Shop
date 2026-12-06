import { defineConfig } from 'astro/config'
import react from '@astrojs/react'
import sitemap from '@astrojs/sitemap'
import tailwindcss from '@tailwindcss/vite'

// Storefront SSG (ADR-11): HTML dựng sẵn, React islands cho giỏ/lọc/checkout.
export default defineConfig({
  site: 'https://shop.symaishop.vn',
  output: 'static',
  trailingSlash: 'never',
  build: { format: 'file' },
  integrations: [
    react(),
    // Trang giỏ/đặt hàng/tra cứu là trang người dùng, không đưa vào sitemap.
    sitemap({ filter: (page) => !/\/(gio-hang|dat-hang-thanh-cong|tra-cuu-don|diem-cua-toi)$/.test(page) }),
  ],
  vite: { plugins: [tailwindcss()] },
  server: { port: 4329 },
})
