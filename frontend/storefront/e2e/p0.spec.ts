import { expect, test } from '@playwright/test'

/** P0 storefront (hardening, catalog lazy, ship, SEO). Chạy trên bản build mock. */
test.describe('Storefront P0', () => {
  test('catalog: HTML chỉ nhúng ≤ 24 SP, tìm kiếm tải chỉ mục lười', async ({ page }) => {
    const reqs: string[] = []
    page.on('request', (r) => reqs.push(new URL(r.url()).pathname))
    await page.goto('/danh-muc')
    await expect(page.getByTestId('result-count')).toHaveText(/8 sản phẩm/)
    expect(reqs).not.toContain('/catalog/index.json')
    await page.locator('#q').fill('meiji')
    await expect.poll(() => reqs.includes('/catalog/index.json')).toBe(true)
    await expect(page.getByTestId('result-count')).not.toHaveText(/^8 sản phẩm/)
  })

  test('catalog: JSON chỉ mục và shard tồn tại', async ({ request }) => {
    const idx = await (await request.get('/catalog/index.json')).json()
    expect(Array.isArray(idx)).toBe(true)
    expect(idx.length).toBeGreaterThan(0)
    const shard = await (await request.get(`/catalog/${idx[0].h}.json`)).json()
    expect(shard.some((p: { slug: string }) => p.slug === idx[0].s)).toBe(true)
  })

  test('miễn phí giao hàng, không còn "báo sau"', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByText('Miễn phí giao hàng').first()).toBeVisible()
    expect(await page.content()).not.toContain('báo sau')
  })

  test('thông tin shop thật, không còn placeholder', async ({ page }) => {
    await page.goto('/gioi-thieu')
    const html = await page.content()
    expect(html).toContain('0965789728')
    expect(html).toContain('Yên Thành')
    expect(html).not.toContain('0900 000 000')
    expect(html).not.toContain('cập nhật sau')
  })

  test('trang tĩnh không tải React (chính sách, kiến thức)', async ({ page }) => {
    const scripts: string[] = []
    page.on('request', (r) => r.resourceType() === 'script' && scripts.push(r.url()))
    await page.goto('/chinh-sach/doi-tra')
    await page.waitForLoadState('networkidle')
    expect(scripts.filter((s) => /client|react/i.test(s))).toEqual([])
    // huy hiệu giỏ vẫn cập nhật bằng script vanilla
    await page.evaluate(() => localStorage.setItem('symai.cart.v1', JSON.stringify([{ unit_id: 1, slug: 'x', name: 'x', unit_name: 'Lon', price: 1, image: '', qty: 3 }])))
    await page.reload()
    await expect(page.getByTestId('cart-count').first()).toHaveText('3')
  })

  test('noindex cho tra cứu/điểm, JSON-LD trang SP có BreadcrumbList và shippingDetails', async ({ page }) => {
    await page.goto('/tra-cuu-don')
    await expect(page.locator('meta[name=robots]')).toHaveAttribute('content', /noindex/)
    await page.goto('/danh-muc')
    const first = await page.getByTestId('product-link').first().getAttribute('href')
    await page.goto(first!)
    const ld = (await page.locator('script[type="application/ld+json"]').allTextContents()).join('\n')
    expect(ld).toContain('BreadcrumbList')
    expect(ld).toContain('OfferShippingDetails')
    expect(ld).toContain('"itemCondition"')
  })

  test('ô tìm kiếm có ở header mobile', async ({ page }, info) => {
    test.skip(info.project.name === 'desktop', 'mobile/tablet')
    await page.goto('/')
    await expect(page.locator('#hdr-q-m')).toBeVisible()
  })

  test('OG mặc định là PNG', async ({ page }) => {
    await page.goto('/')
    await expect(page.locator('meta[property="og:image"]')).toHaveAttribute('content', /og-default\.png$/)
  })
})
