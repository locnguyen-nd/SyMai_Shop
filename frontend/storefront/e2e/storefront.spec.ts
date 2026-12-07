import { expect, test, type Page } from '@playwright/test'
import { expectTouchTargets, noHScroll } from './helpers'

type Vp = 'phone' | 'tablet' | 'desktop'
const vp = (i: { project: { name: string } }) => i.project.name as Vp

async function openCatalog(page: Page) {
  await page.goto('/danh-muc')
  await expect(page.getByTestId('result-count')).toHaveText(/8 sản phẩm/)
}

async function openFilters(page: Page, v: Vp) {
  const panel = page.getByRole('complementary', { name: 'Bộ lọc' })
  if (v !== 'desktop' && !(await panel.isVisible())) {
    await page.getByRole('button', { name: /^Bộ lọc/ }).click()
  }
  await expect(page.getByRole('complementary', { name: 'Bộ lọc' })).toBeVisible()
}

async function addFromCard(page: Page, name: string) {
  await page.getByRole('button', { name: `Thêm ${name} vào giỏ` }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Đã thêm' })).toBeVisible()
}


test.describe('Storefront F-04', () => {
  test.beforeEach(async ({ context }) => {
    await context.clearCookies()
  })

  test('trang chủ: hero, danh mục, SP nổi bật; không cuộn ngang; vùng chạm', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Sữa')
    await expect(page.getByRole('heading', { name: 'Sản phẩm nổi bật' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Sữa bột' }).first()).toBeVisible()
    await noHScroll(page)
    await expectTouchTargets(page)
    // lưới: 2 cột mobile, 4 cột desktop
    const cols = await page.getByTestId('best-sellers').evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length)
    const w = page.viewportSize()!.width
    expect(cols).toBe(w >= 1024 ? 4 : 2)
  })

  test('duyệt → lọc → thêm giỏ → checkout COD → thành công', async ({ page }, info) => {
    const v = vp(info)
    await openCatalog(page)
    await noHScroll(page)
    await expectTouchTargets(page)

    // lọc theo danh mục + tuổi
    await page.getByRole('button', { name: 'Sữa bột', exact: true }).click()
    await expect(page.getByTestId('result-count')).toHaveText(/4 sản phẩm/)
    await page.getByRole('button', { name: '0-6M', exact: true }).click()
    await expect(page.getByTestId('result-count')).toHaveText(/3 sản phẩm/)
    await page.getByRole('button', { name: '0-6M', exact: true }).click()

    // lọc theo hãng
    await openFilters(page, v)
    await page.getByRole('checkbox', { name: /Meiji/ }).check()
    await expect(page.getByTestId('result-count')).toHaveText(/2 sản phẩm/)
    await page.getByRole('checkbox', { name: /Meiji/ }).uncheck()
    // lọc theo khoảng giá
    await page.getByRole('radio', { name: /Dưới 200\.000đ/ }).check()
    await expect(page.getByTestId('result-count')).toHaveText(/0 sản phẩm/)
    await page.getByRole('button', { name: 'Xóa bộ lọc' }).click()
    await page.getByRole('button', { name: 'Tất cả', exact: true }).click()

    // bỉm size M
    await page.getByRole('button', { name: 'Bỉm/Tã', exact: true }).click()
    await openFilters(page, v)
    await page.getByRole('button', { name: 'M', exact: true }).click()
    await expect(page.getByTestId('result-count')).toHaveText(/1 sản phẩm/)
    await addFromCard(page, 'Bỉm Merries quần M58')
    await expect(page.getByTestId('cart-count').first()).toHaveText('1')

    // vào trang chi tiết Meiji số 0, chọn Thùng, thêm 1
    await page.goto('/san-pham/sua-meiji-so-0-800g')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sữa Meiji số 0 800g')
    await expect(page.getByText('Date xa T12/2027').first()).toBeVisible()
    await expect(page.getByText('Giá thùng tiết kiệm')).toBeVisible()
    await page.getByRole('radio', { name: /Thùng/ }).check()
    await expect(page.getByTestId('price')).toHaveText('3.000.000đ')
    await expect(page.getByText('Tiết kiệm 120.000đ')).toBeVisible()
    const zalo = page.getByRole('link', { name: 'Hỏi Zalo' })
    expect(await zalo.getAttribute('href')).toContain(encodeURIComponent('Sữa Meiji số 0 800g'))
    await page.getByRole('button', { name: 'Thêm vào giỏ' }).click()
    await expect(page.getByRole('status')).toContainText('Đã thêm vào giỏ')
    await noHScroll(page)
    await expectTouchTargets(page)

    // giỏ + checkout COD
    await page.getByRole('link', { name: 'Giỏ hàng' }).first().click()
    await expect(page).toHaveURL(/\/gio-hang/)
    await expect(page.getByTestId('total')).toHaveText('3.520.000đ')
    await noHScroll(page)
    await expectTouchTargets(page)

    // validate
    await page.getByRole('button', { name: 'Đặt hàng' }).click()
    await expect(page.getByText('Vui lòng nhập họ tên')).toBeVisible()
    await page.getByLabel('Họ tên').fill('Nguyễn Thị Lan')
    await page.getByLabel('Số điện thoại').fill('0212 345 678')
    await page.getByRole('button', { name: 'Đặt hàng' }).click()
    await expect(page.getByText(/Số điện thoại không hợp lệ/)).toBeVisible()
    await page.getByLabel('Số điện thoại').fill('0912 345 678')
    await page.getByRole('button', { name: 'Đặt hàng' }).click()
    await expect(page.getByText('Vui lòng nhập địa chỉ giao hàng')).toBeVisible()
    await page.getByLabel('Địa chỉ giao').fill('12 Lê Lợi, P.1, TP. Vinh')
    await page.getByRole('radio', { name: 'COD' }).check()
    await page.getByRole('button', { name: 'Đặt hàng' }).click()

    await expect(page).toHaveURL(/\/dat-hang-thanh-cong/)
    await expect(page.getByRole('heading', { name: 'Đặt hàng thành công!' })).toBeVisible()
    await expect(page.getByTestId('order-code')).toHaveText(/^SM\d{10}$/)
    await expect(page.getByRole('img', { name: 'Mã VietQR' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Gửi mã đơn qua Zalo' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Gửi qua Messenger' })).toBeVisible()
    await noHScroll(page)
    await expectTouchTargets(page)

    // giỏ đã xóa, thông tin được nhớ cho lần sau
    await page.goto('/gio-hang')
    await expect(page.getByText('Giỏ hàng đang trống')).toBeVisible()
    const saved = await page.evaluate(() => localStorage.getItem('symai.contact.v1'))
    expect(saved).toContain('Nguyễn Thị Lan')
  })

  test('checkout chuyển khoản hiện VietQR + STK + nội dung = mã đơn; nhận tại shop không cần địa chỉ', async ({ page }) => {
    await page.goto('/san-pham/bim-bobby-so-sinh-nb70')
    await page.getByRole('button', { name: 'Thêm vào giỏ' }).click()
    await expect(page.getByRole('status')).toContainText('Đã thêm vào giỏ')
    await page.goto('/gio-hang')
    await page.getByLabel('Họ tên').fill('Anh Minh')
    await page.getByLabel('Số điện thoại').fill('0987654321')
    await page.getByRole('radio', { name: 'Lấy tại shop' }).check()
    await expect(page.getByLabel('Địa chỉ giao')).toHaveCount(0)
    await page.getByRole('radio', { name: 'Chuyển khoản' }).check()
    await page.getByRole('button', { name: 'Đặt hàng' }).click()
    await expect(page).toHaveURL(/\/dat-hang-thanh-cong/)
    const code = (await page.getByTestId('order-code').textContent())!
    await expect(page.getByRole('img', { name: 'Mã VietQR' })).toBeVisible()
    const qr = page.getByRole('region', { name: 'Chuyển khoản' })
    await expect(qr).toContainText('0123456789')
    await expect(qr).toContainText('165.000đ')
    await expect(qr).toContainText(code)
    await expect(page.getByRole('button', { name: 'Sao chép mã đơn' })).toBeVisible()
    await noHScroll(page)
  })

  test('409 OUT_OF_STOCK: đánh dấu dòng hết hàng, chặn đặt, sửa rồi đặt lại được', async ({ page }) => {
    await page.goto('/san-pham/bim-huggies-dan-l68')
    for (let i = 0; i < 2; i++) await page.getByRole('button', { name: 'Tăng' }).click() // qty 3 > tồn mock 2
    await page.getByRole('button', { name: 'Thêm vào giỏ' }).click()
    await expect(page.getByRole('status')).toContainText('Đã thêm vào giỏ')
    await page.goto('/gio-hang')
    await page.getByLabel('Họ tên').fill('Chị Hoa')
    await page.getByLabel('Số điện thoại').fill('0912345678')
    await page.getByLabel('Địa chỉ giao').fill('12 Lê Lợi')
    await page.getByRole('button', { name: 'Đặt hàng' }).click()
    await expect(page).toHaveURL(/\/gio-hang/)
    const line = page.locator('li[data-oos="true"]')
    await expect(line).toBeVisible()
    await expect(line).toContainText('Chỉ còn 2')
    await expect(page.getByRole('button', { name: 'Đặt hàng' })).toBeDisabled()
    // giảm còn 2 → hết đánh dấu → đặt được
    await page.getByRole('button', { name: /^Giảm Bỉm Huggies/ }).click()
    await expect(page.locator('li[data-oos="true"]')).toHaveCount(0)
    await page.getByRole('button', { name: 'Đặt hàng' }).click()
    await expect(page).toHaveURL(/\/dat-hang-thanh-cong/)
  })

  test('SP hết hàng: không thêm được vào giỏ', async ({ page }) => {
    await openCatalog(page)
    await expect(page.getByRole('button', { name: /^Sữa Morinaga.* đã hết hàng$/ })).toBeDisabled()
    await page.getByRole('link', { name: /Morinaga/ }).first().click()
    await expect(page.getByRole('button', { name: 'Hết hàng' })).toBeDisabled()
  })

  test('SEO: title, canonical, OG, schema.org Product', async ({ page }) => {
    await page.goto('/san-pham/sua-meiji-so-0-800g')
    await expect(page).toHaveTitle(/Sữa Meiji số 0 800g \| Sỹ Mai Shop/)
    expect(await page.locator('link[rel=canonical]').getAttribute('href')).toBe('https://shop.symaishop.vn/san-pham/sua-meiji-so-0-800g')
    expect(await page.locator('meta[property="og:title"]').getAttribute('content')).toContain('Meiji')
    const ld = JSON.parse((await page.locator('script[type="application/ld+json"]').first().textContent())!)
    expect(ld['@type']).toBe('Product')
    expect(ld.offers[0].priceCurrency).toBe('VND')
  })

  test('điều hướng: bottom nav (mobile) / header ngang (desktop); nút nổi Zalo/Messenger', async ({ page }, info) => {
    await page.goto('/')
    const w = page.viewportSize()!.width
    if (w < 768) {
      await expect(page.getByRole('navigation', { name: 'Điều hướng nhanh' })).toBeVisible()
      await expect(page.getByRole('navigation', { name: 'Danh mục chính' })).toBeHidden()
    } else {
      await expect(page.getByRole('navigation', { name: 'Danh mục chính' })).toBeVisible()
      await expect(page.getByRole('navigation', { name: 'Điều hướng nhanh' })).toBeHidden()
    }
    await page.getByRole('button', { name: 'Chat với shop' }).click()
    await expect(page.getByRole('link', { name: 'Chat Zalo' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Chat Messenger' })).toBeVisible()
    void info
  })
})
