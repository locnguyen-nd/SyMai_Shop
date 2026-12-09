import { Route, Routes } from 'react-router'
import { NotFoundPage } from '../../pages/StatusPages'
import { AwardPage } from './AwardPage'
import { CampaignDetailPage } from './CampaignDetailPage'
import { CampaignFormPage } from './CampaignFormPage'
import { CampaignsPage } from './CampaignsPage'

/** /campaigns (danh sách), /new, /:id (chi tiết), /:id/edit, /award (trao giải ở quầy). */
export function CampaignsRoutes() {
  return (
    <Routes>
      <Route index element={<CampaignsPage />} />
      <Route path="new" element={<CampaignFormPage />} />
      <Route path="award" element={<AwardPage />} />
      <Route path=":id" element={<CampaignDetailPage />} />
      <Route path=":id/edit" element={<CampaignFormPage />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}
