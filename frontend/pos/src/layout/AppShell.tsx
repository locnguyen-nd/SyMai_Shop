import { useMemo, useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router'
import { useAuth } from '../auth/store'
import { ROLE_LABEL, can } from '../auth/roles'
import { Drawer } from '../components/Drawer'
import { Icon } from '../components/Icon'
import { cx } from '../components/cx'
import { NAV, type NavItem } from './nav'
import { useHiddenMenu } from './useHiddenMenu'
import { NavBadge } from './NavBadge'
import { Bell } from '../features/notifications/Bell'
import { useRealtime } from '../features/notifications/useRealtime'
import { env } from '../lib/env'

/**
 * Khung ứng dụng responsive (wireframes mục Responsive, M-03):
 * - ≥ lg: sidebar cố định bên trái.
 * - md–lg: thanh trên + nút menu mở drawer trái.
 * - < md: thanh trên + menu đáy 5 mục (4 mục chính theo quyền + "Thêm" mở drawer).
 */
export function AppShell() {
  const user = useAuth((s) => s.user)
  useRealtime(!!user && !env.mock)
  const hidden = useHiddenMenu()
  const items = useMemo(() => NAV.filter((n) => can(user, n.perm) && !hidden.has(n.to)), [user, hidden])
  const bottom = useMemo(() => items.filter((n) => n.bottom).slice(0, 4), [items])
  const location = useLocation()
  // Drawer gắn với đường dẫn lúc mở → tự đóng khi điều hướng sang trang khác.
  const [drawerAt, setDrawerAt] = useState<string | null>(null)
  const drawer = drawerAt === location.pathname
  const setDrawer = (open: boolean) => setDrawerAt(open ? location.pathname : null)
  const current = [...items].sort((a, b) => b.to.length - a.to.length).find((n) => isActive(n.to, location.pathname))

  return (
    <div className="min-h-dvh lg:flex">
      {/* Sidebar desktop */}
      <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 flex-col border-r border-line bg-white lg:flex">
        <Brand />
        <nav aria-label="Menu quản trị" className="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
          <NavList items={items} />
        </nav>
        <UserBox />
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Thanh trên < lg */}
        <header className="sticky top-0 z-20 flex h-14 items-center gap-1 border-b border-line bg-white px-2 lg:hidden">
          <button
            type="button"
            aria-label="Mở menu"
            onClick={() => setDrawer(true)}
            className="inline-flex size-11 items-center justify-center rounded-lg hover:bg-brand-50"
          >
            <Icon name="menu" size={22} />
          </button>
          <b className="flex-1 truncate text-[17px]">{current?.label ?? 'Sỹ Mai Shop'}</b>
          <Bell />
        </header>

        <main id="main" className="min-w-0 flex-1 px-4 py-4 pb-24 md:px-6 md:py-6 md:pb-6 lg:px-7">
          <Outlet />
        </main>
      </div>

      {/* Menu đáy < md */}
      <nav
        aria-label="Điều hướng nhanh"
        className="fixed inset-x-0 bottom-0 z-20 grid border-t border-line bg-white safe-bottom md:hidden"
        style={{ gridTemplateColumns: `repeat(${bottom.length + 1}, minmax(0, 1fr))` }}
      >
        {bottom.map((n) => (
          <NavLink
            key={n.to}
            to={n.to}
            end={n.to === '/'}
            className={({ isActive }) =>
              cx(
                'relative flex h-16 min-w-0 flex-col items-center justify-center gap-0.5 px-1 text-sm no-underline',
                isActive ? 'font-bold text-brand-700' : 'text-ink-2',
              )
            }
          >
            <Icon name={n.icon} />
            <span className="max-w-full truncate">{n.short ?? n.label}</span>
            <span className="absolute right-1 top-1"><NavBadge to={n.to} /></span>
          </NavLink>
        ))}
        <button
          type="button"
          onClick={() => setDrawer(true)}
          className="flex h-16 flex-col items-center justify-center gap-0.5 text-sm text-ink-2"
        >
          <Icon name="more" />
          Thêm
        </button>
      </nav>

      <Drawer open={drawer} onClose={() => setDrawer(false)} title="Sỹ Mai Shop">
        <nav aria-label="Menu quản trị" className="p-3">
          <NavList items={items} />
        </nav>
        <UserBox />
      </Drawer>
    </div>
  )
}

function isActive(to: string, path: string) {
  return to === '/' ? path === '/' : path === to || path.startsWith(to + '/')
}

function Brand() {
  return (
    <div className="flex items-center justify-between px-5 pt-5 pb-4">
      <span className="flex items-center gap-2 text-lg font-bold text-brand-700">
        <img src="/logo-160.webp" width={36} height={36} alt="" className="size-9" />
        Sỹ Mai Shop
      </span>
      <Bell />
    </div>
  )
}

function NavList({ items }: { items: NavItem[] }) {
  return (
    <ul className="m-0 flex list-none flex-col gap-1 p-0">
      {items.map((n) => (
        <li key={n.to}>
          <NavLink
            to={n.to}
            end={n.to === '/'}
            className={({ isActive }) =>
              cx(
                'flex min-h-11 items-center gap-3 rounded-lg px-3 no-underline',
                isActive ? 'bg-brand-50 font-semibold text-brand-800' : 'text-ink-2 hover:bg-surface',
              )
            }
          >
            <Icon name={n.icon} />
            <span>{n.label}</span>
            <NavBadge to={n.to} />
          </NavLink>
        </li>
      ))}
    </ul>
  )
}

function UserBox() {
  const user = useAuth((s) => s.user)
  const logout = useAuth((s) => s.logout)
  if (!user) return null
  return (
    <div className="flex items-center gap-2 border-t border-line p-3">
      <div className="min-w-0 flex-1">
        <div className="truncate font-semibold" data-testid="current-user">{user.full_name}</div>
        <div className="text-sm text-muted">{ROLE_LABEL[user.role]}</div>
      </div>
      <button
        type="button"
        onClick={() => void logout()}
        aria-label="Đăng xuất"
        title="Đăng xuất"
        className="inline-flex size-11 items-center justify-center rounded-lg text-ink-2 hover:bg-brand-50"
      >
        <Icon name="logout" />
      </button>
    </div>
  )
}
