import { useState } from 'react'
import { PageHeader } from '../../components/Card'
import { Tabs } from '../admin/ui'
import { BannersTab } from './BannersTab'
import { PromotionsTab } from './PromotionsTab'
import { VouchersTab } from './VouchersTab'
import { PostsTab } from './PostsTab'
import { PagesTab } from './PagesTab'

type Tab = 'banners' | 'promos' | 'flash' | 'vouchers' | 'posts' | 'pages'
const TABS = [
  { key: 'banners', label: 'Banner' },
  { key: 'promos', label: 'Khuyến mãi' },
  { key: 'flash', label: 'Flash sale' },
  { key: 'vouchers', label: 'Voucher' },
  { key: 'posts', label: 'Bài viết' },
  { key: 'pages', label: 'Trang tĩnh' },
] as const

/** /marketing — CMS & marketing (F-08/F-10). Chỉ OWNER. */
export function MarketingPage() {
  const [tab, setTab] = useState<Tab>('banners')
  return (
    <div>
      <PageHeader title="Marketing & Blog" subtitle="Banner, khuyến mãi, flash sale, voucher, bài viết, trang tĩnh" />
      <Tabs tabs={[...TABS]} value={tab} onChange={setTab} label="Mục marketing" />
      {tab === 'banners' && <BannersTab />}
      {tab === 'promos' && <PromotionsTab flash={false} />}
      {tab === 'flash' && <PromotionsTab flash />}
      {tab === 'vouchers' && <VouchersTab />}
      {tab === 'posts' && <PostsTab />}
      {tab === 'pages' && <PagesTab />}
    </div>
  )
}
