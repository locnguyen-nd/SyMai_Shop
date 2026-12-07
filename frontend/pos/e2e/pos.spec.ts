import { expect, test, type Page } from '@playwright/test'
import { expectNoHorizontalScroll, login, viewportOf, type Viewport } from './helpers'

/**
 * F-03 + F-13b — POS. Mock: Meiji số 0 Lon = 520.000 (mã 4902705000001, HSD gần nhất 14 ngày),
 * Meiji số 9 Lon 495.000 (…003), Morinaga 545.000 (…005), Aptamil 680.000 (…006), Huggies 389.000 (…009).
 * Khách mock: Chị Hoa nợ 350k/hạn mức 2tr (0912345678), Chị Thảo nợ 1,2tr/hạn mức 1,5tr (0365111222).
 */
const BARCODES = ['4902705000001', '4902705000003', '4902705000005', '4902705000006', '4902705000009']

test.beforeEach(async ({ page }) => {
  // Không mở hộp thoại in thật; đếm số lần gọi.
  await page.addInitScript(() => {
    ;(window as unknown as { __prints: number }).__prints = 0
    window.print = () => {
      ;(window as unknown as { __prints: number }).__prints++
    }
  })
})

const scanBox = (page: Page) => page.getByRole('combobox', { name: 'Quét mã hoặc tìm sản phẩm' })

async function openPos(page: Page) {
  await login(page, 'staff')
  await expect(page).toHaveURL(/\/pos$/)
  await expect(scanBox(page)).toBeVisible()
}

/** Quét: gõ liền các ký tự rồi Enter (máy quét USB = bàn phím). */
async function scan(page: Page, code: string) {
  await scanBox(page).click()
  await page.keyboard.type(code)
  await page.keyboard.press('Enter')
}

async function searchAndPick(page: Page, text: string, option: RegExp) {
  await scanBox(page).click()
  // fill = 1 lần onChange → chỉ 1 truy vấn ?q= cuối (gõ từng ký tự khi máy tải làm dropdown đổi giữa chừng → click trượt, test chập chờn).
  await scanBox(page).fill(text)
  await expect(scanBox(page)).toHaveValue(text)
  const opt = page.getByRole('option', { name: option }).first()
  await expect(opt).toBeVisible()
  await opt.click()
}

