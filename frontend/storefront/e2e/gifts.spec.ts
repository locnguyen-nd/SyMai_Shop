import { expect, test } from '@playwright/test'
import { noHScroll } from './helpers'

/**
 * P-02: tặng quà khi mua (mock). KM #1: mua 2 lon Meiji số 0 tặng 1 hộp sữa nước Meiji (nhân bội ≤ 3);
 * KM #2: đơn ≥ 1.000.000đ tặng 1 bịch Bobby (quota còn 1 → mua 4 lon hết quà).
 */
test.describe('Tặng quà khi mua', () => {
  test('card và trang sản phẩm hiện Mua X tặng Y', async ({ page }) => {
    await page.goto('/danh-muc')
    const card = page.getByRole('listitem').filter({ hasText: 'Sữa Meiji số 0 800g' }).first()
    await expect(card.getByTestId('card-gift')).toContainText('tặng')
    await noHScroll(page)
    await page.goto('/san-pham/sua-meiji-so-0-800g')
    const box = page.getByTestId('gift-promos')
    await expect(box).toContainText('Quà tặng khi mua')
    await expect(box).toContainText('Sữa nước Meiji 180ml')
    await noHScroll(page)
  })

  test('giỏ hàng: gợi ý, dòng quà, cảnh báo hết quà; thành công và tra cứu liệt kê quà', async ({ page }) => {
    await page.goto('/san-pham/sua-meiji-so-0-800g')
    await page.getByRole('button', { name: 'Thêm vào giỏ' }).click()
    await page.goto('/gio-hang')
    await expect(page.getByTestId('gift-hint').first()).toContainText('Mua thêm 1')
    await expect(page.getByTestId('gift-line')).toHaveCount(0)
    await page.getByRole('button', { name: 'Tăng Sữa Meiji số 0 800g' }).click()
    const gift = page.getByTestId('gift-line').filter({ hasText: 'Sữa nước Meiji' })
    await expect(gift).toBeVisible()
    await expect(gift).toContainText('Tặng')
    await expect(gift).toContainText('0đ')
    await expect(gift.getByRole('button')).toHaveCount(0) // không xóa/chỉnh SL
    await noHScroll(page)

    // 4 lon: KM #2 cần 2 bịch nhưng quota chỉ còn 1 → GIFT_OUT
    await page.getByRole('button', { name: 'Tăng Sữa Meiji số 0 800g' }).click()
    await page.getByRole('button', { name: 'Tăng Sữa Meiji số 0 800g' }).click()
    await expect(page.getByTestId('gift-out')).toContainText('Quà đã hết')

    await page.getByLabel('Họ tên').fill('Chị Hoa')
    await page.getByLabel('Số điện thoại').fill('0912345678')
    await page.getByLabel('Địa chỉ giao').fill('12 Lê Lợi, Yên Thành')
    await page.getByRole('button', { name: 'Đặt hàng' }).click()
    await page.waitForURL('**/dat-hang-thanh-cong')
    await expect(page.getByTestId('order-gifts')).toContainText('Sữa nước Meiji')
    const code = (await page.getByTestId('order-code').textContent())!.trim()

    // Mock mất đơn vừa đặt khi tải lại trang → tra cứu đơn mẫu có quà.
    expect(code).toMatch(/^SM/)
    await page.goto('/tra-cuu-don')
    await page.getByLabel('Mã đơn').fill('SM2612080099')
    await page.getByLabel('4 số cuối SĐT').fill('5678')
    await page.getByRole('button', { name: 'Tra cứu' }).click()
    await expect(page.getByTestId('order-gifts')).toContainText('Sữa nước Meiji')
  })
})
