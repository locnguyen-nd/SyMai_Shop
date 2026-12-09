import type { ReactNode } from 'react'
import { createBrowserRouter, type RouteObject } from 'react-router'
import { RequireAuth, RequirePerm } from './auth/guards'
import { AppShell } from './layout/AppShell'
import { NAV } from './layout/nav'
import { HomePage } from './pages/HomePage'
import { PosPage } from './features/pos/PosPage'
import { LoginPage } from './pages/LoginPage'
import { ProductsRoutes } from './features/products/ProductsRoutes'
import { ReceiptsPage } from './features/receipts/ReceiptsPage'
import { StocktakePage } from './features/stocktake/StocktakePage'
import { OrdersRoutes } from './features/orders/OrdersRoutes'
import { CustomersRoutes } from './features/customers/CustomersRoutes'
import { UnmatchedPage } from './features/unmatched/UnmatchedPage'
import { ShiftPage } from './features/shift/ShiftPage'
import { ReturnsPage } from './features/returns/ReturnsPage'
import { SuppliersRoutes } from './features/suppliers/SuppliersRoutes'
import { CashbookPage } from './features/cashbook/CashbookPage'
import { PurchaseOrdersPage } from './features/purchasing/PurchaseOrdersPage'
import { ReportsPage } from './features/reports/ReportsPage'
import { MarketingPage } from './features/marketing/MarketingPage'
import { GiftPromotionsPage } from './features/gifts/GiftPromotionsPage'
import { CampaignsRoutes } from './features/campaigns/CampaignsRoutes'
import { SettingsPage } from './features/settings/SettingsPage'
import { LabelsPage } from './features/labels/LabelsPage'
import { MigratePage } from './features/migrate/MigratePage'
import { ForbiddenPage, NotFoundPage, PlaceholderPage } from './pages/StatusPages'

// Mỗi luồng thêm 1 dòng: '<đường dẫn trong NAV>': <TrangCủaFeature />
const IMPLEMENTED: Record<string, ReactNode> = {
  '/pos': <PosPage />,
  '/pos/returns': <ReturnsPage />,
  '/pos/shift': <ShiftPage />,
  '/orders': <OrdersRoutes />,
  '/customers': <CustomersRoutes />,
  '/unmatched-transfers': <UnmatchedPage />,
  '/products': <ProductsRoutes />,
  '/labels': <LabelsPage />,
  '/receipts': <ReceiptsPage />,
  '/stocktakes': <StocktakePage />,
  '/suppliers': <SuppliersRoutes />,
  '/purchase-orders': <PurchaseOrdersPage />,
  '/cashbook': <CashbookPage />,
  '/reports': <ReportsPage />,
  '/marketing': <MarketingPage />,
  '/gift-promotions': <GiftPromotionsPage />,
  '/campaigns': <CampaignsRoutes />,
  '/settings': <SettingsPage />,
  '/migrate': <MigratePage />,
}

const sectionRoutes: RouteObject[] = NAV.filter((n) => n.to !== '/').map((n) => ({
  path: n.to.slice(1) + '/*',
  element: (
    <RequirePerm perm={n.perm}>{IMPLEMENTED[n.to] ?? <PlaceholderPage title={n.label} task={n.task} />}</RequirePerm>
  ),
}))

export const routes: RouteObject[] = [
  { path: '/login', element: <LoginPage /> },
  {
    path: '/',
    element: (
      <RequireAuth>
        <AppShell />
      </RequireAuth>
    ),
    children: [
      { index: true, element: <HomePage /> },
      ...sectionRoutes,
      { path: '403', element: <ForbiddenPage /> },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]

export const router = createBrowserRouter(routes)
