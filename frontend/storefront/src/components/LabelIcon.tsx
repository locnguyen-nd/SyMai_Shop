import type { Label, LabelColor } from '../lib/types'

/** Thư viện icon nhãn (nét 2px, 24x24). Khóa lạ -> icon "tag" để không vỡ card. */
const PATHS: Record<string, string> = {
  'calendar-check': 'M3 5h18v16H3zM8 3v4M16 3v4M3 10h18M9 16l2 2 4-4',
  gift: 'M3 8h18v4H3zM12 8v13M5 12v9h14v-9M12 8H8a2.5 2.5 0 1 1 0-5c2.5 0 4 5 4 5zM12 8h4a2.5 2.5 0 1 0 0-5c-2.5 0-4 5-4 5z',
  package: 'M21 8 12 3 3 8v8l9 5 9-5zM3 8l9 5 9-5M12 13v8',
  zap: 'M13 2 4 14h7l-1 8 9-12h-7z',
  star: 'M12 3l2.8 5.7 6.2.9-4.5 4.4 1.1 6.2L12 17.3 6.4 20.2l1.1-6.2L3 9.6l6.2-.9z',
  heart: 'M12 21s-8-5.2-8-11a4.5 4.5 0 0 1 8-2.8A4.5 4.5 0 0 1 20 10c0 5.8-8 11-8 11z',
  truck: 'M2 6h11v10H2zM13 9h4l4 4v3h-8zM6 19a1.5 1.5 0 1 0 0-.01M17 19a1.5 1.5 0 1 0 0-.01',
  shield: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z',
  tag: 'M3 12V3h9l9 9-9 9zM7.5 7.5h.01',
}

const COLORS: Record<LabelColor, string> = {
  mint: 'text-mint-700',
  brand: 'text-brand-700',
  amber: 'text-amber-700',
  rose: 'text-rose-600',
  sky: 'text-sky-700',
  violet: 'text-violet-700',
  slate: 'text-slate-600',
}

export function LabelGlyph({ iconKey, size = 16 }: { iconKey: string; size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={PATHS[iconKey] ?? PATHS.tag} />
    </svg>
  )
}

/** Icon tròn 28px: role=img + aria-label=tên nhãn, tooltip = mô tả. Không dùng màu làm tín hiệu duy nhất (mỗi nhãn một hình). */
export function LabelIcon({ label }: { label: Label }) {
  return (
    <span
      role="img"
      aria-label={label.name}
      title={label.description ? `${label.name}: ${label.description}` : label.name}
      data-testid="label-icon"
      className={`flex h-7 w-7 items-center justify-center rounded-full bg-white shadow-[0_1px_4px_rgba(31,26,36,.22)] ${COLORS[label.color_key] ?? COLORS.brand}`}
    >
      <LabelGlyph iconKey={label.icon_key} />
    </span>
  )
}
