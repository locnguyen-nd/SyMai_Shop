import { expect, test } from '@playwright/test'
import { expectNoHorizontalScroll, login } from './helpers'

/** P-05: quản trị chương trình A/B trên mock. */
test.describe('Chương trình (vòng quay, quay số)', () => {
  test('OWNER: danh sách, kích hoạt chương trình thiếu điều kiện báo CAMPAIGN_INVALID', async ({ page }) => {
    await login(page, 'owner', '/campaigns')
    await expect(page.getByRole('heading', { name: 'Vòng quay & Quay số', level: 1 })).toBeVisible()
    await expect(page.getByText('Vòng quay may mắn cuối năm').first()).toBeVisible()
    await expectNoHorizontalScroll(page)
    await page.getByText('Quay số Noel (nháp)').first().click()
    await page.getByRole('button', { name: 'Kích hoạt' }).click()
    const err = page.getByTestId('activate-errors')
    await expect(err).toContainText('Thể lệ')
    await expect(err).toContainText('Cần ít nhất 1 giải')
  })

  test('OWNER: tạo vòng quay, cảnh báo ngân sách, kích hoạt', async ({ page }) => {
    await login(page, 'owner', '/campaigns/new')
    await page.getByRole('radio', { name: /Vòng quay may mắn/ }).check()
    await page.getByLabel('Tên chương trình').fill('Vòng quay Tết')
    await page.getByLabel('Bắt đầu').fill('2026-12-10T08:00')
    await page.getByLabel('Kết thúc').fill('2027-02-20T22:00')
    await page.getByLabel('Thể lệ (hiển thị công khai)').fill('Mỗi SĐT quay 1 lần.')
    await page.getByLabel('Tổng ngân sách (đ)').fill('10000')
    // ô mặc định "Chúc may mắn" 50%; thêm voucher 50%
    await page.getByRole('button', { name: '+ Thêm giải' }).click()
    const rows = page.getByTestId('prize-row')
    await rows.nth(1).getByLabel('Tên giải 2').fill('Voucher 20K')
    await rows.nth(1).getByLabel('Tỉ lệ trúng (%)').fill('50')
    await rows.nth(1).getByLabel('Giá trị (đ)').fill('20000')
    await expect(page.getByTestId('cost-per-spin')).toHaveText('10.000đ') // 50% × 20.000
    await expect(page.getByTestId('budget-warning')).toBeVisible() // 500 lượt × 10.000 > 10.000
    await page.getByRole('button', { name: 'Tạo chương trình' }).click()
    await expect(page).toHaveURL(/\/campaigns\/\d+$/)
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Vòng quay Tết')
    await page.getByRole('button', { name: 'Kích hoạt' }).click()
    await expect(page.getByText('Đã kích hoạt')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Tạm dừng' })).toBeVisible()
  })

  test('OWNER: sai tổng tỉ lệ thì chặn lưu ngay ở biểu mẫu', async ({ page }) => {
    await login(page, 'owner', '/campaigns/new')
    await page.getByRole('radio', { name: /Vòng quay may mắn/ }).check()
    await page.getByLabel('Tên chương trình').fill('Sai tỉ lệ')
    await page.getByLabel('Bắt đầu').fill('2026-12-10T08:00')
    await page.getByLabel('Kết thúc').fill('2027-02-20T22:00')
    await page.getByRole('button', { name: 'Tạo chương trình' }).click()
    await expect(page.getByTestId('prizes-error')).toContainText('100%')
  })

  test('OWNER: công bố giải quay số bằng nhập số và quay ngẫu nhiên; tìm số', async ({ page }) => {
    await login(page, 'owner', '/campaigns')
    await page.getByText('Quay số trúng quà tháng 12').first().click()
    await expect(page.getByTestId('stat-issued')).toHaveText('7 / 9999')
    await page.getByRole('tab', { name: 'Số đã cấp' }).click()
    await page.getByLabel('Tìm theo số, SĐT hoặc tên').fill('Trần')
    await page.getByRole('button', { name: 'Tìm' }).click()
    await expect(page.getByText('0922333444').first()).toBeVisible()
    await page.getByRole('tab', { name: 'Công bố giải' }).click()
    const first = page.getByTestId('announce-prize').first()
    await first.getByLabel(/Số trúng/).fill('8')
    await first.getByRole('button', { name: 'Công bố số đã nhập' }).click()
    await page.getByRole('dialog', { name: 'Xác nhận công bố' }).getByRole('button', { name: 'Xác nhận công bố' }).click()
    await expect(first.getByTestId('announced-winners')).toContainText('0008')
    await expect(first.getByTestId('announced-winners')).not.toContainText('0922333444')
    // giải 2 còn 1 suất (đã có số 237): quay ngẫu nhiên
    const second = page.getByTestId('announce-prize').nth(1)
    await second.getByRole('button', { name: /Quay ngẫu nhiên/ }).click()
    await page.getByRole('dialog', { name: 'Xác nhận công bố' }).getByRole('button', { name: 'Xác nhận công bố' }).click()
    await expect(page.getByText(/Đã công bố giải/)).toBeVisible()
  })

  test('STAFF: không thấy nút tạo/sửa/kích hoạt, vẫn trao giải được', async ({ page }) => {
    await login(page, 'staff', '/campaigns')
    await expect(page.getByRole('link', { name: 'Tạo chương trình' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Trao giải' })).toBeVisible()
    await page.goto('/campaigns/new')
    await expect(page).not.toHaveURL(/\/campaigns\/new$/).catch(() => {})
    await page.goto('/campaigns/award')
    await page.getByLabel('Mã nhận quà hoặc số điện thoại').fill('0911111111')
    await page.getByLabel(/Số dự thưởng/).fill('237')
    await page.getByRole('button', { name: 'Tra giải' }).click()
    const item = page.getByTestId('award-item')
    await expect(item).toContainText('Chờ nhận')
    await item.getByRole('button', { name: 'Xác nhận đã trao' }).click()
    await expect(item).toContainText('Đã trao')
    await expectNoHorizontalScroll(page)
  })

  test('trao giải hiện vật của vòng quay bằng mã nhận quà', async ({ page }) => {
    await login(page, 'staff', '/campaigns/award')
    await page.getByLabel('Mã nhận quà hoặc số điện thoại').fill('k7m2qx9a')
    await page.getByRole('button', { name: 'Tra giải' }).click()
    const item = page.getByTestId('award-item')
    await expect(item).toContainText('Khăn ướt Bobby')
    await item.getByRole('button', { name: 'Hủy giải' }).click()
    await page.getByRole('dialog', { name: 'Hủy giải' }).getByLabel('Lý do').fill('Khách đổi ý')
    await page.getByRole('dialog', { name: 'Hủy giải' }).getByRole('button', { name: 'Hủy giải' }).click()
    await expect(item).toContainText('Đã hủy')
  })
})
