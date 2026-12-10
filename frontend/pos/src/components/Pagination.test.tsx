import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { Pagination } from './Pagination'
import type { Pager } from '../lib/usePager'

const pager = (o: Partial<Pager> = {}): Pager => ({ cursor: undefined, limit: 50, page: 1, hasPrev: false, next: vi.fn(), prev: vi.fn(), setLimit: vi.fn(), reset: vi.fn(), ...o })

describe('Pagination', () => {
  it('ẩn khi chỉ có một trang ngắn', () => {
    const { container } = render(<Pagination pager={pager()} count={10} nextCursor={null} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('Sau gọi next với next_cursor; Trước tắt ở trang 1', async () => {
    const p = pager()
    render(<Pagination pager={p} count={50} nextCursor="abc" />)
    expect(screen.getByRole('button', { name: /Trước/ })).toBeDisabled()
    await userEvent.click(screen.getByRole('button', { name: /Sau/ }))
    expect(p.next).toHaveBeenCalledWith('abc')
  })

  it('hiện khoảng dòng, tổng và đổi số dòng', async () => {
    const p = pager({ page: 2, hasPrev: true })
    render(<Pagination pager={p} count={50} nextCursor={null} total={120} />)
    expect(screen.getByText('Hiển thị 51–100 / 120')).toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Số dòng mỗi trang'), '100')
    expect(p.setLimit).toHaveBeenCalledWith(100)
  })
})
