import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig(({ mode }) => ({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      registerType: 'prompt',
      // Bản mock dùng service worker của MSW → tắt PWA SW để không đụng nhau.
      disable: mode === 'mock',
      includeAssets: ['favicon.svg', 'favicon.ico', 'apple-touch-icon.png', 'logo-160.webp', 'receipt-logo.png'],
      manifest: {
        name: 'Sỹ Mai Shop — Bán hàng & Quản lý',
        short_name: 'Sỹ Mai POS',
        lang: 'vi',
        start_url: '/',
        display: 'standalone',
        background_color: '#f7f4f6',
        theme_color: '#d92b2d',
        icons: [
          { src: 'pwa-192.png', sizes: '192x192', type: 'image/png' },
          { src: 'pwa-512.png', sizes: '512x512', type: 'image/png' },
          { src: 'pwa-512-maskable.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        navigateFallback: '/index.html',
        importScripts: ['push-sw.js'], // handler push/notificationclick (public/push-sw.js)
        // Không cache API: dữ liệu kho/tiền luôn lấy mới.
        navigateFallbackDenylist: [/^\/v1\//],
        globPatterns: ['**/*.{js,css,html,svg,png,woff2}'],
      },
    }),
  ],
  server: {
    port: 5173,
    proxy: {
      // Cùng origin với cookie refresh_token (Path=/v1/auth, SameSite=Strict).
      '/v1': { target: process.env.VITE_API_PROXY ?? 'http://localhost:8080', changeOrigin: true },
    },
  },
  preview: { port: 4173 },
}))
