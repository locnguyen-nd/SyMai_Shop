import { expect, test } from '@playwright/test'
import { expectNoHorizontalScroll, login, openMenu, viewportOf } from './helpers'

test.describe('F-01 đăng nhập & phân quyền', () => {
  test('chưa đăng nhập → chuyển về /login, giữ trang đích', async ({ page }) => {
    await page.goto('/products')
    await expect(page).toHaveURL(/\/login\?next=%2Fproducts/)
  })

  test('sai mật khẩu → báo lỗi, không vào app', async ({ page }) => {
    await page.goto('/login')
    await page.getByLabel('Tên đăng nhập').fill('owner')
    await page.getByLabel('Mật khẩu').fill('sai-mat-khau')
    await page.getByRole('button', { name: 'Đăng nhập' }).click()
    await expect(page.getByRole('alert')).toContainText('Sai tên đăng nhập hoặc mật khẩu')
    await expect(page).toHaveURL(/\/login/)
  })

  test('đăng nhập xong quay lại trang đích (next)', async ({ page }) => {
    await login(page, 'staff', '/products')
    await expect(page).toHaveURL(/\/products$/)
    await expect(page.getByRole('heading', { name: 'Sản phẩm', level: 1 })).toBeVisible()
  })

  test('nhân viên vào thẳng POS; không thấy Cài đặt/Báo cáo; vào URL cấm → 403', async ({ page }, info) => {
    await login(page, 'staff')
    await expect(page).toHaveURL(/\/pos$/)
    const menu = await openMenu(page, viewportOf(info))
    await expect(menu.getByRole('link', { name: 'Bán hàng (POS)' })).toBeVisible()
    await expect(menu.getByRole('link', { name: 'Cài đặt' })).toHaveCount(0)
    await expect(menu.getByRole('link', { name: 'Báo cáo' })).toHaveCount(0)
    await page.goto('/settings')
    await expect(page.getByRole('heading', { name: 'Không có quyền truy cập' })).toBeVisible()
  })

  test('nhân viên thấy Nhập hàng + Kiểm kho; không thấy Nhà cung cấp', async ({ page }, info) => {
    await login(page, 'staff')
    const menu = await openMenu(page, viewportOf(info))
    await expect(menu.getByRole('link', { name: 'Nhập hàng' })).toBeVisible()
    await expect(menu.getByRole('link', { name: 'Kiểm kho' })).toBeVisible()
    await expect(menu.getByRole('link', { name: 'Nhà cung cấp' })).toHaveCount(0)
  })

  test('chủ shop thấy Cài đặt + Migrate; nhân viên thì không', async ({ page, browser }, info) => {
    await login(page, 'owner')
    let menu = await openMenu(page, viewportOf(info))
    await expect(menu.getByRole('link', { name: 'Cài đặt' })).toBeVisible()
    await expect(menu.getByRole('link', { name: 'Migrate KiotViet' })).toBeVisible()

    const ctx = await browser.newContext({ ...info.project.use, baseURL: info.project.use.baseURL })
    const p2 = await ctx.newPage()
    await login(p2, 'staff')
    menu = await openMenu(p2, viewportOf(info))
    await expect(menu.getByRole('link', { name: 'Báo cáo' })).toHaveCount(0)
    await expect(menu.getByRole('link', { name: 'Cài đặt' })).toHaveCount(0)
    await ctx.close()
  })

  test('tải lại trang vẫn giữ phiên (refresh), đăng xuất thì về /login', async ({ page }, info) => {
    await login(page, 'owner', '/products')
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Sản phẩm', level: 1 })).toBeVisible()
    if (viewportOf(info) !== 'desktop') await openMenu(page, viewportOf(info))
    await page.getByRole('button', { name: 'Đăng xuất' }).filter({ visible: true }).click()
    await expect(page).toHaveURL(/\/login/)
    await page.reload()
    await expect(page).toHaveURL(/\/login/)
  })
})

