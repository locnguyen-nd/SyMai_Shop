import { expect, test, type Page } from '@playwright/test'

/**
 * Luồng bán 1 đơn với backend THẬT (không MSW). Chỉ chạy khi E2E_REAL_API=1.
 *
 *   # backend :8081 (docker symai-api) + dữ liệu mẫu từ scripts/seed-dev.mjs
 *   E2E_REAL_API=1 E2E_BASE_URL=http://localhost:5174 E2E_USER=devowner E2E_PASSWORD=... \
 *     npx playwright test e2e/real-api.spec.ts --project=desktop
 *
 * Dữ liệu mẫu: Meiji 900g (Lon 420.000, mã 8935001700011; Thùng=12 Lon 4.900.000, mã …028), Bỉm Bobby M 215.000 (…035).
 */
test.skip(process.env.E2E_REAL_API !== '1', 'Cần E2E_REAL_API=1 và backend thật')

const scanBox = (page: Page) => page.getByRole('combobox', { name: 'Quét mã hoặc tìm sản phẩm' })

async function loginReal(page: Page) {
  await page.addInitScript(() => {
    window.print = () => {}
  })
  await page.goto('/login')
  await page.getByLabel('Tên đăng nhập').fill(process.env.E2E_USER ?? 'devowner')
  await page.getByLabel('Mật khẩu').fill(process.env.E2E_PASSWORD ?? '')
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page).not.toHaveURL(/\/login/)
  await page.goto('/pos')
  await expect(scanBox(page)).toBeVisible()
}

async function scan(page: Page, code: string) {
  await scanBox(page).click()
  await page.keyboard.type(code)
  await page.keyboard.press('Enter')
}

test.describe('POS với API thật', () => {
  test.describe.configure({ mode: 'serial' })
  // eslint-disable-next-line no-empty-pattern -- Playwright bắt buộc tham số fixtures đầu tiên
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== 'desktop', 'Chỉ chạy viewport desktop')
  })

  test('quét mã Lon → tiền mặt → hoàn tất; tồn kho trừ đúng', async ({ page, request }) => {
    await loginReal(page)
    const before = await stockOf(page, 'MEJ-900')
    await scan(page, '8935001700011')
    await expect(page.getByTestId('cart-line')).toHaveCount(1)
    await expect(page.getByTestId('total')).toHaveText('420.000')

    await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByLabel('Tiền khách đưa').fill('500000')
    await expect(dialog.getByTestId('change')).toHaveText('80.000')
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()

    await expect(dialog.getByRole('status').first()).toContainText(/Đã thanh toán · SM\d{10}/)
    await expect(dialog.getByTestId('change-due')).toContainText('80.000')
    expect(await stockOf(page, 'MEJ-900')).toBe(before - 1)
    void request
  })

  test('quét mã Thùng: 1 Thùng trừ 12 Lon theo đơn vị cơ sở', async ({ page }) => {
    await loginReal(page)
    const before = await stockOf(page, 'MEJ-900')
    await scan(page, '8935001700028')
    await expect(page.getByTestId('total')).toHaveText('4.900.000')
    await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()
    await expect(dialog.getByRole('status').first()).toContainText('Đã thanh toán')
    expect(await stockOf(page, 'MEJ-900')).toBe(before - 12)
  })

  test('chuyển khoản: hiện VietQR thật → xác nhận tay → hoàn tất', async ({ page }) => {
    await loginReal(page)
    await scan(page, '8935001700035')
    await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('tab', { name: /Chuyển khoản/ }).click()
    await expect(dialog.getByRole('img', { name: 'Mã VietQR' })).toBeVisible()
    await dialog.getByRole('button', { name: /Xác nhận tay/ }).click()
    await expect(dialog.getByRole('status').first()).toContainText(/Đã thanh toán · SM\d{10}/)
  })

  test('ghi nợ khách có SĐT trong hạn mức', async ({ page }) => {
    await loginReal(page)
    await scan(page, '8935001700035')
    await page.getByLabel(/^Khách \(F4\)/).fill('0901')
    await page.getByRole('option', { name: /Chị Lan/ }).click()
    await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('tab', { name: 'Ghi nợ' }).click()
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()
    await expect(dialog.getByRole('status').first()).toContainText('Đã thanh toán')
  })

  test('bán Bỉm Bobby → trả hàng theo hóa đơn (hoàn chuyển khoản) → báo đã trả', async ({ page }) => {
    await loginReal(page)
    await scan(page, '8935001700035')
    await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()
    const status = dialog.getByRole('status').first()
    await expect(status).toContainText('Đã thanh toán')
    const code = /(SM\d{10})/.exec((await status.textContent()) ?? '')?.[1]
    expect(code).toBeTruthy()

    await page.goto('/pos/returns')
    await page.getByLabel('Mã hóa đơn').fill(code!)
    await page.getByRole('button', { name: 'Tìm hóa đơn' }).click()
    await page.getByRole('list', { name: 'Hóa đơn tìm thấy' }).getByRole('button').first().click()
    await page.getByRole('button', { name: /^Tăng / }).first().click()
    await expect(page.getByTestId('refund-preview')).toContainText('215.000')
    await page.getByLabel('Hoàn tiền bằng').selectOption('BANK_TRANSFER')
    await page.getByRole('button', { name: 'Xác nhận trả hàng' }).click()
    await expect(page.getByRole('heading', { name: 'Đã trả hàng' })).toBeVisible()
    await expect(page.getByTestId('refund-total')).toContainText('215.000')
  })

  test('in hóa đơn qua máy in mạng: tạo job, báo trạng thái agent', async ({ page }) => {
    await loginReal(page)
    await scan(page, '8935001700035')
    await page.getByRole('button', { name: /^TIỀN MẶT/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Thanh toán' })
    await dialog.getByRole('button', { name: /Hoàn tất/ }).click()
    await expect(dialog.getByRole('status').first()).toContainText('Đã thanh toán')
    await dialog.getByRole('button', { name: 'In hóa đơn K80' }).click()
    await expect(dialog.getByTestId('print-msg')).toContainText(/Đã (xếp|gửi) lệnh in|Đã in qua/, { timeout: 30_000 })
  })

  test('tìm "mej" ra sản phẩm', async ({ page }) => {
    await loginReal(page)
    await scanBox(page).click()
    await scanBox(page).pressSequentially('mej', { delay: 80 })
    await expect(page.getByRole('option', { name: /Meiji/ }).first()).toBeVisible()
  })

  test('mã vạch lạ → báo không thấy', async ({ page }) => {
    await loginReal(page)
    await scan(page, '9999999999999')
    await expect(page.getByText('Không tìm thấy mã vạch 9999999999999')).toBeVisible()
  })
})

/** Tồn khả dụng (đơn vị cơ sở) theo SKU, lấy qua API bằng token của phiên trình duyệt. */
async function stockOf(page: Page, sku: string): Promise<number> {
  return page.evaluate(async (s) => {
    const r = await fetch('/v1/auth/refresh', { method: 'POST', credentials: 'include' })
    const { access_token } = await r.json()
    const res = await fetch(`/v1/products?q=${s}`, { headers: { Authorization: `Bearer ${access_token}` } })
    const j = await res.json()
    return j.items.find((p: { sku: string }) => p.sku === s).stock.on_hand as number
  }, sku)
}
