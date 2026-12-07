import { colorOf } from './colors'
import { iconPath } from './icons'

export interface LabelLike {
  name?: string
  description?: string | null
  icon_key?: string
  color_key?: string
}

/** Nét SVG thuần (không nền) — dùng trong picker, chip, danh sách. Màu theo `currentColor` hoặc prop `color`. */
export function LabelGlyph({ iconKey, size = 16, color }: { iconKey?: string; size?: number; color?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color ?? 'currentColor'} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
      <path d={iconPath(iconKey)} />
    </svg>
  )
}

export interface LabelIconProps {
  label: LabelLike
  /** Đường kính (px). Mặc định 28 như card A. */
  size?: number
  /** `rail`: nền trắng đổ bóng như cột icon trên card; `soft`: nền nhạt theo màu nhãn (chip/preview). */
  variant?: 'rail' | 'soft'
}

/**
 * Icon nhãn tròn dùng chung (admin + storefront): role=img, aria-label = tên nhãn, tooltip = mô tả.
 * Không phụ thuộc Tailwind (style nội tuyến) để import được từ mọi app.
 */
export function LabelIcon({ label, size = 28, variant = 'rail' }: LabelIconProps) {
  const c = colorOf(label.color_key)
  const name = label.name ?? 'Nhãn'
  return (
    <span
      role="img"
      aria-label={name}
      title={label.description ? `${name}: ${label.description}` : name}
      data-testid="label-icon"
      style={{
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        width: size,
        height: size,
        flexShrink: 0,
        borderRadius: '50%',
        color: c.fg,
        background: variant === 'rail' ? '#fff' : c.bg,
        boxShadow: variant === 'rail' ? '0 1px 4px rgba(31,26,36,.22)' : undefined,
      }}
    >
      <LabelGlyph iconKey={label.icon_key} size={Math.round(size * 0.57)} />
    </span>
  )
}