test.describe('F-13a khung responsive', () => {
  test('điều hướng đúng mẫu theo viewport', async ({ page }, info) => {
    await login(page, 'owner')
    const vp = viewportOf(info)
    const sidebar = page.getByRole('complementary')
    const bottom = page.getByRole('navigation', { name: 'Điều hướng nhanh' })
    const burger = page.getByRole('button', { name: 'Mở menu' })
    if (vp === 'desktop') {
      await expect(sidebar).toBeVisible()
      await expect(bottom).toBeHidden()
      await expect(burger).toBeHidden()
    } else if (vp === 'tablet') {
      await expect(sidebar).toBeHidden()
      await expect(bottom).toBeHidden()
      await expect(burger).toBeVisible()
    } else {
      await expect(sidebar).toBeHidden()
      await expect(bottom).toBeVisible()
      // 4 mục chính + "Thêm"
      await expect(bottom.getByRole('link')).toHaveCount(4)
      await expect(bottom.getByRole('button', { name: 'Thêm' })).toBeVisible()
    }
    await expectNoHorizontalScroll(page)
  })

  test('drawer: mở, điều hướng, tự đóng', async ({ page }, info) => {
    test.skip(viewportOf(info) === 'desktop', 'desktop dùng sidebar')
    await login(page, 'owner')
    const menu = await openMenu(page, viewportOf(info))
    await menu.getByRole('link', { name: 'Sản phẩm', exact: true }).click()
    await expect(page).toHaveURL(/\/products$/)
    await expect(page.getByRole('dialog', { name: 'Sỹ Mai Shop' })).toBeHidden()
  })

  test('DataTable: thẻ dưới md, bảng từ md', async ({ page }, info) => {
    await login(page, 'owner', '/products')
    const vp = viewportOf(info)
    if (vp === 'phone') {
      await expect(page.getByTestId('datatable-cards')).toBeVisible()
      await expect(page.getByRole('table')).toHaveCount(0)
      await expect(page.getByTestId('datatable-cards').getByText('Sữa Meiji số 0 800g')).toBeVisible()
    } else {
      await expect(page.getByRole('table', { name: 'Danh sách sản phẩm' })).toBeVisible()
      await expect(page.getByRole('columnheader', { name: 'Giá bán' })).toBeVisible()
    }
    await expectNoHorizontalScroll(page)
  })

  test('tìm không dấu "mej 0" ra Meiji số 0', async ({ page }) => {
    await login(page, 'owner', '/products')
    await page.getByRole('searchbox', { name: 'Tìm sản phẩm' }).fill('mej 0')
    await expect(page.getByText('Sữa Meiji số 0 800g')).toBeVisible()
    await expect(page.getByText('Bỉm Merries quần M58')).toHaveCount(0)
  })

  test('Tổng quan: tab cận date lọc đúng nhóm', async ({ page }) => {
    await login(page, 'owner')
    await expect(page.getByRole('tab', { name: /Dưới 90 ngày · 3/ })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText('MJ2405A')).toBeVisible()
    await page.getByRole('tab', { name: /Đã hết hạn/ }).click()
    await expect(page.getByText('MJ9-2410')).toBeVisible()
    await expect(page.getByText('MJ2405A')).toHaveCount(0)
    await expectNoHorizontalScroll(page)
  })

  test('M-04: vùng chạm ≥ 44px, chữ ≥ 14px trên điều hướng, nút, ô nhập', async ({ page }, info) => {
    test.skip(viewportOf(info) === 'desktop', 'tiêu chí cảm ứng cho điện thoại/tablet')
    await login(page, 'owner', '/products')
    await expect(page.getByRole('heading', { name: 'Sản phẩm', level: 1 })).toBeVisible()
    await expect(page.getByText('Sữa Meiji số 0 800g').first()).toBeVisible()
    const targets = page.locator('main button:visible, main input:visible, header button:visible, nav a:visible, nav button:visible')
    const n = await targets.count()
    expect(n).toBeGreaterThanOrEqual(3)
    for (let i = 0; i < n; i++) {
      const el = targets.nth(i)
      const box = await el.boundingBox()
      const label = (await el.getAttribute('aria-label')) ?? (await el.innerText()).trim()
      expect(box!.height, `chiều cao "${label}"`).toBeGreaterThanOrEqual(44)
      const fs = await el.evaluate((e) => parseFloat(getComputedStyle(e).fontSize))
      expect(fs, `cỡ chữ "${label}"`).toBeGreaterThanOrEqual(14)
    }
  })
})
