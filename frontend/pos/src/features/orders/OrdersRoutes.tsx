import { Route, Routes } from 'react-router'
import { NotFoundPage } from '../../pages/StatusPages'
import { OrderDetailPage } from './OrderDetailPage'
import { OrdersPage } from './OrdersPage'

/** /orders (kanban đơn web + tất cả), /orders/:id (chi tiết). */
export function OrdersRoutes() {
  return (
    <Routes>
      <Route index element={<OrdersPage />} />
      <Route path=":id" element={<OrderDetailPage />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}
