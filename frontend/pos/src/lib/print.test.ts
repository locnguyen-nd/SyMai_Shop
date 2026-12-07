import { describe, expect, it } from 'vitest'
import { chunk, effectiveKind, pickPrinter, rawbtUrl, toBase64, type PrinterRow } from './print'

const p = (o: Partial<PrinterRow>): PrinterRow => ({ id: 1, name: 'A', kind: 'BROWSER', paper_mm: 80, ...o })

describe('print helpers', () => {
  it('chọn máy theo id, rồi mặc định, rồi máy đầu', () => {
    const l = [p({ id: 1 }), p({ id: 2, is_default: true }), p({ id: 3 })]
    expect(pickPrinter(l, 3)?.id).toBe(3)
    expect(pickPrinter(l)?.id).toBe(2)
    expect(pickPrinter([p({ id: 7 })])?.id).toBe(7)
    expect(pickPrinter([])).toBeUndefined()
  })
  it('BLE/RawBT rơi về trình duyệt khi cờ tắt', () => {
    expect(effectiveKind(p({ kind: 'BLUETOOTH_RAWBT' }), { print_rawbt: false })).toBe('BROWSER')
    expect(effectiveKind(p({ kind: 'BLUETOOTH_RAWBT' }), { print_rawbt: true })).toBe('BLUETOOTH_RAWBT')
    expect(effectiveKind(p({ kind: 'BLUETOOTH_WEB' }), { print_ble: false })).toBe('BROWSER')
    expect(effectiveKind(p({ kind: 'NETWORK_AGENT' }), {})).toBe('NETWORK_AGENT')
    expect(effectiveKind(undefined, {})).toBe('BROWSER')
  })
  it('chia gói BLE và mã hóa RawBT', () => {
    const b = new Uint8Array(250).map((_, i) => i % 256)
    expect(chunk(b, 100).map((c) => c.length)).toEqual([100, 100, 50])
    expect(toBase64(new Uint8Array([0x1b, 0x40]))).toBe('G0A=')
    expect(rawbtUrl(new Uint8Array([0x1b, 0x40]))).toBe('rawbt:base64,G0A=')
  })
})
