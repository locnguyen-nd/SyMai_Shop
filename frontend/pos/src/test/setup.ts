import '@testing-library/jest-dom/vitest'
import { afterAll, afterEach, beforeAll } from 'vitest'
import { cleanup } from '@testing-library/react'
import { server } from '@symai/api/mock/node'

// jsdom không có matchMedia → mặc định viewport desktop (≥ mọi breakpoint), test tự ghi đè khi cần.
let width = 1366
export function setViewportWidth(w: number) {
  width = w
}
Object.defineProperty(window, 'matchMedia', {
  writable: true,
  value: (query: string) => {
    const m = query.match(/min-width:\s*(\d+)px/)
    return {
      matches: m ? width >= Number(m[1]) : false,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    }
  },
})

beforeAll(() => server.listen({ onUnhandledFrame: 'error' }))
afterEach(() => {
  cleanup()
  server.resetHandlers()
  localStorage.clear()
})
afterAll(() => server.close())
