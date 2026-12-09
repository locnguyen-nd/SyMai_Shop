import { describe, expect, it } from 'vitest'
import type { Campaign } from '@symai/api'
import {
  budgetInfo, canEditConditions, csvFileName, effectiveValue, emptyDraft, expectedCostPerSpin, lookupBody, newPrize, nextActions, parseNumbers, problemMessages, toDraft, toInput, toPrizeInputs,
  validateDraft, weightTotal, type Draft,
} from './logic'

const wheel = (o: Partial<Draft> = {}): Draft => ({
  ...emptyDraft('WHEEL'), name: 'Vòng quay', starts_at: '2026-12-10T08:00', ends_at: '2026-12-31T22:00', total_budget: '1000000',
  prizes: [
    { ...newPrize('NONE'), name: 'Chúc may mắn', weight: '60' },
    { ...newPrize('VOUCHER'), name: 'Voucher 20K', weight: '30', voucher_value: '20000', voucher_kind: 'AMOUNT' },
    { ...newPrize('POINTS'), name: '100 điểm', weight: '10', points: '100' },
  ],
  ...o,
})

describe('chi phí kỳ vọng', () => {
  it('giá trị hiệu lực: voucher AMOUNT = giá trị, điểm = điểm × 100đ, ưu tiên value_vnd nhập tay', () => {
    expect(effectiveValue({ kind: 'VOUCHER', voucher_kind: 'AMOUNT', voucher_value: '20000', value_vnd: '', points: '' })).toBe(20000)
    expect(effectiveValue({ kind: 'POINTS', voucher_kind: 'AMOUNT', voucher_value: '', value_vnd: '', points: '100' })).toBe(10000)
    expect(effectiveValue({ kind: 'VOUCHER', voucher_kind: 'PERCENT', voucher_value: '10', value_vnd: '50000', points: '' })).toBe(50000)
    expect(effectiveValue({ kind: 'NONE', voucher_kind: 'AMOUNT', voucher_value: '', value_vnd: '', points: '' })).toBe(0)
  })
  it('chi phí/lượt = Σ tỉ lệ% × giá trị; ngân sách đủ bao nhiêu lượt; cảnh báo vượt', () => {
    const d = wheel()
    expect(weightTotal(d)).toBe(100)
    expect(expectedCostPerSpin(d)).toBe(30 * 200 + 10 * 100) // 6.000 + 1.000 = 7.000
    const ok = budgetInfo(d, 100)
    expect(ok.perSpin).toBe(7000)
    expect(ok.coversSpins).toBe(142)
    expect(ok.overBudget).toBe(false)
    const over = budgetInfo(d, 200)
    expect(over.expectedSpend).toBe(1_400_000)
    expect(over.overBudget).toBe(true)
    expect(budgetInfo(wheel({ prizes: [{ ...newPrize('NONE'), weight: '100', name: 'x' }] }), 10).coversSpins).toBeNull()
  })
})

describe('kiểm tra biểu mẫu', () => {
  it('WHEEL hợp lệ khi tổng tỉ lệ 100 và có ô không trúng', () => {
    expect(validateDraft(wheel())).toEqual({})
  })
  it('báo tổng tỉ lệ sai, thiếu ô NONE, thiếu tên, ngày ngược', () => {
    expect(validateDraft(wheel({ prizes: [{ ...newPrize('NONE'), name: 'a', weight: '30' }] })).prizes).toContain('100%')
    expect(validateDraft(wheel({ prizes: [{ ...newPrize('POINTS'), name: 'a', weight: '100', points: '5' }] })).prizes).toContain('Không trúng')
    expect(validateDraft(wheel({ name: ' ' })).name).toBeTruthy()
    expect(validateDraft(wheel({ ends_at: '2026-12-01T00:00' })).ends_at).toContain('sau')
  })
  it('NUMBER: dải số, hạng trùng, tổng người trúng vượt dải', () => {
    const d: Draft = { ...emptyDraft('NUMBER'), name: 'Số', starts_at: '2026-12-10T08:00', ends_at: '2026-12-20T08:00', number_min: '1', number_max: '3', prizes: [
      { ...newPrize('PHYSICAL'), name: 'A', rank: '1', winners: '2' }, { ...newPrize('PHYSICAL'), name: 'B', rank: '1', winners: '2' }] }
    const e = validateDraft(d)
    expect(e['prize.1.rank']).toContain('trùng')
    expect(e.prizes).toContain('vượt dải')
    expect(validateDraft({ ...d, number_max: '1' }).number_max).toBeTruthy()
    expect(validateDraft({ ...d, number_max: '2000000' }).number_max).toContain('1.000.000')
  })
})

