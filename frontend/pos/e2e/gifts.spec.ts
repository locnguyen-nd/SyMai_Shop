import { expect, test, type Page } from '@playwright/test'
import { expectNoHorizontalScroll, login, viewportOf, type Viewport } from './helpers'

/**
 * P-02 — Tặng quà khi mua (mock). KM #1: mua ≥ 2 lon Meiji số 0 (mã 4902705000001) tặng 1 hộp sữa nước Meiji, nhân bội tối đa 3.
 * KM #2: đơn ≥ 1.000.000đ tặng 1 bịch Bobby (quota 5, đã tặng 4 → hết quà khi cần 2).
 */
const MEIJI0 = '4902705000001'
const scanBox = (page: Page) => page.getByRole('combobox', { name: 'Quét mã hoặc tìm sản phẩm' })

async function scan(page: Page, code: string) {
  await scanBox(page).click()
  await page.keyboard.type(code)
  await page.keyboard.press('Enter')
}

async function openPos(page: Page, user = 'staff') {
  await login(page, user, '/pos')
  await expect(scanBox(page)).toBeVisible()
}

async function openPay(page: Page, vp: Viewport) {
  if (vp === 'desktop') await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
  else await page.getByRole('button', { name: 'Thanh toán', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Thanh toán' })).toBeVisible()
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    window.print = () => {}
    localStorage.setItem('symai.pos.print', 'NONE')
  })
})

test('POS: hiện gợi ý rồi tự chèn dòng quà khi đủ điều kiện', async ({ page }) => {
  await openPos(page)
  await scan(page, MEIJI0)
  await expect(page.getByTestId('gift-hint').first()).toContainText('Mua thêm 1')
  await scan(page, MEIJI0)
  const gift = page.getByTestId('gift-line').filter({ hasText: 'Sữa nước Meiji' })
  await expect(page.getByTestId('gift-line')).toHaveCount(2) // KM #1 + KM #2 (đơn 1.040.000đ ≥ 1tr)
  await expect(gift).toHaveCount(1)
  await expect(gift).toContainText('Sữa nước Meiji 180ml')
  await expect(gift).toContainText('Tặng')
  await expect(gift.getByTestId('gift-total')).toHaveText('0')
  await expectNoHorizontalScroll(page)
})

test('POS: bỏ quà cần PIN OWNER, thanh toán không còn quà', async ({ page }, info) => {
  await openPos(page)
  await scan(page, MEIJI0)
  await scan(page, MEIJI0)
  await expect(page.getByTestId('gift-line')).toHaveCount(2) // KM #1 (hộp sữa nước) + KM #2 (đơn ≥ 1tr: bịch Bobby)
  await page.getByRole('button', { name: /^Bỏ quà Sữa nước/ }).click()
  const pin = page.getByRole('dialog', { name: 'Cần quản lý duyệt' })
  await pin.getByLabel('PIN quản lý').fill('1234')
  await pin.getByRole('button', { name: 'Duyệt' }).click()
  await expect(page.getByTestId('gift-line').filter({ hasText: 'Sữa nước Meiji' })).toHaveAttribute('data-state', 'REMOVED')
  await openPay(page, viewportOf(info))
  await expect(page.getByTestId('pay-gifts')).toContainText('đã bỏ')
  await page.getByRole('button', { name: /Hoàn tất/ }).click()
  await expect(page.getByText(/Đã thanh toán/)).toBeVisible()
  await expect(page.getByTestId('receipt-gifts')).not.toContainText('Sữa nước Meiji')
})

test('POS: thanh toán có quà, hóa đơn có mục QUÀ TẶNG', async ({ page }, info) => {
  await openPos(page)
  await scan(page, MEIJI0)
  await scan(page, MEIJI0)
  await expect(page.getByTestId('gift-line')).toHaveCount(2)
  await openPay(page, viewportOf(info))
  await expect(page.getByTestId('pay-gifts')).toContainText('Sữa nước Meiji')
  await page.getByRole('button', { name: /Hoàn tất/ }).click()
  await expect(page.getByText(/Đã thanh toán/)).toBeVisible()
  await expect(page.getByTestId('receipt-gifts')).toContainText('QUÀ TẶNG')
  await expect(page.getByTestId('receipt-gifts')).toContainText('Sữa nước Meiji')
})

