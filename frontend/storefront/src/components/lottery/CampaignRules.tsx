import { EmptyCampaign, useCampaigns } from './shared'
import { formatDateTimeVN } from '../../lib/campaigns'

/** Thể lệ công khai: hiển thị rules_text nguyên văn (giữ xuống dòng), số văn bản Sở Công Thương, thời gian. */
export default function CampaignRules({ kind }: { kind: 'WHEEL' | 'NUMBER' }) {
  const st = useCampaigns(kind)
  if (st.status !== 'ready' || !st.campaign) return <EmptyCampaign kind={kind} state={st} />
  const c = st.campaign
  return (
    <article className="mx-auto flex max-w-lg flex-col gap-3 rounded-2xl border border-line-soft bg-white p-4">
      <h1 className="m-0 text-xl font-bold">Thể lệ: {c.name}</h1>
      <p className="m-0 text-sm text-muted">
        Thời gian: {formatDateTimeVN(c.starts_at)} đến {formatDateTimeVN(c.ends_at)}
        {c.legal_ref && (
          <>
            <br />
            Số văn bản thông báo Sở Công Thương: <b data-testid="legal-ref">{c.legal_ref}</b>
          </>
        )}
      </p>
      <div className="whitespace-pre-line leading-7" data-testid="rules-text">
        {c.rules_text}
      </div>
      <a href={kind === 'WHEEL' ? '/vong-quay' : '/lay-so'} className="btn btn-primary">
        {kind === 'WHEEL' ? 'Về trang vòng quay' : 'Về trang lấy số'}
      </a>
    </article>
  )
}
