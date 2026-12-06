import { expect, test, type Page } from '@playwright/test'
import { expectNoHorizontalScroll, login } from './helpers'

/** Mã vạch đơn vị Lon của "Sữa Meiji số 0 800g" trong mock (packages/api/src/mock/data.ts). */
const MEIJI0_LON = '4902705000001'

async function createSession(page: Page, name: string) {
  await page.getByRole('button', { name: '+ Tạo phiên kiểm' }).click()
  await page.getByLabel('Tên phiên').fill(name)
  await page.getByLabel('Nhóm: Sữa bột').check()
  await page.getByRole('button', { name: 'Tạo & bắt đầu đếm' }).click()
  await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible()
  await expect(page.getByText('Đã đếm 0/6 lô')).toBeVisible()
}

async function scanProduct(page: Page, code: string, product: string) {
  const input = page.getByLabel('Mã vạch hoặc tên sản phẩm')
  await input.fill(code)
  await input.press('Enter') // máy quét Bluetooth gõ như bàn phím rồi Enter
  await expect(page.getByRole('heading', { name: product, level: 2 })).toBeVisible()
}

async function expectTouchTargets(page: Page) {
  const small = await page.evaluate(() =>
    Array.from(document.querySelectorAll('main button, main a, main input:not([type=checkbox])'))
      .filter((el) => (el as HTMLElement).offsetParent !== null)
      .map((el) => ({ t: (el.textContent || el.getAttribute('aria-label') || '').trim().slice(0, 30), h: el.getBoundingClientRect().height }))
      .filter((x) => x.h < 43.5),
  )
  expect(small, 'vùng chạm ≥ 44px').toEqual([])
}

