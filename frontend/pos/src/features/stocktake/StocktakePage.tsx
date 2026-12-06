import { Route, Routes } from 'react-router'
import { StocktakeListPage } from './StocktakeListPage'
import { StocktakeScanPage } from './StocktakeScanPage'
import { StocktakeVariancePage } from './StocktakeVariancePage'
import { NotFoundPage } from '../../pages/StatusPages'

/** Route /stocktakes/*: danh sách phiên, màn quét, bảng lệch. */
export function StocktakePage() {
  return (
    <Routes>
      <Route index element={<StocktakeListPage />} />
      <Route path=":id" element={<StocktakeScanPage />} />
      <Route path=":id/variance" element={<StocktakeVariancePage />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}
