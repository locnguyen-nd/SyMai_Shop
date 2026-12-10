import { expect, test } from '@playwright/test'
import { noHScroll } from './helpers'

test.describe('Storefront: banner, menu, hãng, so sánh, đặt hàng', () => {
  test('trang chủ có carousel chương trình, banner có ảnh', async ({ page }) => {
    await page.goto('/')
    const c = page.getByTestId('promo-carousel')
    await expect(c).toBeVisible()
    expect(await c.locator('[data-slide]').count()).toBeGreaterThanOrEqual(1)
    await expect(c.locator('[data-slide] img').first()).toBeVisible()
    await noHScroll(page)
  })

  test('danh mục: chỉ 1 ô tìm kiếm, không còn chữ "gõ không dấu"', async ({ page }) => {
    await page.goto('/danh-muc')
    await expect(page.getByRole('searchbox')).toHaveCount(1)
    await expect(page.getByPlaceholder('Tìm sữa, bỉm…')).toBeVisible()
    await expect(page.getByText('gõ không dấu')).toHaveCount(0)
  })

  test('hãng: tối đa 7, nút Xem thêm mở hết', async ({ page }) => {
    await page.goto('/danh-muc')
    if (await page.getByRole('button', { name: /^Bộ lọc/ }).isVisible()) await page.getByRole('button', { name: /^Bộ lọc/ }).click()
    const box = page.getByRole('group', { name: 'Hãng' }).or(page.locator('fieldset', { hasText: 'Hãng' }).first())
    const boxes = box.getByRole('checkbox')
    const more = box.getByRole('button', { name: /Xem thêm/ })
    if (await more.count()) {
      expect(await boxes.count()).toBe(7)
      await more.click()
      expect(await boxes.count()).toBeGreaterThan(7)
    } else {
      expect(await boxes.count()).toBeLessThanOrEqual(7)
    }
  })

  test('so sánh: thêm 2 SP, bảng so sánh, tối đa 3', async ({ page }) => {
    await page.goto('/danh-muc')
    const toggles = page.getByTestId('compare-toggle')
    // island hydrate lười (client:visible): bấm lại tới khi nút ghi nhận
    const press = (i: number) =>
      expect(async () => {
        await toggles.nth(i).click()
        await expect(toggles.nth(i)).toHaveAttribute('aria-pressed', 'true', { timeout: 1000 })
      }).toPass()
    await press(0)
    await press(1)
    await expect(page.getByTestId('compare-bar')).toContainText('2/3')
    await press(2)
    await toggles.nth(3).click()
    await expect(page.getByTestId('compare-bar')).toContainText('3/3')
    await page.goto('/so-sanh')
    await expect(page.getByTestId('compare-table').locator('thead th')).toHaveCount(4)
    await noHScroll(page)
  })

  test('trang đặt hàng: ảnh sản phẩm, khu ưu đãi, tổng cộng', async ({ page }) => {
    await page.goto('/san-pham/' + (await (await page.request.get('/catalog/index.json')).json())[0].s)
    await page.getByRole('button', { name: 'Thêm vào giỏ' }).click()
    await page.goto('/gio-hang')
    await expect(page.getByRole('list', { name: 'Giỏ hàng' }).locator('img').first()).toBeVisible()
    await expect(page.getByTestId('checkout-offers')).toBeVisible()
    await expect(page.getByTestId('total')).toBeVisible()
    await noHScroll(page)
  })
})
