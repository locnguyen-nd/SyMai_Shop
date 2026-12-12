import { Route, Routes } from 'react-router'
import { NotFoundPage } from '../../pages/StatusPages'
import { OrderRoute } from './OrderByCode'
import { OrdersPage } from './OrdersPage'

/** /orders (kanban đơn web + tất cả), /orders/:id hoặc /orders/:mã-đơn (chi tiết). */
export function OrdersRoutes() {
  return (
    <Routes>
      <Route index element={<OrdersPage />} />
      <Route path=":ref" element={<OrderRoute />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}
