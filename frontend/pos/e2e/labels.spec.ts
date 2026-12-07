import { expect, test } from '@playwright/test'
import { expectNoHorizontalScroll, login, openMenu, viewportOf } from './helpers'

/** TASK-S-02 trên mock MSW (360–1366px qua 3 project). */
test.describe('Nhãn sản phẩm (S-02)', () => {
  test('AC1/AC2/AC3: OWNER xem 3 nhãn hệ thống, đổi thứ tự, thêm nhãn có xem trước, xóa có cảnh báo', async ({ page }) => {
    await login(page, 'owner', '/labels')
    await expect(page.getByRole('heading', { name: 'Nhãn sản phẩm', level: 1 })).toBeVisible()
    const rows = page.getByTestId('label-row')
    await expect(rows).toHaveCount(3)
    await expect(rows.first()).toContainText('Date xa')
    await expectNoHorizontalScroll(page)

    // Đổi thứ tự bằng nút ↓ (lưu qua PUT /admin/labels/order)
    await page.getByRole('button', { name: 'Chuyển xuống: Date xa' }).click()
    await expect(page.getByText('Đã lưu thứ tự')).toBeVisible()
    await expect(rows.first()).toContainText('Tặng quà')

    // Thêm nhãn: xem trước cập nhật tức thì
    await page.getByRole('button', { name: '+ Thêm nhãn' }).click()
    const dlg = page.getByRole('dialog', { name: 'Thêm nhãn' })
    await dlg.getByRole('textbox', { name: 'Tên nhãn', exact: true }).fill('Mới về')
    await dlg.getByRole('radio', { name: 'Mới về', exact: true }).click()
    await dlg.getByRole('radio', { name: 'Tím' }).click()
    const preview = dlg.getByTestId('label-preview')
    await expect(preview.getByRole('img', { name: 'Mới về' })).toBeVisible()
    await expect(dlg.getByLabel('Mã (không đổi được sau khi tạo)')).toHaveValue('MOI_VE')
    // bàn phím trong lưới icon
    await dlg.getByRole('radio', { name: 'Mới về', exact: true }).press('ArrowRight')
    await expect(dlg.getByRole('radio', { checked: true }).first()).toBeVisible()
    await dlg.getByRole('button', { name: 'Lưu' }).click()
    await expect(rows).toHaveCount(4)
    await expect(page.getByText('Mới về').first()).toBeVisible()

    // Xóa nhãn hệ thống: không có nút
    await expect(page.getByRole('button', { name: 'Xóa nhãn Tặng quà' })).toHaveCount(0)
    // Xóa nhãn mới chưa gán SP
    await page.getByRole('button', { name: 'Xóa nhãn Mới về' }).click()
    await page.getByRole('button', { name: 'Xóa vĩnh viễn' }).click()
    await expect(rows).toHaveCount(3)
  })

  test('AC3: nhãn đang gán SP → cảnh báo, mặc định "Tắt nhãn"', async ({ page }, info) => {
    await login(page, 'owner', '/labels')
    // Tạo nhãn, gán cho SP rồi xóa
    await page.getByRole('button', { name: '+ Thêm nhãn' }).click()
    const dlg = page.getByRole('dialog', { name: 'Thêm nhãn' })
    await dlg.getByRole('textbox', { name: 'Tên nhãn', exact: true }).fill('Hàng mới')
    await dlg.getByRole('button', { name: 'Lưu' }).click()
    // Điều hướng trong app (page.goto sẽ nạp lại trang và mất dữ liệu mock trong bộ nhớ).
    await (await openMenu(page, viewportOf(info))).getByRole('link', { name: 'Sản phẩm', exact: true }).click()
    await page.getByLabel('Chọn Sữa Meiji số 0 800g').check()
    await page.getByLabel('Nhãn', { exact: true }).last().selectOption({ label: 'Hàng mới' })
    await page.getByRole('button', { name: 'Gán nhãn' }).click()
    await expect(page.getByText(/Đã gán cho 1 sản phẩm/)).toBeVisible()
    await (await openMenu(page, viewportOf(info))).getByRole('link', { name: 'Nhãn sản phẩm' }).click()
    await page.getByRole('button', { name: 'Xóa nhãn Hàng mới' }).click()
    await expect(page.getByText('Nhãn đang gán cho 1 sản phẩm.')).toBeVisible()
    await expect(page.getByRole('radio', { name: /Tắt nhãn/ })).toBeChecked()
  })

  test('AC4: STAFF chỉ đọc', async ({ page }) => {
    await login(page, 'staff', '/labels')
    await expect(page.getByTestId('label-row')).toHaveCount(3)
    await expect(page.getByRole('button', { name: '+ Thêm nhãn' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Sửa nhãn/ })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Xóa nhãn/ })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Chuyển/ })).toHaveCount(0)
    await expect(page.locator('[draggable="true"]')).toHaveCount(0)
  })

  test('AC5: form sản phẩm chọn nhãn bằng chip; nhãn tự động khóa', async ({ page }) => {
    await login(page, 'owner', '/products')
    await page.getByText('Sữa Meiji số 0 800g').first().click()
    await expect(page.getByText('Tự động theo hạn dùng')).toBeVisible()
    const chip = page.getByRole('button', { name: /Tặng quà/ })
    const before = await chip.getAttribute('aria-pressed')
    await chip.click()
    await expect(chip).toHaveAttribute('aria-pressed', before === 'true' ? 'false' : 'true')
    await page.getByRole('button', { name: 'Lưu nhãn' }).click()
    await expect(page.getByText('Đã lưu nhãn sản phẩm')).toBeVisible()
  })

  test('AC6: gán hàng loạt và lọc theo nhãn', async ({ page }) => {
    await login(page, 'staff', '/products')
    const boxes = page.getByRole('checkbox', { name: /^Chọn (?!tất cả)/ })
    await boxes.nth(0).check()
    await boxes.nth(1).check()
    await expect(page.getByText('Đã chọn 2 sản phẩm')).toBeVisible()
    await page.getByRole('region', { name: 'Gán nhãn hàng loạt' }).getByLabel('Nhãn').selectOption({ label: 'Tặng quà' })
    await page.getByRole('button', { name: 'Gán nhãn' }).click()
    await expect(page.getByText(/Đã gán cho \d+ sản phẩm/)).toBeVisible()
    await page.getByLabel('Nhãn', { exact: true }).first().selectOption({ label: 'Tặng quà' })
    await expect(page.getByRole('checkbox', { name: /^Chọn (?!tất cả)/ }).first()).toBeVisible()
    await expectNoHorizontalScroll(page)
  })
})
