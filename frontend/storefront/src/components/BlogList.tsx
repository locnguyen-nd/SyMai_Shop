import { useMemo, useState } from 'react'
import type { PostSummary } from '../lib/data'
import { formatDate } from '../lib/format'
import { ZALO_URL } from '../lib/config'

const fold = (s: string) =>
  s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase()

export default function BlogList({ posts, categories }: { posts: PostSummary[]; categories: { slug: string; name: string }[] }) {
  const [q, setQ] = useState('')
  const [cat, setCat] = useState('')
  const rows = useMemo(() => {
    const t = fold(q).trim()
    return posts.filter((p) => (!cat || p.category?.slug === cat) && (!t || fold(`${p.title} ${p.excerpt ?? ''}`).includes(t)))
  }, [posts, q, cat])

  return (
    <div className="flex flex-col gap-3">
      <label htmlFor="bq" className="sr-only">
        Tìm bài viết
      </label>
      <input id="bq" type="search" className="input" placeholder="Tìm: táo bón, size bỉm, ăn dặm…" value={q} onChange={(e) => setQ(e.target.value)} />
      <div className="-mx-4 flex gap-2 overflow-x-auto px-4" role="group" aria-label="Chủ đề">
        <button type="button" className="chip" aria-pressed={cat === ''} onClick={() => setCat('')}>
          Tất cả
        </button>
        {categories.map((c) => (
          <button key={c.slug} type="button" className="chip" aria-pressed={cat === c.slug} onClick={() => setCat(cat === c.slug ? '' : c.slug)}>
            {c.name}
          </button>
        ))}
      </div>
      <p role="status" className="m-0 text-sm text-muted" data-testid="post-count">
        {rows.length} bài viết
      </p>
      <ul className="m-0 grid list-none gap-3 p-0 md:grid-cols-2">
        {rows.map((p) => (
          <li key={p.slug}>
            <a href={`/kien-thuc/${p.slug}`} className="flex gap-3 rounded-xl border border-line-soft bg-white p-3 text-ink no-underline">
              <img src={p.cover_url ?? '/img/milk.svg'} alt="" width={96} height={96} loading="lazy" decoding="async" className="h-24 w-24 flex-none rounded-lg bg-brand-50 object-cover" />
              <span className="flex flex-col gap-1">
                <span className="text-xs text-muted">
                  {p.category?.name} · {p.reading_minutes} phút đọc · {formatDate(p.published_at!)}
                </span>
                <b className="leading-5">{p.title}</b>
                {p.excerpt && <span className="line-clamp-2 text-sm text-ink-2">{p.excerpt}</span>}
              </span>
            </a>
          </li>
        ))}
      </ul>
      <a href={ZALO_URL} target="_blank" rel="noopener noreferrer" className="flex min-h-14 items-center justify-between gap-3 rounded-xl bg-brand-50 p-4 text-ink no-underline">
        <span className="flex flex-col">
          <b>Cần tư vấn riêng cho bé?</b>
          <span className="text-sm text-muted">Nhắn Zalo, shop trả lời trong 5 phút giờ mở cửa</span>
        </span>
        <span className="font-semibold text-brand-700">Nhắn ngay</span>
      </a>
    </div>
  )
}
