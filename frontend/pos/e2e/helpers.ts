import { expect, type Page, type TestInfo } from '@playwright/test'

/** Mật khẩu tài khoản demo trong MSW mock (packages/api/src/mock/data.ts). */
export const MOCK_PASSWORD = 'demo1234'

export async function login(page: Page, username: string, path = '/') {
  await page.goto(path)
  await page.getByLabel('Tên đăng nhập').fill(username)
  await page.getByLabel('Mật khẩu').fill(MOCK_PASSWORD)
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page).not.toHaveURL(/\/login/)
}

export type Viewport = 'phone' | 'tablet' | 'desktop'
export function viewportOf(info: TestInfo): Viewport {
  return info.project.name as Viewport
}

/** Mở menu đầy đủ: desktop dùng sidebar sẵn có; tablet/điện thoại mở drawer. */
export async function openMenu(page: Page, vp: Viewport) {
  if (vp === 'desktop') return page.getByRole('complementary').getByRole('navigation', { name: 'Menu quản trị' })
  if (vp === 'phone') await page.getByRole('navigation', { name: 'Điều hướng nhanh' }).getByRole('button', { name: 'Thêm' }).click()
  else await page.getByRole('button', { name: 'Mở menu' }).click()
  const dialog = page.getByRole('dialog', { name: 'Sỹ Mai Shop' })
  await expect(dialog).toBeVisible()
  return dialog.getByRole('navigation', { name: 'Menu quản trị' })
}

export async function expectNoHorizontalScroll(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow, 'trang không được cuộn ngang').toBeLessThanOrEqual(0)
}