test.describe('F-11 kiểm kho', () => {
  test('tạo phiên → quét → cộng dồn → hoàn tác → xem lệch → gửi duyệt → OWNER duyệt → tồn đổi', async ({ page }) => {
    await login(page, 'owner', '/stocktakes')
    await expect(page.getByRole('heading', { name: 'Kiểm kho', level: 1 })).toBeVisible()
    await createSession(page, 'Kiểm sữa bột e2e')
    await expectNoHorizontalScroll(page)

    await scanProduct(page, MEIJI0_LON, 'Sữa Meiji số 0 800g')
    await page.getByRole('radio', { name: /MJ2411C/ }).click()
    await expectNoHorizontalScroll(page)
    await expectTouchTargets(page)

    // +2 Lon
    await page.getByRole('button', { name: 'Tăng số lượng' }).click()
    await page.getByRole('button', { name: /Cộng 2 Lon vào lô MJ2411C/ }).click()
    await expect(page.getByRole('radio', { name: /MJ2411C.*đã đếm 2/ })).toBeVisible()
    await expect(page.getByText('Đã đếm 1/6 lô')).toBeVisible()

    // +3 Lon → cộng dồn 5
    await page.getByRole('button', { name: 'Tăng số lượng' }).click({ clickCount: 2 })
    await page.getByRole('button', { name: /Cộng 3 Lon vào lô MJ2411C/ }).click()
    await expect(page.getByRole('radio', { name: /MJ2411C.*đã đếm 5/ })).toBeVisible()

    // Hoàn tác lượt gần nhất → 2
    await page.getByRole('button', { name: 'Hoàn tác' }).click()
    await expect(page.getByRole('radio', { name: /MJ2411C.*đã đếm 2/ })).toBeVisible()

    // +1 Thùng (6 Lon) → 8
    await page.getByRole('radio', { name: 'Thùng ×6' }).click()
    await page.getByRole('button', { name: /Cộng 1 Thùng vào lô MJ2411C/ }).click()
    await expect(page.getByRole('radio', { name: /MJ2411C.*đã đếm 8/ })).toBeVisible()

    // Lô mới
    await page.getByRole('radio', { name: 'Lon', exact: true }).click()
    await page.getByRole('radio', { name: /Lô khác/ }).click()
    await page.getByLabel('Số lô').fill('MJNEW1')
    await page.getByLabel('HSD', { exact: true }).fill('2028-01-05')
    await page.getByRole('button', { name: /Cộng 1 Lon vào lô MJNEW1/ }).click()
    await expect(page.getByText('Đã đếm 2/7 lô')).toBeVisible()

    // Bảng lệch
    await page.getByRole('link', { name: /Xem lệch/ }).click()
    await expect(page.getByRole('heading', { name: /Lệch kiểm kê/, level: 1 })).toBeVisible()
    await expect(page.getByRole('button', { name: /Chỉ lệch \(2\)/ })).toBeVisible()
    const body = page.locator('main')
    await expect(body).toContainText('MJ2411C')
    await expect(body).toContainText('+3')
    await expect(body).toContainText('MJNEW1')
    await expectNoHorizontalScroll(page)
    await expectTouchTargets(page)
    await page.getByRole('button', { name: /Chưa đếm \(5\)/ }).click()
    await expect(body).toContainText('MJ2405A')

    // Gửi duyệt → OWNER duyệt
    await page.getByRole('button', { name: 'Gửi duyệt' }).click()
    await expect(page.getByText('Chờ duyệt', { exact: true }).first()).toBeVisible()
    await page.getByRole('radio', { name: 'Giữ nguyên tồn' }).click()
    await page.getByRole('button', { name: 'Duyệt & cập nhật tồn' }).click()
    await expect(page.getByText('Đã cập nhật tồn kho theo kết quả kiểm.')).toBeVisible()

    // Tồn đổi (lấy lại từ mock API)
    const items = await page.evaluate(async () => {
      const res = await fetch('/v1/inventory/batches?product_id=1', { headers: { Authorization: 'Bearer mock.2.1' } })
      return ((await res.json()) as { items: { batch_code: string; qty_on_hand: number }[] }).items
    })
    const qty = Object.fromEntries(items.map((b) => [b.batch_code, b.qty_on_hand]))
    expect(qty).toMatchObject({ MJ2411C: 8, MJ2405A: 3, MJNEW1: 1 })
  })

  test('scan trùng client_scan_id không cộng 2 lần; hai máy đếm song song không mất lượt', async ({ page, context }) => {
    await login(page, 'owner', '/stocktakes')
    await createSession(page, 'Kiểm song song')
    const stId = Number(new URL(page.url()).pathname.split('/').pop())

    const post = (p: Page, body: Record<string, unknown>) =>
      p.evaluate(
        async ({ stId, body }) => {
          const r = await fetch(`/v1/inventory/stocktakes/${stId}/scans`, {
            method: 'POST',
            headers: { Authorization: 'Bearer mock.2.1', 'Content-Type': 'application/json' },
            body: JSON.stringify(body),
          })
          return (await r.json()) as { counted_qty: number }
        },
        { stId, body },
      )
    const base = { unit_id: 101, batch_id: 2, qty: 2 }
    const id1 = crypto.randomUUID()
    expect((await post(page, { ...base, client_scan_id: id1 })).counted_qty).toBe(2)
    expect((await post(page, { ...base, client_scan_id: id1 })).counted_qty).toBe(2) // gửi lại → không cộng
    expect((await post(page, { ...base, client_scan_id: crypto.randomUUID() })).counted_qty).toBe(4)

    // Máy 2 (tab khác, cùng mock store) cộng tiếp vào cùng lô
    const second = await context.newPage()
    await second.goto('/stocktakes')
    await expect(second.getByRole('heading', { name: 'Kiểm kho', level: 1 })).toBeVisible() // MSW đã sẵn sàng
    expect((await post(second, { ...base, client_scan_id: crypto.randomUUID(), qty: 3 })).counted_qty).toBe(7)
    expect((await post(page, { ...base, client_scan_id: crypto.randomUUID(), qty: 1 })).counted_qty).toBe(8)
  })

  test('nhân viên gửi duyệt nhưng không thấy nút Duyệt; bảng lệch ẩn giá trị', async ({ page }) => {
    await login(page, 'staff', '/stocktakes')
    await createSession(page, 'Kiểm kho thủ kho')
    await page.getByRole('link', { name: /Xem lệch/ }).click()
    await page.getByRole('button', { name: 'Gửi duyệt' }).click()
    await expect(page.getByText(/Chờ chủ shop\/quản lý duyệt/)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Duyệt & cập nhật tồn' })).toHaveCount(0)
    await expectNoHorizontalScroll(page)
  })

  test('phiên đã gửi duyệt khóa đếm; nhân viên không thấy giá trị lệch/nút duyệt', async ({ page }) => {
    await login(page, 'staff', '/stocktakes')
    await createSession(page, 'Kiểm thu ngân')
    await page.getByRole('link', { name: /Xem lệch/ }).click()
    await expect(page.getByText('Giá trị lệch')).toHaveCount(0)
    await page.getByRole('button', { name: 'Gửi duyệt' }).click()
    await expect(page.getByRole('button', { name: 'Duyệt & cập nhật tồn' })).toHaveCount(0)
    await page.goBack()
    await expect(page.getByText(/Phiên đã khóa đếm/)).toBeVisible()
  })
})
