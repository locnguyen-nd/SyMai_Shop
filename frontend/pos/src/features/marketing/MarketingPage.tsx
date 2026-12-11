import { useState } from 'react'
import { PageHeader } from '../../components/Card'
import { Tabs } from '../admin/ui'
import { BannersTab } from './BannersTab'
import { PostsTab } from './PostsTab'
import { PagesTab } from './PagesTab'

type Tab = 'banners' | 'posts' | 'pages'
const TABS = [
  { key: 'banners', label: 'Banner' },
  { key: 'posts', label: 'Bài viết' },
  { key: 'pages', label: 'Trang tĩnh' },
] as const

/** /marketing — CMS & marketing (F-08/F-10). Chỉ OWNER. */
export function MarketingPage() {
  const [tab, setTab] = useState<Tab>('banners')
  return (
    <div>
      <PageHeader title="Marketing & Blog" subtitle="Banner, bài viết, trang tĩnh (khuyến mãi, flash sale, voucher nằm ở mục Chiến dịch)" />
      <Tabs tabs={[...TABS]} value={tab} onChange={setTab} label="Mục marketing" />
      {tab === 'banners' && <BannersTab />}
      {tab === 'posts' && <PostsTab />}
      {tab === 'pages' && <PagesTab />}
    </div>
  )
}
