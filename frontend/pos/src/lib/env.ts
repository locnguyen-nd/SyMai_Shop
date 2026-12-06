export const env = {
  /** Gốc API; dev dùng proxy Vite `/v1` → backend :8080 để cookie refresh cùng origin. */
  apiBase: import.meta.env.VITE_API_BASE ?? '/v1',
  /** Bật MSW mock (chạy `pnpm dev:mock`). */
  mock: import.meta.env.MODE === 'mock' || import.meta.env.VITE_MOCK === 'true',
}
