import { describe, expect, it } from 'vitest'
import { announceText, campaignErrorMessage, confettiPieces, pickCampaign, remainingText, shortenLabel, sliceAngle, sliceColors, slicePath, sliceUnderPointer, targetRotation, wrapText } from './campaigns'
import type { PublicCampaign } from '@symai/api'

describe('hình học vòng quay', () => {
  it('chia ô đều theo số giải, không theo tỉ lệ', () => {
    expect(sliceAngle(6)).toBe(60)
    expect(sliceAngle(5)).toBe(72)
  })
  it('targetRotation dừng đúng ô wheel_index với mọi n, index và độ lệch', () => {
    for (const n of [2, 3, 5, 6, 8, 12]) {
      for (let i = 0; i < n; i++) {
        for (const jitter of [-1, -0.4, 0, 0.7, 1]) {
          const r = targetRotation(123.4, i, n, 5, jitter)
          expect(sliceUnderPointer(r, n)).toBe(i)
        }
      }
    }
  })
  it('luôn quay tiến và đủ số vòng so với góc hiện tại', () => {
    let cur = 0
    for (let k = 0; k < 6; k++) {
      const next = targetRotation(cur, k % 4, 4, 5, 0)
      expect(next - cur).toBeGreaterThanOrEqual(5 * 360)
      cur = next
    }
  })
  it('slicePath tạo đường cung hợp lệ và cờ cung lớn khi chỉ có 1-2 ô', () => {
    expect(slicePath(0, 6, 100)).toMatch(/^M0 0 L.+A100 100 0 0 1 .+Z$/)
    expect(slicePath(0, 1, 100)).toContain('0 1 1')
  })
  it('hai ô kề nhau (kể cả ô cuối - ô đầu) khác màu', () => {
    for (let n = 2; n <= 12; n++) {
      const c = sliceColors(n)
      for (let i = 0; i < n; i++) expect(c[i].bg).not.toBe(c[(i + 1) % n].bg)
    }
  })
  it('rút gọn tên giải dài', () => {
    expect(shortenLabel('Voucher 20.000đ')).toBe('Voucher 20.000đ')
    expect(shortenLabel('Bộ bình sữa Pigeon cao cấp 240ml').length).toBeLessThanOrEqual(16)
  })
})

describe('thông báo và thời gian', () => {
  it('ánh xạ lỗi API sang lời nhắn chung', () => {
    expect(campaignErrorMessage({ status: 429, code: 'RATE_LIMITED' })).toContain('quá nhanh')
    expect(campaignErrorMessage({ status: 409, code: 'NO_SPIN_AVAILABLE' })).toContain('chưa có lượt')
    expect(campaignErrorMessage({ status: 409, code: 'NUMBERS_EXHAUSTED' })).toContain('hết')
    expect(campaignErrorMessage({ status: 422, fieldErrors: { phone: 'Nhập số điện thoại 10 số' } })).toBe('Nhập số điện thoại 10 số')
    expect(campaignErrorMessage({ status: 0, code: 'NETWORK_ERROR' })).toContain('kết nối')
    expect(campaignErrorMessage(null)).toContain('lỗi')
  })
  it('còn bao lâu', () => {
    const now = Date.parse('2026-12-08T00:00:00Z')
    expect(remainingText('2026-12-08T20:05:30Z', now)).toBe('Còn 20 giờ 5 phút')
    expect(remainingText('2026-12-10T05:00:00Z', now)).toBe('Còn 2 ngày 5 giờ')
    expect(remainingText('2026-12-08T00:30:00Z', now)).toBe('Còn 30 phút')
    expect(remainingText('2026-12-07T00:00:00Z', now)).toBe('Đã hết hạn')
  })
  it('ngày công bố theo giờ Việt Nam', () => {
    expect(announceText('2026-12-31T05:00:00Z')).toContain('12:00')
    expect(announceText('2026-12-31T05:00:00Z')).toContain('31/12/2026')
    expect(announceText(null)).toContain('thông báo')
  })
})

describe('chọn chương trình và tiện ích', () => {
  const c = (o: Partial<PublicCampaign>): PublicCampaign =>
    ({ id: 1, kind: 'NUMBER', slug: 's', name: 'n', intro: null, banner_url: null, rules_text: '', legal_ref: null, starts_at: '', ends_at: '', announce_at: null, announced_at: null, number_min: 1, number_max: 9, prizes: [], ...o }) as PublicCampaign
  it('ưu tiên chương trình đang chạy hơn chương trình đã công bố', () => {
    const list = [c({ id: 4, announced_at: '2026-12-01T00:00:00Z' }), c({ id: 1 }), c({ id: 2, kind: 'WHEEL' })]
    expect(pickCampaign(list, 'NUMBER')?.id).toBe(1)
    expect(pickCampaign(list, 'WHEEL')?.id).toBe(2)
    expect(pickCampaign([c({ id: 4, announced_at: 'x' })], 'NUMBER')?.id).toBe(4)
    expect(pickCampaign([], 'WHEEL')).toBeUndefined()
  })
  it('pháo giấy xác định theo rand tiêm vào', () => {
    const p = confettiPieces(10, () => 0.5)
    expect(p).toHaveLength(10)
    expect(p.every((x) => x.left === 50 && x.size >= 6)).toBe(true)
  })
  it('wrapText ngắt dòng theo độ rộng', () => {
    const lines = wrapText('một hai ba bốn năm sáu', 10, (s) => s.length)
    expect(lines.every((l) => l.length <= 10 || !l.includes(' '))).toBe(true)
    expect(lines.join(' ')).toBe('một hai ba bốn năm sáu')
  })
})
