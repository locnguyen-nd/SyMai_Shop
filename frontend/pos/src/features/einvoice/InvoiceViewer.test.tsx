import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { InvoiceActions, shareInvoice, shareUrl } from './InvoiceViewer'

const inv = { invoice_no: '100538', series: 'C26TSE', order_code: 'SM1', pdf_url: 'https://p.test/a.pdf', lookup_url: 'https://t.test/x' }

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', '') }
  HTMLDialogElement.prototype.close = function () { this.removeAttribute('open') }
})
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals() })

describe('shareInvoice', () => {
  it('shareUrl ưu tiên link tra cứu', () => {
    expect(shareUrl(inv)).toBe('https://t.test/x')
    expect(shareUrl({ ...inv, lookup_url: null })).toBe('https://p.test/a.pdf')
  })
  it('có navigator.share: gửi link (không tải được file do CORS)', async () => {
    const share = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('cors')))
    vi.stubGlobal('navigator', { share, canShare: () => false })
    expect(await shareInvoice(inv)).toBe('shared')
    expect(share).toHaveBeenCalledWith(expect.objectContaining({ url: 'https://t.test/x' }))
  })
  it('không có share: sao chép link', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    expect(await shareInvoice(inv)).toBe('copied')
    expect(writeText).toHaveBeenCalledWith('https://t.test/x')
  })
  it('người dùng hủy chia sẻ không báo lỗi', async () => {
    vi.stubGlobal('navigator', { share: vi.fn().mockRejectedValue(new DOMException('x', 'AbortError')) })
    expect(await shareInvoice(inv)).toBe('cancelled')
  })
})

describe('InvoiceActions', () => {
  it('mở khung xem PDF; ẩn nếu không có link', async () => {
    render(<InvoiceActions inv={inv} />)
    await userEvent.click(screen.getByRole('button', { name: 'Xem hóa đơn' }))
    expect(screen.getByTitle('Hóa đơn C26TSE 100538')).toHaveAttribute('src', 'https://p.test/a.pdf')
  })
  it('không có PDF/link thì không hiện nút', () => {
    const { container } = render(<InvoiceActions inv={{ invoice_no: '1' }} />)
    expect(container).toBeEmptyDOMElement()
  })
})
