import { Route, Routes } from 'react-router'
import { NotFoundPage } from '../../pages/StatusPages'
import { SupplierDetailPage } from './SupplierDetailPage'
import { SupplierListPage } from './SupplierListPage'

/** /suppliers, /suppliers/:id (F-12). */
export function SuppliersRoutes() {
  return (
    <Routes>
      <Route index element={<SupplierListPage />} />
      <Route path=":id" element={<SupplierDetailPage />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}
