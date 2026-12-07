import { PageHeader } from '../../components/Card'
import { LabelsAdmin } from './LabelsAdmin'

/** /labels — Nhãn sản phẩm (OWNER sửa, STAFF chỉ đọc). Cũng nhúng ở Cài đặt → Nhãn. */
export function LabelsPage() {
  return (
    <div>
      <PageHeader title="Nhãn sản phẩm" subtitle="Icon hiển thị trên card sản phẩm ở web" />
      <LabelsAdmin />
    </div>
  )
}
