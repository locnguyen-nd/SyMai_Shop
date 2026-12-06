import type { ReactNode } from 'react'

/**
 * Renderer Markdown tối giản và AN TOÀN: parse thành cây dữ liệu rồi dựng React element —
 * không dùng dangerouslySetInnerHTML nên HTML thô trong nội dung chỉ hiện như văn bản.
 * Hỗ trợ: # / ## / ### , **đậm**, *nghiêng*, danh sách - và 1. , [liên kết](url), ![ảnh](url).
 */
export type Inline =
  | { t: 'text'; v: string }
  | { t: 'bold' | 'em'; c: Inline[] }
  | { t: 'link'; href: string; c: Inline[] }
  | { t: 'img'; src: string; alt: string }
export type Block =
  | { t: 'h'; level: 1 | 2 | 3; c: Inline[] }
  | { t: 'p'; c: Inline[] }
  | { t: 'ul' | 'ol'; items: Inline[][] }

/** Liên kết: http(s), mailto, đường dẫn tương đối. Trả null nếu scheme nguy hiểm (javascript:, data:...). */
export function safeHref(u: string): string | null {
  const s = u.trim()
  if (/^(https?:|mailto:)/i.test(s)) return s
  if (/^(\/(?!\/)|#|\.\.?\/)/.test(s) || /^[\w-]+(\/|$)/.test(s)) return s
  return null
}
/** Ảnh: http(s), tương đối, hoặc data:image/(png|jpeg|webp|gif) (ảnh vừa chọn ở mock). Không cho svg. */
export function safeSrc(u: string): string | null {
  const s = u.trim()
  if (/^data:image\/(png|jpe?g|webp|gif);base64,[a-z0-9+/=]+$/i.test(s)) return s
  if (/^data:/i.test(s)) return null
  return safeHref(s)?.toLowerCase().startsWith('mailto:') ? null : safeHref(s)
}

const INLINE = /!\[([^\]]*)\]\(([^)\s]+)\)|\[([^\]]+)\]\(([^)\s]+)\)|\*\*([^*]+)\*\*|\*([^*\s][^*]*)\*/g

export function parseInline(src: string): Inline[] {
  const out: Inline[] = []
  let last = 0
  for (const m of src.matchAll(INLINE)) {
    if (m.index > last) out.push({ t: 'text', v: src.slice(last, m.index) })
    if (m[2] !== undefined) {
      const s = safeSrc(m[2])
      out.push(s ? { t: 'img', src: s, alt: m[1] } : { t: 'text', v: m[1] })
    } else if (m[4] !== undefined) {
      const h = safeHref(m[4])
      out.push(h ? { t: 'link', href: h, c: parseInline(m[3]) } : { t: 'text', v: m[3] })
    } else if (m[5] !== undefined) out.push({ t: 'bold', c: parseInline(m[5]) })
    else out.push({ t: 'em', c: parseInline(m[6]) })
    last = m.index + m[0].length
  }
  if (last < src.length) out.push({ t: 'text', v: src.slice(last) })
  return out
}

export function parseMarkdown(src: string): Block[] {
  const blocks: Block[] = []
  let para: string[] = []
  let list: { t: 'ul' | 'ol'; items: Inline[][] } | null = null
  const flushPara = () => {
    if (para.length) blocks.push({ t: 'p', c: parseInline(para.join(' ')) })
    para = []
  }
  const flushList = () => {
    if (list) blocks.push(list)
    list = null
  }
  for (const raw of src.replace(/\r\n?/g, '\n').split('\n')) {
    const line = raw.trimEnd()
    const h = /^(#{1,3})\s+(.+)$/.exec(line)
    const li = /^\s*(?:([-*])|(\d+)\.)\s+(.+)$/.exec(line)
    if (!line.trim()) {
      flushPara()
      flushList()
    } else if (h) {
      flushPara()
      flushList()
      blocks.push({ t: 'h', level: h[1].length as 1 | 2 | 3, c: parseInline(h[2]) })
    } else if (li) {
      flushPara()
      const kind = li[1] ? 'ul' : 'ol'
      if (list && list.t !== kind) flushList()
      list ??= { t: kind, items: [] }
      list.items.push(parseInline(li[3]))
    } else {
      flushList()
      para.push(line.trim())
    }
  }
  flushPara()
  flushList()
  return blocks
}

function renderInline(nodes: Inline[]): ReactNode[] {
  return nodes.map((n, i) => {
    switch (n.t) {
      case 'text': return n.v
      case 'bold': return <strong key={i}>{renderInline(n.c)}</strong>
      case 'em': return <em key={i}>{renderInline(n.c)}</em>
      case 'link': return <a key={i} href={n.href} rel="noopener noreferrer nofollow" target="_blank" className="text-brand-700 underline">{renderInline(n.c)}</a>
      case 'img': return <img key={i} src={n.src} alt={n.alt} loading="lazy" className="my-2 h-auto max-w-full rounded-lg" />
    }
  })
}

export function Markdown({ source }: { source: string }) {
  const blocks = parseMarkdown(source)
  if (blocks.length === 0) return <p className="text-muted">Chưa có nội dung.</p>
  return (
    <div className="flex flex-col gap-3 text-[15px] leading-relaxed" data-testid="md-preview">
      {blocks.map((b, i) => {
        if (b.t === 'h') {
          const cls = ['', 'text-2xl font-bold', 'text-xl font-bold', 'text-lg font-semibold'][b.level]
          const H = (`h${b.level + 1}` as 'h2' | 'h3' | 'h4') // h1 của trang đã dùng cho tiêu đề màn hình
          return <H key={i} className={`m-0 ${cls}`}>{renderInline(b.c)}</H>
        }
        if (b.t === 'p') return <p key={i} className="m-0">{renderInline(b.c)}</p>
        const L = b.t
        return <L key={i} className={`m-0 pl-6 ${L === 'ul' ? 'list-disc' : 'list-decimal'}`}>{b.items.map((it, j) => <li key={j}>{renderInline(it)}</li>)}</L>
      })}
    </div>
  )
}
