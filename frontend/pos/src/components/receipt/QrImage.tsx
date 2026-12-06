import { useEffect, useState } from 'react'
import QRCode from 'qrcode'

/** Vẽ QR ở client (gói `qrcode`) → <img> data URL; lỗi thì dùng `fallbackSrc` (ảnh VietQR dự phòng). */
export function QrImage({
  value,
  size,
  label,
  fallbackSrc,
  className,
}: {
  value: string | undefined
  size: number
  label: string
  fallbackSrc?: string
  className?: string
}) {
  const [src, setSrc] = useState<string | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let alive = true
    if (!value) return
    QRCode.toDataURL(value, { margin: 1, width: size * 2, errorCorrectionLevel: 'M' })
      .then((url) => alive && (setSrc(url), setFailed(false)))
      .catch(() => alive && setFailed(true))
    return () => {
      alive = false
    }
  }, [value, size])

  const shown = value ? src : null
  if (shown)
    return <img src={shown} width={size} height={size} alt={label} className={className} style={{ imageRendering: 'pixelated' }} />
  if ((failed || !value) && fallbackSrc) return <img src={fallbackSrc} width={size} height={size} alt={label} className={className} />
  return <div role="img" aria-label={label} style={{ width: size, height: size }} className={className} />
}
