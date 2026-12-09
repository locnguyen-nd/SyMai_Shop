import { expect, test } from '@playwright/test'
import { noHScroll } from './helpers'

/** P-05: quay lấy số (B) và vòng quay (A) trên mock. SĐT kịch bản: đuôi 1111 voucher, 2222 không trúng, 4444 điểm, 3333 hiện vật, 0000 hết lượt. */
async function takeNumber(page: import('@playwright/test').Page, phone: string) {
  await page.getByLabel('Họ và tên').fill('Nguyễn Văn An')
  await page.getByRole('textbox', { name: 'Số điện thoại' }).fill(phone)
  await page.getByRole('checkbox').check()
  await page.getByRole('button', { name: 'Lấy số may mắn' }).click()
}

test.describe('Quay lấy số (B)', () => {
  test('lấy số, popup nhắc chụp màn hình, tải ảnh, gọi lại ra đúng số cũ', async ({ page }) => {
    await page.goto('/lay-so')
    await expect(page.getByTestId('campaign-name')).toContainText('Quay số trúng quà')
    await noHScroll(page)
    await takeNumber(page, '0912345678')
    const dlg = page.getByTestId('result-dialog')
    await expect(dlg.getByTestId('my-number')).toHaveText(/^\d{4}$/)
    await expect(dlg).toContainText('Hãy chụp màn hình lại số này')
    await expect(dlg.getByTestId('announce-line')).toContainText('Công bố tại cửa hàng')
    const number = (await dlg.getByTestId('my-number').textContent())!
    const [download] = await Promise.all([page.waitForEvent('download'), dlg.getByRole('button', { name: 'Tải ảnh số' }).click()])
    expect(download.suggestedFilename()).toBe(`so-du-thuong-${number}.png`)
    await dlg.getByRole('button', { name: 'Đóng' }).click()
    await expect(dlg).toBeHidden()

    await takeNumber(page, '+84912345678') // cùng SĐT, viết khác dạng
    await expect(page.getByTestId('result-dialog')).toContainText('đã lấy số rồi')
    await expect(page.getByTestId('result-dialog').getByTestId('my-number')).toHaveText(number)
  })

  test('thiếu đồng ý thể lệ hoặc SĐT sai thì báo lỗi, không gọi API', async ({ page }) => {
    await page.goto('/lay-so')
    await page.getByLabel('Họ và tên').fill('An')
    await page.getByRole('textbox', { name: 'Số điện thoại' }).fill('0912345678')
    await page.getByRole('button', { name: 'Lấy số may mắn' }).click()
    await expect(page.getByRole('alert')).toContainText('đồng ý')
    await page.getByRole('textbox', { name: 'Số điện thoại' }).fill('123')
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Lấy số may mắn' }).click()
    await expect(page.getByRole('alert')).toContainText('không hợp lệ')
  })

  test('kết quả: người trúng đã che SĐT; thể lệ hiện rules_text', async ({ page }) => {
    await page.goto('/lay-so/ket-qua')
    const list = page.getByRole('region', { name: 'Quay số Trung thu' }).getByTestId('winner-list')
    await expect(list).toContainText('Nồi chiên không dầu')
    await expect(list).toContainText('09****456')
    expect(await page.content()).not.toContain('0988123456')
    await noHScroll(page)
    await page.goto('/lay-so/the-le')
    await expect(page.getByTestId('rules-text')).toContainText('Thể lệ chương trình')
    await expect(page.getByTestId('legal-ref')).toHaveText('TB-1234/SCT-XTTM')
  })
})

