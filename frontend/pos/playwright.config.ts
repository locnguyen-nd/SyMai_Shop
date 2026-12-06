import { defineConfig } from '@playwright/test'

/**
 * M-05: 3 viewport bắt buộc. Chạy với MSW mock (`vite --mode mock`) để không phụ thuộc backend.
 * Khi có staging: đặt E2E_BASE_URL để chạy với API thật.
 */
const baseURL = process.env.E2E_BASE_URL ?? 'http://localhost:5179'

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  retries: process.env.CI ? 1 : 0,
  // Máy quầy/CI yếu: MSW + bootstrap refresh có thể > 5s ở lần tải đầu.
  expect: { timeout: 15_000 },
  timeout: 60_000,
  reporter: process.env.CI ? 'github' : 'list',
  // Máy dev Windows: dùng Edge có sẵn (không tải Chromium). CI: PW_CHANNEL=chromium.
  use: { baseURL, trace: 'off', locale: 'vi-VN', timezoneId: 'Asia/Ho_Chi_Minh', channel: process.env.PW_CHANNEL ?? 'msedge' },
  projects: [
    { name: 'phone', use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 1 } },
    { name: 'tablet', use: { viewport: { width: 768, height: 1024 }, isMobile: true, hasTouch: true, deviceScaleFactor: 1 } },
    { name: 'desktop', use: { viewport: { width: 1366, height: 768 } } },
  ],
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : { command: 'pnpm exec vite --mode mock --port 5179 --strictPort', url: baseURL, reuseExistingServer: !process.env.CI, timeout: 60_000 },
})
