import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Markdown, parseMarkdown, safeHref, safeSrc } from './markdown'

describe('parseMarkdown', () => {
  it('heading, đậm, danh sách, liên kết, ảnh', () => {
    const b = parseMarkdown('# Tiêu đề\n\nĐoạn **đậm** và [link](https://a.vn).\n\n- một\n- hai\n\n1. x\n\n![alt](https://a.vn/i.webp)')
    expect(b.map((x) => x.t)).toEqual(['h', 'p', 'ul', 'ol', 'p'])
    expect(b[2]).toMatchObject({ t: 'ul', items: [expect.anything(), expect.anything()] })
  })
  it('liên kết/ảnh scheme nguy hiểm bị loại', () => {
    expect(safeHref('javascript:alert(1)')).toBeNull()
    expect(safeHref('JaVaScRiPt:alert(1)')).toBeNull()
    expect(safeHref('https://x.vn')).toBe('https://x.vn')
    expect(safeHref('/san-pham/a')).toBe('/san-pham/a')
    expect(safeSrc('data:image/svg+xml;base64,AAAA')).toBeNull()
    expect(safeSrc('data:image/png;base64,AAAA')).not.toBeNull()
    expect(safeSrc('mailto:a@b.c')).toBeNull()
  })
})

describe('<Markdown>', () => {
  it('HTML thô chỉ hiện như văn bản, không tạo thẻ', () => {
    const { container } = render(<Markdown source={'<script>alert(1)</script> <img src=x onerror=alert(1)> [x](javascript:alert(1))'} />)
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('a')).toBeNull()
    expect(screen.getByTestId('md-preview').textContent).toContain('<script>')
  })
  it('render link an toàn có rel noopener', () => {
    const { container } = render(<Markdown source="[Shop](https://symai.vn)" />)
    const a = container.querySelector('a')!
    expect(a.getAttribute('href')).toBe('https://symai.vn')
    expect(a.getAttribute('rel')).toContain('noopener')
  })
})