test.describe('Vòng quay (A)', () => {
  async function check(page: import('@playwright/test').Page, phone: string) {
    await page.getByLabel('Số điện thoại đã mua hàng').fill(phone)
    await page.getByRole('button', { name: 'Kiểm tra lượt quay' }).click()
  }

  test('không có lượt: thông báo chung, không có nút quay', async ({ page }) => {
    await page.goto('/vong-quay')
    await expect(page.getByTestId('wheel-slice')).toHaveCount(6)
    await noHScroll(page)
    await check(page, '0912340000')
    await expect(page.getByTestId('check-result')).toContainText('chưa có lượt quay')
    await expect(page.getByTestId('spin-btn')).toHaveCount(0)
  })

  test('trúng voucher: dừng đúng ô, pháo giấy, mã voucher, sao chép, hạn dùng, tải ảnh', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => {})
    await page.goto('/vong-quay')
    await check(page, '0912341111')
    await expect(page.getByTestId('check-result')).toContainText('1 lượt quay')
    await page.getByTestId('spin-btn').click()
    const dlg = page.getByTestId('result-dialog')
    await expect(dlg.getByTestId('prize-name')).toHaveText('Voucher 20.000đ', { timeout: 15_000 })
    await expect(page.getByTestId('confetti')).toBeVisible()
    await expect(dlg.getByTestId('voucher-code')).toHaveText(/^[A-Z0-9]{8}$/)
    await expect(dlg.getByTestId('valid-until')).toContainText('Dùng đến')
    await expect(dlg.getByRole('button', { name: 'Dùng ngay' })).toBeVisible()
    await dlg.getByRole('button', { name: 'Sao chép' }).click()
    await expect(dlg.getByRole('button', { name: 'Đã chép' })).toBeVisible()
    const [dl] = await Promise.all([page.waitForEvent('download'), dlg.getByRole('button', { name: /Chụp màn hình/ }).click()])
    expect(dl.suggestedFilename()).toMatch(/^qua-[A-Z0-9]{8}\.png$/)
    // wheel_index quyết định ô dừng: ô 1 (Voucher 20.000đ) nằm dưới mũi tên
    const rot = Number(await page.getByTestId('wheel').getAttribute('data-rotation'))
    expect(await page.getByTestId('wheel').getAttribute('data-index')).toBe('1')
    expect(Math.round(((360 - (rot % 360)) % 360) / 60)).toBe(1) // 6 ô → mỗi ô 60°
    await dlg.getByRole('button', { name: 'Tra lại quà của tôi' }).click()
    await expect(page.getByTestId('my-prizes')).toContainText('Voucher 20.000đ')
  })

  test('không trúng: popup nhẹ nhàng với lời nhắn admin chỉnh', async ({ page }) => {
    await page.goto('/vong-quay')
    await check(page, '0912342222')
    await page.getByTestId('spin-btn').click()
    const dlg = page.getByTestId('result-dialog')
    await expect(dlg).toContainText('Chúc bạn may mắn lần sau', { timeout: 15_000 })
    await expect(dlg.getByTestId('lose-message')).toContainText('Cảm ơn mẹ đã tham gia')
    await expect(page.getByTestId('confetti')).toHaveCount(0)
    await dlg.getByRole('button', { name: 'Đóng' }).click()
    await check(page, '0912342222') // đã quay hết lượt
    await expect(page.getByTestId('check-result')).toContainText('chưa có lượt quay')
  })

  test('hiện vật: mã nhận quà và địa chỉ shop', async ({ page }) => {
    await page.goto('/vong-quay')
    await check(page, '0912343333')
    await page.getByTestId('spin-btn').click()
    const dlg = page.getByTestId('result-dialog')
    await expect(dlg.getByTestId('pickup-code')).toHaveText(/^[A-Z0-9]{8}$/, { timeout: 15_000 })
    await expect(dlg.getByTestId('pickup-box')).toContainText('Yên Thành')
  })

  test('prefers-reduced-motion: bỏ xoay và pháo giấy, hiện kết quả ngay', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await page.goto('/vong-quay')
    await check(page, '0912344444')
    const t0 = Date.now()
    await page.getByTestId('spin-btn').click()
    const dlg = page.getByTestId('result-dialog')
    await expect(dlg.getByTestId('points')).toContainText('+100 điểm', { timeout: 3_000 })
    expect(Date.now() - t0).toBeLessThan(3_000)
    await expect(page.getByTestId('confetti')).toHaveCount(0)
  })

  test('trang đặt hàng thành công có banner tới /vong-quay', async ({ page }) => {
    await page.addInitScript(() => sessionStorage.setItem('symai.lastOrder.v1', JSON.stringify({ code: 'SM2612080001', total: 100000, status: 'NEW' })))
    await page.goto('/dat-hang-thanh-cong')
    await expect(page.getByTestId('wheel-banner')).toBeVisible()
    await page.getByTestId('wheel-banner').click()
    await expect(page).toHaveURL(/\/vong-quay$/)
  })
})
