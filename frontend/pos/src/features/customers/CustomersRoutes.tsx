import { Route, Routes } from 'react-router'
import { NotFoundPage } from '../../pages/StatusPages'
import { CustomerDetailPage } from './CustomerDetailPage'
import { CustomerListPage } from './CustomerListPage'

/** /customers (danh sách), /customers/:id (hồ sơ: lịch sử, sổ nợ, điểm & hạng). */
export function CustomersRoutes() {
  return (
    <Routes>
      <Route index element={<CustomerListPage />} />
      <Route path=":id" element={<CustomerDetailPage />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}
