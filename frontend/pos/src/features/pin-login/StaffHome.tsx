import { Link } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { unwrap } from '@symai/api'
import { useState } from 'react'
import { api } from '../../lib/api'
import { useAuth } from '../../auth/store'
import { Icon, type IconName } from '../../components/Icon'
import { SelectField } from '../../components/Field'
import { useNewWebOrderCount } from '../orders/api'
import { useUnmatched } from '../unmatched/api'
import { DashboardPage } from '../../pages/DashboardPage'
import { getDefaultScreen, setDefaultScreen, SCREEN_LABEL, type DefaultScreen } from './prefs'

function Tile({ to, icon, label, badge, testId }: { to: string; icon: IconName; label: string; badge?: number; testId: string }) {
  return (
    <Link to={to} data-testid={testId} className="relative flex min-h-28 flex-col items-center justify-center gap-2 rounded-2xl border border-line bg-white p-4 text-lg font-bold text-brand-800 no-underline hover:bg-brand-50">
      <Icon name={icon} size={32} />
      {label}
      {badge != null && badge > 0 && (
        <span aria-label={`${badge} mục chờ`} className="absolute right-3 top-3 inline-flex min-w-7 items-center justify-center rounded-full bg-red-700 px-2 text-sm font-bold text-white">{badge}</span>
      )}
    </Link>
  )
}

/** Màn chính của STAFF (O-05, F-15): 4 nút lớn + số đếm + chọn màn hình mở app. Dưới cùng là cận date/sắp hết như Tổng quan. */
export function StaffHome() {
  const user = useAuth((s) => s.user)
  const web = useNewWebOrderCount().data ?? 0
  const unmatched = useUnmatched().data?.length ?? 0
  const alerts = useQuery({ queryKey: ['inventory', 'alerts'], queryFn: () => unwrap(api.GET('/inventory/alerts')) })
  const nearDate = (alerts.data?.near_expiry ?? []).length
  const [pref, setPref] = useState<DefaultScreen>(() => getDefaultScreen(user?.id) ?? 'HOME')
  return (
    <div className="flex flex-col gap-5">
      <div>
        <h1 className="m-0 text-xl font-bold md:text-2xl">Chào {user?.full_name}</h1>
        <p className="m-0 mt-1 text-sm text-muted" data-testid="home-counts">
          Đơn web chờ: <b>{web}</b> · CK chưa gán: <b>{unmatched}</b> · Lô cận date: <b>{nearDate}</b>
        </p>
      </div>
      <div className="grid grid-cols-2 gap-3 md:gap-4">
        <Tile testId="tile-pos" to="/pos" icon="pos" label="Bán hàng" />
        <Tile testId="tile-orders" to="/orders" icon="orders" label="Đơn web" badge={web} />
        <Tile testId="tile-receipts" to="/receipts" icon="truck" label="Nhập hàng" />
        <Tile testId="tile-stocktakes" to="/stocktakes" icon="box" label="Kiểm kho" badge={nearDate} />
      </div>
      <div className="max-w-sm">
        <SelectField label="Màn hình mở app" value={pref} onChange={(e) => { const v = e.target.value as DefaultScreen; setPref(v); if (user?.id != null) setDefaultScreen(user.id, v) }}>
          {(Object.keys(SCREEN_LABEL) as DefaultScreen[]).map((k) => <option key={k} value={k}>{SCREEN_LABEL[k]}</option>)}
        </SelectField>
      </div>
      {unmatched > 0 && <Link to="/unmatched-transfers" className="inline-flex min-h-11 items-center font-semibold text-brand-700">Có {unmatched} giao dịch CK chưa gán →</Link>}
      <DashboardPage />
    </div>
  )
}