describe('chuyển đổi dữ liệu', () => {
  it('toInput tạo WHEEL: có kind, bậc lượt, ngân sách số nguyên; không có trường NUMBER', () => {
    const body = toInput(wheel(), 'create')
    expect(body.kind).toBe('WHEEL')
    expect(body.total_budget).toBe(1_000_000)
    expect(body.earn_tiers).toEqual([{ min_order: 0, spins: 1 }])
    expect(body.number_min).toBeUndefined()
    expect(body.starts_at).toBe('2026-12-10T01:00:00.000Z') // 08:00 giờ VN
  })
  it('toInput sửa gửi chuỗi rỗng để xóa trường text; đang chạy chỉ gửi trường được phép', () => {
    const d = wheel({ intro: '', legal_ref: '' })
    expect(toInput(d, 'edit').intro).toBe('')
    expect(toInput(d, 'create').intro).toBeUndefined()
    const limited = toInput(d, 'edit', true)
    expect(Object.keys(limited).sort()).toEqual(['announce_at', 'intro', 'legal_ref', 'lose_message', 'name', 'win_message'])
  })
  it('toPrizeInputs: NUMBER có rank/winners; WHEEL có weight, voucher/điểm đúng trường', () => {
    const p = toPrizeInputs(wheel())
    expect(p[1]).toMatchObject({ kind: 'VOUCHER', weight: 30, voucher_kind: 'AMOUNT', voucher_value: 20000, value_vnd: 20000 })
    expect(p[2]).toMatchObject({ kind: 'POINTS', points: 100, value_vnd: 10000 })
    expect(p[0].voucher_kind).toBeUndefined()
    const n = toPrizeInputs({ ...emptyDraft('NUMBER'), prizes: [{ ...newPrize('PHYSICAL'), name: 'Xe', rank: '1', winners: '2', value_vnd: '500000' }] })
    expect(n[0]).toMatchObject({ rank: 1, winners: 2, value_vnd: 500000 })
    expect(n[0].weight).toBeUndefined()
  })
  it('toDraft rồi toInput giữ nguyên giá trị; ngày về giờ VN', () => {
    const c = { id: 7, kind: 'NUMBER', status: 'PAUSED', name: 'Q', slug: 'q', rules_text: 'r', starts_at: '2026-12-10T01:00:00Z', ends_at: '2026-12-20T01:00:00Z', number_min: 1, number_max: 999,
      earn_tiers: [], channels: ['WEB'], order_window_hours: 24, max_spins_per_phone: 1, max_spins_per_phone_day: null, total_budget: 0, daily_budget: null, spent_budget: 0, pickup_days: 30,
      intro: null, legal_ref: null, win_message: null, lose_message: null, announce_at: '2026-12-25T05:00:00Z', announced_at: null, banner_key: null, banner_url: null, require_otp: false,
      created_by: 1, created_at: '', prizes: [{ id: 3, kind: 'PHYSICAL', name: 'Xe', rank: 1, weight: 0, winners: 1, stock: null, used: 0, value_vnd: 0, voucher_kind: null, voucher_value: null, voucher_min_order: null, voucher_valid_days: null, points: null, sort_order: 1 }] } as Campaign
    const d = toDraft(c)
    expect(d.starts_at).toBe('2026-12-10T08:00')
    expect(d.announce_at).toBe('2026-12-25T12:00')
    expect(toInput(d, 'edit').announce_at).toBe('2026-12-25T05:00:00.000Z')
    expect(toPrizeInputs(d)[0].id).toBe(3)
  })
})

describe('trạng thái và tiện ích', () => {
  it('hành động theo trạng thái', () => {
    expect(nextActions('DRAFT')).toEqual(['activate'])
    expect(nextActions('ACTIVE')).toEqual(['pause', 'end'])
    expect(nextActions('PAUSED')).toEqual(['activate', 'end'])
    expect(nextActions('ENDED')).toEqual([])
    expect(canEditConditions('ACTIVE')).toBe(false)
    expect(canEditConditions('PAUSED')).toBe(true)
  })
  it('gom lỗi CAMPAIGN_INVALID thành dòng dễ đọc', () => {
    const e = { problem: { errors: [{ field: 'rules_text', message: 'Thể lệ không được để trống' }, { field: 'prizes', message: 'Cần ít nhất 1 giải' }] } }
    expect(problemMessages(e)).toEqual(['Thể lệ: Thể lệ không được để trống', 'Giải thưởng: Cần ít nhất 1 giải'])
    expect(problemMessages(new Error('x'))).toEqual(['x'])
  })
  it('đọc danh sách số trúng', () => {
    expect(parseNumbers('237, 1024; 237 55')).toEqual([237, 1024, 55])
    expect(parseNumbers('12a')).toBeNull()
    expect(parseNumbers('  ')).toBeNull()
  })
  it('tra giải: SĐT, mã nhận quà, số + SĐT', () => {
    expect(lookupBody('0911 111 111', '')).toEqual({ phone: '0911111111' })
    expect(lookupBody('k7m2qx9a', '')).toEqual({ code: 'K7M2QX9A' })
    expect(lookupBody('0911111111', '237')).toEqual({ number: 237, phone: '0911111111' })
    expect(lookupBody('K7M2QX9A', '237')).toBeNull()
    expect(lookupBody(' ', '')).toBeNull()
  })
  it('tên file CSV theo ngày giờ VN', () => {
    expect(csvFileName({ slug: 'quay-so', id: 1 }, new Date('2026-12-08T20:00:00Z'))).toBe('so-da-cap-quay-so-2026-12-09.csv')
  })
})