test('POS: trả hàng chính có quà → hỏi trả quà hoặc trừ giá bán lẻ', async ({ page }) => {
  await login(page, 'owner', '/pos/returns')
  await page.getByLabel('Mã hóa đơn').fill('0117')
  await page.getByRole('button', { name: 'Tìm hóa đơn' }).click()
  await page.getByRole('button', { name: /SM\d+0117/ }).click()
  await page.getByRole('button', { name: /Tăng Sữa Meiji số 0/ }).click()
  await page.getByRole('button', { name: 'Xác nhận trả hàng' }).click()
  const prompt = page.getByTestId('gift-return-prompt')
  await expect(prompt).toContainText('Sữa nước Meiji 180ml')
  await prompt.getByRole('button', { name: /Giữ quà, trừ vào tiền hoàn/ }).click()
  await expect(page.getByTestId('refund-total')).toContainText('492')
})

test('Admin: danh sách, cảnh báo quà > 50%, tạm dừng/tiếp tục, tạo mới', async ({ page }) => {
  await login(page, 'owner', '/gift-promotions')
  await expect(page.getByRole('heading', { name: 'Khuyến mãi tặng quà' })).toBeVisible()
  await expect(page.getByText('Mua 2 lon Meiji số 0 tặng 1 hộp sữa nước Meiji').first()).toBeVisible()
  await expect(page.getByTestId('gift-totals')).toContainText('Quà đã tặng')
  await expectNoHorizontalScroll(page)

  // tạm dừng rồi tiếp tục KM #1
  const row = page.getByRole('row', { name: /Mua 2 lon Meiji số 0 tặng 1 hộp/ }).or(page.getByTestId('datatable-cards').getByRole('listitem').filter({ hasText: 'Mua 2 lon Meiji số 0' })).first()
  await row.getByRole('button', { name: 'Tạm dừng' }).click()
  await expect(page.getByText(/Đã tạm dừng/)).toBeVisible()
  await row.getByRole('button', { name: 'Tiếp tục' }).click()
  await expect(page.getByText(/Đã tiếp tục/)).toBeVisible()

  // tạo mới có cảnh báo quà > 50%
  await page.getByRole('button', { name: 'Thêm khuyến mãi' }).click()
  const dlg = page.getByRole('dialog', { name: 'Khuyến mãi tặng quà' })
  await dlg.getByLabel(/^Tên chương trình/).fill('Mua 1 Bobby tặng 2 Bobby')
  await dlg.getByLabel('Sản phẩm · đơn vị (1)').first().selectOption({ label: 'Bỉm Bobby sơ sinh NB70 · Bịch (165.000)' })
  await dlg.getByLabel('Sản phẩm · đơn vị (1)').nth(1).selectOption({ label: 'Bỉm Bobby sơ sinh NB70 · Bịch (165.000)' })
  await dlg.getByLabel('Số lượng quà').fill('2')
  await expect(dlg.getByTestId('over50-warning')).toContainText('GIFT_VALUE_OVER_50PCT')
  await dlg.getByRole('button', { name: 'Lưu' }).click()
  await expect(page.getByText('Mua 1 Bobby tặng 2 Bobby').first()).toBeVisible()
})

test('Admin: cờ promo_excluded / is_gift_only trong form sản phẩm', async ({ page }) => {
  await login(page, 'owner', '/products/3')
  const box = page.getByTestId('product-gift-flags')
  await expect(box).toBeVisible()
  await box.getByLabel(/Loại khỏi mọi khuyến mại/).check()
  await box.getByRole('button', { name: 'Lưu cờ khuyến mại' }).click()
  await expect(box.getByText('Đã lưu cờ khuyến mại')).toBeVisible()
})
