import { describe, expect, it } from 'vitest'
import { toCsv, toExcelHtml } from './csv'

describe('toCsv', () => {
  it('thêm BOM, escape dấu phẩy/ngoặc kép/xuống dòng', () => {
    const out = toCsv(['Tên', 'Tiền'], [['Sữa "A", 800g', 1500000], ['x\ny', null]])
    expect(out.startsWith('﻿')).toBe(true)
    expect(out).toContain('"Sữa ""A"", 800g",1500000')
    expect(out).toContain('"x\ny",')
  })
  it('chặn formula injection', () => {
    expect(toCsv(['a'], [['=HYPERLINK("x")']])).toContain(`"'=HYPERLINK(""x"")"`)
    expect(toCsv(['a'], [[-5]])).toContain('-5')
  })
  it('Excel HTML escape ký tự đặc biệt', () => {
    expect(toExcelHtml(['a'], [['<b>&']])).toContain('&lt;b&gt;&amp;')
  })
})
