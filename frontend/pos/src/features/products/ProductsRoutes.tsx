import { Route, Routes } from 'react-router'
import { RequirePerm } from '../../auth/guards'
import { NotFoundPage } from '../../pages/StatusPages'
import { ProductFormPage } from './ProductFormPage'
import { ProductListPage } from './ProductListPage'
import { ProductGroupsPage } from './ProductGroupsPage'

/** /products (danh sách), /products/new (tạo, OWNER), /products/:id (xem/sửa). */
export function ProductsRoutes() {
  return (
    <Routes>
      <Route index element={<ProductListPage />} />
      <Route path="new" element={<RequirePerm perm="productsEdit"><ProductFormPage /></RequirePerm>} />
      <Route path="groups" element={<RequirePerm perm="productsEdit"><ProductGroupsPage /></RequirePerm>} />
      <Route path=":id" element={<ProductFormPage />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}
