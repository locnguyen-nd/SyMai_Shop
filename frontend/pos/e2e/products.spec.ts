import { expect, test, type Page } from '@playwright/test'
import { expectNoHorizontalScroll, login, openMenu, viewportOf } from './helpers'

// PNG 1x1 hợp lệ để thử chọn ảnh (resize WebP chạy bằng canvas thật của trình duyệt).
const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64',
)

async function expectTouchFriendly(page: Page, scope = 'main') {
  const targets = page.locator(
    `${scope} button:visible, ${scope} input:visible:not([type=checkbox]):not([type=file]), ${scope} select:visible`,
  )
  const n = await targets.count()
  expect(n).toBeGreaterThanOrEqual(3)
  for (let i = 0; i < n; i++) {
    const el = targets.nth(i)
    const box = await el.boundingBox()
    const label = (await el.getAttribute('aria-label')) ?? (await el.innerText().catch(() => '')).trim()
    expect(box!.height, `chiều cao "${label}"`).toBeGreaterThanOrEqual(44)
    const fs = await el.evaluate((e) => parseFloat(getComputedStyle(e).fontSize))
    expect(fs, `cỡ chữ "${label}"`).toBeGreaterThanOrEqual(14)
  }
}

async function createProduct(page: Page, sku: string, name: string) {
  await page.getByRole('button', { name: '+ Thêm sản phẩm' }).click()
  await expect(page.getByRole('heading', { name: 'Thêm sản phẩm', level: 1 })).toBeVisible()
  await page.getByLabel('Mã hàng (SKU)').fill(sku)
  await page.getByLabel('Tên sản phẩm').fill(name)
  await page.getByLabel('Thương hiệu').selectOption({ label: 'Meiji' })
  await page.getByLabel('Đơn vị gốc (tồn kho)').fill('Lon')
  const base = page.getByRole('group', { name: 'Đơn vị 1' })
  await base.getByLabel('Giá POS').fill('520000')
  await page.getByRole('button', { name: '+ Thêm đơn vị' }).click()
  const box = page.getByRole('group', { name: 'Đơn vị 2' })
  await box.getByLabel('Tên đơn vị').fill('Thùng')
  await box.getByLabel('Quy đổi').fill('6')
  await box.getByLabel('Giá POS').fill('3000000')
  await box.getByLabel('Thêm mã vạch').fill('8938500000011')
  await box.getByLabel('Thêm mã vạch').press('Enter')
  await expect(box.getByRole('list', { name: 'Danh sách mã vạch' })).toContainText('8938500000011')
}

