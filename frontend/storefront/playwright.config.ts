import { defineConfig } from '@playwright/test'

/**
 * 3 viewport bắt buộc (M-05). Chạy bản build mock (`astro build --mode mock` + preview) để không cần backend;
 * MSW service worker trả /v1/store/*. Có staging: đặt E2E_BASE_URL.
 */
const baseURL = process.env.E2E_BASE_URL ?? 'http://localhost:4330'

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  retries: process.env.CI ? 1 : 0,
  expect: { timeout: 15_000 },
  timeout: 60_000,
  reporter: process.env.CI ? 'github' : 'list',
  use: { baseURL, trace: 'off', locale: 'vi-VN', timezoneId: 'Asia/Ho_Chi_Minh', channel: process.env.PW_CHANNEL ?? 'msedge', serviceWorkers: 'allow' },
  projects: [
    { name: 'phone', use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 1 } },
    { name: 'tablet', use: { viewport: { width: 768, height: 1024 }, isMobile: true, hasTouch: true, deviceScaleFactor: 1 } },
    { name: 'desktop', use: { viewport: { width: 1366, height: 768 } } },
  ],
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : {
        command: 'pnpm exec astro build --mode mock && pnpm exec astro preview --port 4330',
        url: baseURL,
        reuseExistingServer: !process.env.CI,
        timeout: 240_000,
      },
})
