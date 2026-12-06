import { describe, expect, it } from 'vitest'
import {
  emptyProduct, emptyUnit, formatBreakdown, normalizeFieldErrors, parseIntStrict, toBaseQty, validateProduct, type ProductDraft,
} from './units'

function valid(): ProductDraft {
  const d = emptyProduct()
  d.sku = 'MJ0'
  d.name = 'Sữa Meiji'
  d.baseUnitName = 'Lon'
  d.units[0].price = '520000'
  d.units.push({ ...emptyUnit(), name: 'Thùng', factor: '6', price: '3000000', barcodes: ['14902705116549'] })
  return d
}

describe('quy đổi đơn vị', () => {
  it('toBaseQty: 2 Thùng × 6 = 12 Lon', () => {
    expect(toBaseQty(2, 6)).toBe(12)
    expect(toBaseQty(5, 1)).toBe(5)
  })
  it('formatBreakdown tách đơn vị lớn trước', () => {
    const units = [{ name: 'Lon', factor: 1 }, { name: 'Thùng', factor: 6 }]
    expect(formatBreakdown(14, units)).toBe('2 Thùng 2 Lon')
    expect(formatBreakdown(12, units)).toBe('2 Thùng')
    expect(formatBreakdown(5, units)).toBe('5 Lon')
    expect(formatBreakdown(0, units)).toBe('0 Lon')
  })
  it('parseIntStrict chỉ nhận số nguyên không âm', () => {
    expect(parseIntStrict('12')).toBe(12)
    expect(parseIntStrict(' 7 ')).toBe(7)
    expect(parseIntStrict('1.5')).toBeNull()
    expect(parseIntStrict('-2')).toBeNull()
    expect(parseIntStrict('')).toBeNull()
  })
})

describe('validateProduct', () => {
  it('hợp lệ → không lỗi', () => {
    expect(validateProduct(valid())).toEqual({})
  })
  it('thiếu SKU/tên/đơn vị gốc', () => {
    const e = validateProduct(emptyProduct())
    expect(e.sku).toBeTruthy()
    expect(e.name).toBeTruthy()
    expect(e.base_unit_name).toBeTruthy()
  })
  it('đơn vị phụ factor < 2 hoặc không phải số', () => {
    const d = valid()
    d.units[1].factor = '1'
    expect(validateProduct(d)['units.1.factor']).toBeTruthy()
    d.units[1].factor = 'abc'
    expect(validateProduct(d)['units.1.factor']).toBeTruthy()
  })
  it('đơn vị gốc phải factor=1 và đúng 1 đơn vị gốc', () => {
    const d = valid()
    d.units[0].factor = '2'
    expect(validateProduct(d)['units.0.factor']).toBeTruthy()
    d.units[0].factor = '1'
    d.units[1].isBase = true
    expect(validateProduct(d).units).toBeTruthy()
  })
  it('trùng tên đơn vị và trùng mã vạch', () => {
    const d = valid()
    d.units[1].name = 'lon'
    expect(validateProduct(d)['units.1.name']).toBeTruthy()
    d.units[1].name = 'Thùng'
    d.units[0].barcodes = ['14902705116549']
    expect(validateProduct(d)['units.1.barcodes']).toBeTruthy()
  })
  it('giá POS bắt buộc, giá web nếu nhập phải là số', () => {
    const d = valid()
    d.units[0].price = ''
    d.units[1].webPrice = '2,9tr'
    const e = validateProduct(d)
    expect(e['units.0.price']).toBeTruthy()
    expect(e['units.1.web_price']).toBeTruthy()
  })
})

describe('normalizeFieldErrors', () => {
  it('đổi units[1].barcodes → units.1.barcodes', () => {
    expect(normalizeFieldErrors({ 'units[1].barcodes': 'trùng', sku: 'x' })).toEqual({ 'units.1.barcodes': 'trùng', sku: 'x' })
  })
})