test.describe('F-02 sản phẩm & nhập hàng', () => {
  test('tạo SP có Thùng=6 Lon, nhập 2 Thùng → tồn +12 Lon đúng lô; validate thiếu HSD', async ({ page }, info) => {
    await login(page, 'owner', '/products')
    await createProduct(page, 'E2E-SUA-1', 'Sữa E2E 800g')
    await expectNoHorizontalScroll(page)

    // Lưu (ở phone nút Lưu nằm cuối form; ở md+ nằm trên đầu) — lấy nút đang hiển thị.
    await page.getByRole('button', { name: 'Lưu', exact: true }).filter({ visible: true }).click()
    await expect(page.getByText('Đã lưu sản phẩm', { exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Sữa E2E 800g', level: 1 })).toBeVisible()
    await expect(page.getByText('Chưa có lô nào')).toBeVisible()

    // Sang Nhập hàng bằng điều hướng trong app (giữ nguyên dữ liệu mock trong bộ nhớ).
    const menu = await openMenu(page, viewportOf(info))
    await menu.getByRole('link', { name: 'Nhập hàng' }).click()
    await expect(page.getByRole('heading', { name: 'Nhập hàng', level: 1 })).toBeVisible()

    await page.getByRole('searchbox', { name: 'Quét mã hoặc tìm sản phẩm' }).fill('sua e2e')
    await page.getByRole('list', { name: 'Kết quả tìm' }).getByRole('button', { name: /Thùng/ }).click()
    const line = page.getByRole('group', { name: /Dòng 1: Sữa E2E/ })
    await expect(line.getByLabel('Đơn vị')).toContainText('Thùng')
    await line.getByLabel('Số lượng').fill('2')
    await line.getByLabel('Giá nhập').fill('2700000')
    await line.getByLabel('Số lô').fill('E2E-LOT-1')
    await expect(line).toContainText('+12 Lon')
    await expect(page.getByTestId('receipt-total')).toContainText('5.400.000')

    // Thiếu HSD → chặn hoàn tất, báo lỗi ngay tại dòng.
    await page.getByRole('button', { name: 'Hoàn tất' }).click()
    await expect(line.getByRole('alert')).toContainText('bắt buộc nhập hạn dùng')
    await expect(page.getByRole('heading', { name: /Đã nhập kho/ })).toHaveCount(0)

    await line.getByLabel('Hạn dùng (HSD)').fill('2027-12-31')
    await page.getByRole('button', { name: 'Hoàn tất' }).click()
    await expect(page.getByRole('heading', { name: /Đã nhập kho phiếu PN/ })).toBeVisible()
    await expect(page.getByText('+12 Lon')).toBeVisible()
    await expectNoHorizontalScroll(page)

    // Tồn +12 Lon đúng lô trên trang sản phẩm.
    await page.getByRole('link', { name: 'Xem sản phẩm' }).click()
    await page.getByRole('searchbox', { name: 'Tìm sản phẩm' }).fill('e2e')
    await page.getByText('Sữa E2E 800g').first().click()
    const lots = page.locator('main')
    await expect(lots).toContainText('E2E-LOT-1')
    await expect(lots).toContainText('12 · 2 Thùng')
  })

  test('form SP: validate client (thiếu SKU, Thùng factor 1) và mã vạch trùng → lỗi gắn đúng field (409)', async ({ page }) => {
    await login(page, 'owner', '/products/new')
    await page.getByRole('button', { name: 'Lưu', exact: true }).filter({ visible: true }).click()
    await expect(page.getByText('Bắt buộc nhập SKU')).toBeVisible()
    await expect(page.getByText('Bắt buộc nhập tên sản phẩm')).toBeVisible()

    await page.getByLabel('Mã hàng (SKU)').fill('DUP-1')
    await page.getByLabel('Tên sản phẩm').fill('SP trùng mã')
    await page.getByLabel('Đơn vị gốc (tồn kho)').fill('Lon')
    const base = page.getByRole('group', { name: 'Đơn vị 1' })
    await base.getByLabel('Giá POS').fill('1000')
    await page.getByRole('button', { name: '+ Thêm đơn vị' }).click()
    const box = page.getByRole('group', { name: 'Đơn vị 2' })
    await box.getByLabel('Tên đơn vị').fill('Thùng')
    await box.getByLabel('Quy đổi').fill('1')
    await box.getByLabel('Giá POS').fill('5000')
    await page.getByRole('button', { name: 'Lưu', exact: true }).filter({ visible: true }).click()
    await expect(box.getByText('Quy đổi phải là số nguyên ≥ 2')).toBeVisible()

    // Mã vạch đã gắn cho SP khác (Meiji số 0, đơn vị Lon) → server 409 → lỗi gắn đúng đơn vị.
    await box.getByLabel('Quy đổi').fill('6')
    await base.getByLabel('Thêm mã vạch').fill('4902705000001')
    await base.getByRole('button', { name: '+ Mã' }).click()
    await page.getByRole('button', { name: 'Lưu', exact: true }).filter({ visible: true }).click()
    await expect(base.getByRole('alert')).toContainText('đã gắn với sản phẩm khác')
  })

  test('danh sách SP: lọc hãng/còn-hết; thêm SP chỉ OWNER', async ({ page, browser }, info) => {
    await login(page, 'owner', '/products')
    await expect(page.getByRole('button', { name: '+ Thêm sản phẩm' })).toBeVisible()
    await page.getByLabel('Hãng').selectOption({ label: 'Meiji' })
    await expect(page.getByText('Bỉm Merries quần M58')).toHaveCount(0)
    await expect(page.getByText('Sữa Meiji số 9 800g').first()).toBeVisible()
    await page.getByLabel('Tồn kho').selectOption('out')
    await expect(page.getByText('Không có sản phẩm khớp bộ lọc')).toBeVisible()
    await expectNoHorizontalScroll(page)

    const ctx = await browser.newContext({ ...info.project.use, baseURL: info.project.use.baseURL })
    const p2 = await ctx.newPage()
    await login(p2, 'staff', '/products')
    await expect(p2.getByRole('heading', { name: 'Sản phẩm', level: 1 })).toBeVisible()
    await expect(p2.getByRole('button', { name: '+ Thêm sản phẩm' })).toHaveCount(0)
    await ctx.close()
  })

  test('chọn ảnh → resize WebP + presign + PUT (mock) khi lưu', async ({ page }) => {
    await login(page, 'owner', '/products/new')
    await page.getByLabel('Mã hàng (SKU)').fill('IMG-1')
    await page.getByLabel('Tên sản phẩm').fill('SP có ảnh')
    await page.getByLabel('Đơn vị gốc (tồn kho)').fill('Hộp')
    await page.getByRole('group', { name: 'Đơn vị 1' }).getByLabel('Giá POS').fill('10000')
    await page.getByLabel('Chọn ảnh sản phẩm').setInputFiles({ name: 'anh.png', mimeType: 'image/png', buffer: PNG_1X1 })
    await expect(page.getByText('anh.png')).toBeVisible()
    await page.getByRole('button', { name: 'Lưu', exact: true }).filter({ visible: true }).click()
    await expect(page.getByText('Đã lưu sản phẩm', { exact: true })).toBeVisible()
    await expect(page.getByRole('list', { name: 'Ảnh sản phẩm' }).getByText('Ảnh đã tải')).toBeVisible()
  })

  test('phân quyền: nhân viên vào Nhập hàng được, không tạo/sửa SP', async ({ page }) => {
    await login(page, 'staff', '/receipts')
    await expect(page.getByRole('heading', { name: 'Nhập hàng', level: 1 })).toBeVisible()
    await expectNoHorizontalScroll(page)
    await page.goto('/products/new')
    await expect(page.getByRole('heading', { name: 'Không có quyền truy cập' })).toBeVisible()
  })

  test('nhân viên xem SP: không thấy giá nhập của lô, không sửa được', async ({ page }) => {
    await login(page, 'staff', '/products')
    await page.getByText('Sữa Meiji số 0 800g').first().click()
    await expect(page.getByRole('heading', { name: 'Sữa Meiji số 0 800g', level: 1 })).toBeVisible()
    await expect(page.getByText('MJ2405A')).toBeVisible()
    await expect(page.getByText('Giá nhập')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Lưu', exact: true })).toHaveCount(0)
    await expect(page.getByLabel('Tên sản phẩm')).toBeDisabled()
  })

  test('chủ shop xem giá nhập của lô', async ({ page }) => {
    await login(page, 'owner', '/products')
    await page.getByText('Sữa Meiji số 0 800g').first().click()
    await expect(page.getByText('MJ2405A')).toBeVisible()
    await expect(page.getByText('Giá nhập').first()).toBeVisible()
  })

  test('Tổng quan: KPI 2 cột điện thoại / 4 cột desktop; lãi gộp chỉ OWNER', async ({ page, browser }, info) => {
    await login(page, 'owner')
    const kpis = page.getByTestId('kpi')
    await expect(kpis).toHaveCount(4)
    await expect(page.getByText('Doanh thu hôm nay')).toBeVisible()
    await expect(page.getByText('21.730.000đ')).toBeVisible()
    const xs = await kpis.evaluateAll((els) => new Set(els.map((e) => Math.round(e.getBoundingClientRect().left))).size)
    expect(xs).toBe(viewportOf(info) === 'phone' ? 2 : 4)
    await expect(page.getByRole('tab', { name: /Dưới 90 ngày/ })).toBeVisible()
    await expectNoHorizontalScroll(page)

    const ctx = await browser.newContext({ ...info.project.use, baseURL: info.project.use.baseURL })
    const p2 = await ctx.newPage()
    await login(p2, 'staff', '/')
    await expect(p2.getByRole('tab', { name: /Dưới 90 ngày/ })).toBeVisible()
    await expect(p2.getByTestId('kpi')).toHaveCount(0)
    await expect(p2.getByText('Lãi gộp')).toHaveCount(0)
    await ctx.close()
  })

  test('M-04: vùng chạm ≥ 44px, chữ ≥ 14px trên form SP và phiếu nhập', async ({ page }, info) => {
    test.skip(viewportOf(info) === 'desktop', 'tiêu chí cảm ứng cho điện thoại/tablet')
    await login(page, 'owner', '/products/new')
    await page.getByRole('button', { name: '+ Thêm đơn vị' }).click()
    await expect(page.getByRole('group', { name: 'Đơn vị 2' })).toBeVisible()
    await expectTouchFriendly(page)
    await expectNoHorizontalScroll(page)

    await page.getByRole('button', { name: 'Hủy' }).filter({ visible: true }).click()
    await expect(page.getByRole('heading', { name: 'Sản phẩm', level: 1 })).toBeVisible()
    await expect(page.getByText('Sữa Meiji số 0 800g').first()).toBeVisible()
    await expectTouchFriendly(page)
  })
})
