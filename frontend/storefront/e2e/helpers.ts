import { expect, type Page } from '@playwright/test'

export async function noHScroll(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow, 'trang không được cuộn ngang').toBeLessThanOrEqual(0)
}

/** M-03: mọi điều khiển nhìn thấy cao ≥ 44px (radio/checkbox gốc được bao bởi <label> ≥ 44px). */
export async function expectTouchTargets(page: Page) {
  const small = await page.evaluate(() => {
    const out: string[] = []
    const sel = 'a, button, select, input:not([type=radio]):not([type=checkbox]):not([type=hidden])'
    document.querySelectorAll<HTMLElement>(sel).forEach((el) => {
      if (el.closest('.sr-only')) return
      const r = el.getBoundingClientRect()
      const cs = getComputedStyle(el)
      if (r.width === 0 || r.height === 0 || cs.visibility === 'hidden' || cs.display === 'none') return
      if (r.height < 43.5) out.push(`${el.tagName} "${(el.textContent ?? '').trim().slice(0, 30)}" ${Math.round(r.width)}x${Math.round(r.height)}`)
    })
    return out
  })
  expect(small, 'vùng chạm < 44px').toEqual([])
}