async function openPay(page: Page, vp: Viewport) {
  if (vp === 'desktop') await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
  else await page.getByRole('button', { name: 'Thanh toán', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Thanh toán' })).toBeVisible()
}

test.describe('F-03 bán hàng', () => {
  test('gõ "mej 0" ra Meiji số 0; thêm giỏ; tiền mặt có tiền thừa; hóa đơn hiện', async ({ page }, info) => {
    const vp = viewportOf(info)
    await openPos(page)
    await searchAndPick(page, 'mej 0', /Meiji số 0 800g.*Lon/)
    const line = page.getByTestId('cart-line')
    await expect(line).toHaveCount(1)
    await expect(line).toContainText('Sữa Meiji số 0 800g')
    await expect(page.getByTestId(vp === 'desktop' ? 'total' : 'total-mobile')).toHaveText('520.000')
    // Cảnh báo vàng: lô gần nhất còn 14 ngày < 90
    await expect(page.getByTestId('expiry-note')).toContainText('cận date')

    await openPay(page, vp)
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByLabel('Tiền khách đưa').fill('600000')
    await expect(dialog.getByTestId('change')).toHaveText('80.000')
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()

    await expect(dialog.getByRole('status').first()).toContainText('Đã thanh toán')
    await expect(dialog.getByTestId('change-due')).toContainText('80.000')
    const receipt = dialog.getByTestId('receipt')
    await expect(receipt).toBeVisible()
    await expect(receipt).toContainText('SỸ MAI SHOP')
    await expect(receipt).toContainText('Tiền thừa')
    await expect(receipt.getByRole('img', { name: 'QR Zalo' })).toBeVisible()
    await expect(receipt.getByRole('img', { name: 'QR Messenger' })).toBeVisible()
    // Mặc định tự in K80 khi xong
    await expect.poll(() => page.evaluate(() => (window as unknown as { __prints: number }).__prints)).toBe(1)
    await dialog.getByRole('button', { name: /Đơn mới/ }).click()
    await expect(page.getByTestId('cart-line')).toHaveCount(0)
    await expectNoHorizontalScroll(page)
  })

  test('quét mã vạch: quét lại cùng mã → +1; mã lạ → báo không thấy', async ({ page }) => {
    await openPos(page)
    await scan(page, BARCODES[0])
    await scan(page, BARCODES[0])
    await expect(page.getByTestId('cart-line')).toHaveCount(1)
    await expect(page.getByLabel('Số lượng').and(page.locator('input'))).toHaveValue('2')
    await scan(page, '9999999999999')
    await expect(page.getByText('Không tìm thấy mã vạch 9999999999999')).toBeVisible()
  })

  test('đổi ĐVT Lon → Thùng đổi giá', async ({ page }) => {
    await openPos(page)
    await scan(page, BARCODES[0])
    const unit = page.getByRole('combobox', { name: 'Đơn vị' })
    await expect(unit.locator('option')).toHaveCount(2) // đợi nạp ĐVT khác của sản phẩm
    await unit.selectOption({ label: 'Thùng (6)' })
    await expect(page.getByTestId('line-total')).toHaveText('3.000.000')
  })

  test('chuyển khoản: hiện QR + chờ tiền về → xác nhận → hoàn tất', async ({ page }, info) => {
    const vp = viewportOf(info)
    await openPos(page)
    await scan(page, BARCODES[1])
    await openPay(page, vp)
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('tab', { name: /Chuyển khoản/ }).click()
    await expect(dialog.getByRole('img', { name: 'Mã VietQR' })).toBeVisible()
    await expect(dialog.getByText('Đang chờ tiền về')).toBeVisible()
    await expect(dialog.getByText(/Nội dung:/)).toBeVisible()
    await dialog.getByRole('button', { name: /Xác nhận tay/ }).click()
    await expect(dialog.getByRole('status').first()).toContainText('Đã thanh toán')
    await expect(dialog.getByTestId('receipt')).toContainText('Chuyển khoản')
  })

  test('ghi nợ: khách lẻ bị chặn; khách vượt hạn mức → hỏi PIN quản lý', async ({ page }, info) => {
    const vp = viewportOf(info)
    await openPos(page)
    await scan(page, BARCODES[0])
    await openPay(page, vp)
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('tab', { name: 'Ghi nợ' }).click()
    await expect(dialog.getByRole('alert')).toContainText('chỉ dành cho khách có số điện thoại')
    await expect(dialog.getByRole('button', { name: /Hoàn tất/ })).toBeDisabled()
    await dialog.getByRole('button', { name: /Hủy/ }).click()

    // Chọn Chị Thảo (nợ 1,2tr / hạn mức 1,5tr): thêm 520k → vượt hạn mức
    await page.getByLabel(/^Khách \(F4\)/).fill('0365')
    await page.getByRole('option', { name: /Chị Thảo/ }).click()
    await expect(page.getByTestId('customer-name')).toHaveText('Chị Thảo')
    await openPay(page, vp)
    await dialog.getByRole('tab', { name: 'Ghi nợ' }).click()
    await expect(dialog).toContainText('Vượt hạn mức nợ')
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()

    const pin = page.getByRole('dialog', { name: 'Cần quản lý duyệt' })
    await expect(pin).toBeVisible()
    await pin.getByLabel('PIN quản lý').fill('0000')
    await pin.getByRole('button', { name: 'Duyệt' }).click()
    await expect(pin.getByRole('alert')).toContainText('PIN không đúng')
    await pin.getByLabel('PIN quản lý').fill('1234')
    await pin.getByRole('button', { name: 'Duyệt' }).click()
    await expect(dialog.getByRole('status').first()).toContainText('Đã thanh toán')
    await expect(dialog.getByTestId('receipt')).toContainText('Nợ cũ / Nợ mới')
  })

  test('giảm giá vượt hạn mức 5% của nhân viên → PIN khi thanh toán', async ({ page }, info) => {
    const vp = viewportOf(info)
    await openPos(page)
    await scan(page, BARCODES[0]) // 520.000; 5% = 26.000
    await page.getByRole('button', { name: /^Giảm giá đơn/ }).click()
    const dd = page.getByRole('dialog', { name: 'Giảm giá' })
    await dd.getByLabel('Số tiền giảm').fill('100000')
    await expect(dd).toContainText('Vượt hạn mức giảm 5%')
    await dd.getByRole('button', { name: 'Áp dụng' }).click()
    await expect(page.getByTestId('discount')).toContainText('100.000')
    await openPay(page, vp)
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await expect(dialog.getByTestId('pay-total')).toHaveText('420.000')
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()
    const pin = page.getByRole('dialog', { name: 'Cần quản lý duyệt' })
    await pin.getByLabel('PIN quản lý').fill('1234')
    await pin.getByRole('button', { name: 'Duyệt' }).click()
    await expect(dialog.getByRole('status').first()).toContainText('Đã thanh toán')
  })

  test('không đủ tồn → báo rõ sản phẩm thiếu, không tạo đơn', async ({ page }, info) => {
    const vp = viewportOf(info)
    await openPos(page)
    await scan(page, BARCODES[0])
    await page.getByLabel('Số lượng').and(page.locator('input')).fill('20')
    await openPay(page, vp)
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()
    await expect(dialog.getByRole('alert')).toContainText('Không đủ tồn kho')
    await expect(dialog.getByRole('alert')).toContainText('Sữa Meiji số 0 800g')
    await dialog.getByRole('button', { name: /Về giỏ hàng/ }).click()
    await expect(page.getByTestId('cart-line')).toHaveCount(1)
  })

  test('F5 giữ giỏ; nhiều tab đơn độc lập', async ({ page }) => {
    await openPos(page)
    await scan(page, BARCODES[0])
    await page.getByRole('button', { name: /Thêm đơn mới/ }).click()
    await expect(page.getByRole('tab', { name: 'Đơn 2' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByTestId('cart-line')).toHaveCount(0)
    await scan(page, BARCODES[1])
    await page.reload()
    await expect(scanBox(page)).toBeVisible()
    await expect(page.getByRole('tab', { name: 'Đơn 2' })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByTestId('cart-line')).toHaveCount(1)
    await expect(page.getByTestId('cart-line')).toContainText('Meiji số 9')
    await page.getByRole('tab', { name: /^Đơn 1/ }).click()
    await expect(page.getByTestId('cart-line')).toContainText('Meiji số 0')
  })
})

test.describe('F-03 desktop: bàn phím', () => {
  test.beforeEach(({ browserName: _b }, info) => {
    test.skip(viewportOf(info) !== 'desktop', 'phím tắt chỉ có trên desktop')
  })

  test('bán 5 sản phẩm chỉ bằng bàn phím ≤ 20s (F2, quét, F8, Enter)', async ({ page }) => {
    await openPos(page)
    await expect(scanBox(page)).toBeFocused()
    const t0 = Date.now()
    await page.keyboard.press('F2')
    for (const code of BARCODES) {
      await page.keyboard.type(code)
      await page.keyboard.press('Enter')
      await expect(page.getByTestId('cart-line')).toHaveCount(BARCODES.indexOf(code) + 1)
    }
    await page.keyboard.press('F8')
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await expect(dialog.getByLabel('Tiền khách đưa')).toBeFocused()
    await page.keyboard.type('3000000')
    await page.keyboard.press('Enter')
    await expect(dialog.getByTestId('receipt')).toBeVisible()
    expect(Date.now() - t0, 'thời gian bán 5 SP').toBeLessThan(20_000)
    await expect(dialog.getByTestId('change-due')).toContainText('Tiền thừa')
  })

  test('F7 treo đơn, F6 giảm giá, Del xóa dòng, F4 chọn khách', async ({ page }) => {
    await openPos(page)
    await page.keyboard.press('F2')
    await page.keyboard.type(BARCODES[0])
    await page.keyboard.press('Enter')
    await page.keyboard.type(BARCODES[1])
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('cart-line')).toHaveCount(2)
    await page.keyboard.press('Delete') // xóa dòng đang chọn (dòng vừa thêm)
    await expect(page.getByTestId('cart-line')).toHaveCount(1)

    await page.keyboard.press('F6')
    await expect(page.getByRole('dialog', { name: 'Giảm giá' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog', { name: 'Giảm giá' })).toBeHidden()

    await page.keyboard.press('F4')
    await expect(page.getByLabel(/^Khách \(F4\)/)).toBeFocused()
    await page.keyboard.press('F7')
    await expect(page.getByRole('tab', { name: 'Đơn 2' })).toHaveAttribute('aria-selected', 'true')
    await expect(scanBox(page)).toBeFocused()
    await expect(page.getByTestId('cart-line')).toHaveCount(0)
  })
})

test.describe('F-13b điện thoại / tablet', () => {
  test('thanh tổng tiền + Thanh toán dính đáy; vùng chạm ≥ 44px; chữ ≥ 16px; nút camera', async ({ page }, info) => {
    const vp = viewportOf(info)
    test.skip(vp === 'desktop', 'tiêu chí cảm ứng')
    await openPos(page)
    await scan(page, BARCODES[0])
    await scan(page, BARCODES[1])
    await expect(page.getByTestId('cart-line')).toHaveCount(2)
    const pay = page.getByRole('button', { name: 'Thanh toán', exact: true })
    await expect(pay).toBeInViewport()
    await expect(page.getByTestId('total-mobile')).toHaveText('1.015.000')

    const targets = page.locator('main button:visible, main input:visible, main select:visible')
    const n = await targets.count()
    expect(n).toBeGreaterThan(6)
    for (let i = 0; i < n; i++) {
      const el = targets.nth(i)
      const box = await el.boundingBox()
      const label = (await el.getAttribute('aria-label')) ?? (await el.innerText()).trim()
      expect(box!.height, `chiều cao "${label}"`).toBeGreaterThanOrEqual(44)
      expect(box!.width, `chiều rộng "${label}"`).toBeGreaterThanOrEqual(44)
      const fs = await el.evaluate((e) => parseFloat(getComputedStyle(e).fontSize))
      expect(fs, `cỡ chữ "${label}"`).toBeGreaterThanOrEqual(16)
    }
    await expectNoHorizontalScroll(page)

    // Camera: máy test không có camera → thông báo thân thiện, không văng lỗi
    await page.getByRole('button', { name: 'Quét bằng camera' }).click()
    const cam = page.getByRole('dialog', { name: 'Quét mã vạch bằng camera' })
    await expect(cam).toBeVisible()
    await expect(cam.getByRole('alert')).toContainText(/camera/i)
    await cam.getByRole('button', { name: 'Quay lại' }).click()
    await expect(cam).toBeHidden()
  })
})
