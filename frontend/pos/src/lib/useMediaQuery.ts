import { useSyncExternalStore } from 'react'

/** Breakpoint Tailwind (wireframes: sm 640 / md 768 / lg 1024 / xl 1280). */
export const BP = { sm: 640, md: 768, lg: 1024, xl: 1280 } as const

export function useMediaQuery(query: string): boolean {
  return useSyncExternalStore(
    (cb) => {
      const mql = window.matchMedia(query)
      mql.addEventListener('change', cb)
      return () => mql.removeEventListener('change', cb)
    },
    () => window.matchMedia(query).matches,
    () => false,
  )
}

/** true khi viewport ≥ breakpoint. */
export function useMinWidth(bp: keyof typeof BP): boolean {
  return useMediaQuery(`(min-width: ${BP[bp]}px)`)
}
