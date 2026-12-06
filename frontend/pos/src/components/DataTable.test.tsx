import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { DataTable, type Column } from './DataTable'
import { setViewportWidth } from '../test/setup'

type Row = { id: number; name: string; qty: number }
const rows: Row[] = [
  { id: 1, name: 'Meiji số 0', qty: 8 },
  { id: 2, name: 'Merries M58', qty: 22 },
]
const cols: Column<Row>[] = [
  { key: 'name', header: 'Sản phẩm', cell: (r) => r.name, card: 'title' },
  { key: 'qty', header: 'Tồn', cell: (r) => r.qty, align: 'right' },
]

describe('DataTable', () => {
  it('≥ md: hiển thị bảng với tiêu đề cột', () => {
    setViewportWidth(1024)
    render(<DataTable label="SP" rows={rows} columns={cols} rowKey={(r) => r.id} />)
    const table = screen.getByRole('table', { name: 'SP' })
    expect(within(table).getAllByRole('row')).toHaveLength(3)
    expect(within(table).getByRole('columnheader', { name: 'Tồn' })).toBeInTheDocument()
  })

  it('< md: hiển thị danh sách thẻ, nhãn cột thành dt', () => {
    setViewportWidth(390)
    render(<DataTable label="SP" rows={rows} columns={cols} rowKey={(r) => r.id} />)
    expect(screen.queryByRole('table')).toBeNull()
    const list = screen.getByRole('list', { name: 'SP' })
    const items = within(list).getAllByRole('listitem')
    expect(items).toHaveLength(2)
    expect(within(items[0]).getByText('Meiji số 0')).toBeInTheDocument()
    expect(within(items[0]).getByText('Tồn')).toBeInTheDocument()
  })

  it('thẻ bấm được khi có onRowClick; nút hành động không kích hoạt dòng', async () => {
    setViewportWidth(390)
    const onRow = vi.fn()
    const onAct = vi.fn()
    render(
      <DataTable
        label="SP"
        rows={rows}
        columns={cols}
        rowKey={(r) => r.id}
        onRowClick={onRow}
        actions={(r) => <button onClick={() => onAct(r.id)}>Sửa</button>}
      />,
    )
    await userEvent.click(screen.getAllByRole('button', { name: 'Sửa' })[1])
    expect(onAct).toHaveBeenCalledWith(2)
    expect(onRow).not.toHaveBeenCalled()
    await userEvent.click(screen.getByRole('button', { name: /Meiji số 0/ }))
    expect(onRow).toHaveBeenCalledWith(rows[0])
  })

  it('trạng thái rỗng / lỗi', () => {
    const { rerender } = render(<DataTable label="SP" rows={[]} columns={cols} rowKey={(r) => r.id} empty="Trống" />)
    expect(screen.getByText('Trống')).toBeInTheDocument()
    rerender(<DataTable label="SP" rows={undefined} error={new Error('Mất mạng')} columns={cols} rowKey={(r) => r.id} />)
    expect(screen.getByRole('alert')).toHaveTextContent('Mất mạng')
  })
})
