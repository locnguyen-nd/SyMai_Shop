import type { ReactNode } from 'react'
import { createBrowserRouter, type RouteObject } from 'react-router'
import { RequireAuth, RequirePerm } from './auth/guards'
import { AppShell } from './layout/AppShell'
import { NAV } from './layout/nav'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { ProductsPage } from './pages/ProductsPage'
import { ForbiddenPage, NotFoundPage, PlaceholderPage } from './pages/StatusPages'

// Mỗi luồng thêm 1 dòng: '<đường dẫn trong NAV>': <TrangCủaFeature />
const IMPLEMENTED: Record<string, ReactNode> = {
  '/products': <ProductsPage />,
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
