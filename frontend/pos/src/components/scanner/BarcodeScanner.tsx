import { useEffect, useRef, useState } from 'react'
import { Button } from '../Button'

/**
 * Quét mã vạch bằng camera (dùng chung POS + kiểm kho).
 * API ổn định: { onDetect(code), onClose() }.
 * - Ưu tiên `BarcodeDetector` của trình duyệt; không có thì dùng @zxing/browser (nạp động).
 * - Quét liên tục; cùng một mã chỉ báo lại sau 1,5 giây. Component cha quyết định đóng hay không.
 * - Đèn flash hiện nút khi thiết bị hỗ trợ (torch).
 * - Không có camera / chưa cấp quyền → thông báo tiếng Việt, người dùng vẫn nhập tay được.
 */
export interface BarcodeScannerProps {
  onDetect(code: string): void
  onClose(): void
  /** Tùy chọn: hiển thị thu nhỏ trong luồng trang (không phủ toàn màn hình, không khóa Esc). Mặc định false. */
  compact?: boolean
}

interface DetectedBarcode {
  rawValue: string
}
interface BarcodeDetectorLike {
  detect(source: CanvasImageSource): Promise<DetectedBarcode[]>
}
type BarcodeDetectorCtor = new (opts?: { formats?: string[] }) => BarcodeDetectorLike

const FORMATS = ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'code_128', 'code_39', 'itf', 'qr_code']
const REPEAT_MS = 1500

let audioCtx: AudioContext | null = null
/** Bíp ngắn khi nhận mã (không làm hỏng nếu trình duyệt chặn âm thanh). */
function beep() {
  try {
    const Ctx = window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
    if (!Ctx) return
    audioCtx ??= new Ctx()
    const osc = audioCtx.createOscillator()
    const gain = audioCtx.createGain()
    osc.frequency.value = 1100
    gain.gain.value = 0.08
    osc.connect(gain).connect(audioCtx.destination)
    osc.start()
    osc.stop(audioCtx.currentTime + 0.1)
  } catch {
    /* bỏ qua */
  }
}

type Phase = { kind: 'starting' } | { kind: 'scanning' } | { kind: 'error'; message: string }

function cameraErrorMessage(e: unknown): string {
  const name = e instanceof DOMException ? e.name : ''
  if (name === 'NotAllowedError' || name === 'SecurityError')
    return 'Chưa cấp quyền dùng camera. Hãy cho phép camera trong cài đặt trình duyệt rồi mở lại.'
  if (name === 'NotFoundError' || name === 'OverconstrainedError') return 'Thiết bị này không có camera.'
  if (name === 'NotReadableError') return 'Camera đang được ứng dụng khác sử dụng. Hãy đóng ứng dụng đó rồi thử lại.'
  return 'Không mở được camera. Bạn có thể nhập mã bằng tay.'
}

export function BarcodeScanner({ onDetect, onClose, compact = false }: BarcodeScannerProps) {
  const videoRef = useRef<HTMLVideoElement>(null)
  const [phase, setPhase] = useState<Phase>({ kind: 'starting' })
  const [torch, setTorch] = useState<{ supported: boolean; on: boolean }>({ supported: false, on: false })
  const [lastCode, setLastCode] = useState('')
  const trackRef = useRef<MediaStreamTrack | null>(null)
  // Giữ callback mới nhất mà không khởi động lại camera mỗi lần render.
  const detectRef = useRef(onDetect)
  const closeRef = useRef(onClose)
  useEffect(() => {
    detectRef.current = onDetect
    closeRef.current = onClose
  })

  useEffect(() => {
    let cancelled = false
    let stream: MediaStream | null = null
    let stopLoop: (() => void) | null = null
    const last = { code: '', at: 0 }
    const emit = (code: string) => {
      const now = Date.now()
      if (!code || (code === last.code && now - last.at < REPEAT_MS)) return
      last.code = code
      last.at = now
      if (navigator.vibrate) navigator.vibrate(60)
      beep()
      setLastCode(code)
      detectRef.current(code)
    }

    async function start() {
      if (!navigator.mediaDevices?.getUserMedia) {
        setPhase({
          kind: 'error',
          message: 'Trình duyệt hoặc kết nối này không hỗ trợ camera (cần HTTPS). Bạn có thể nhập mã bằng tay.',
        })
        return
      }
      try {
        stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 }, height: { ideal: 720 } },
          audio: false,
        })
      } catch (e) {
        if (!cancelled) setPhase({ kind: 'error', message: cameraErrorMessage(e) })
        return
      }
      if (cancelled) {
        stream.getTracks().forEach((t) => t.stop())
        return
      }
      const video = videoRef.current
      if (!video) return
      const track = stream.getVideoTracks()[0]
      trackRef.current = track ?? null
      const caps = (track?.getCapabilities?.() ?? {}) as MediaTrackCapabilities & { torch?: boolean }
      setTorch({ supported: !!caps.torch, on: false })
      setPhase({ kind: 'scanning' })

      const Detector = (window as unknown as { BarcodeDetector?: BarcodeDetectorCtor }).BarcodeDetector
      if (Detector) {
        video.srcObject = stream
        await video.play?.()
        const detector = new Detector({ formats: FORMATS })
        let busy = false
        const timer = window.setInterval(async () => {
          if (busy || video.readyState < 2) return
          busy = true
          try {
            const found = await detector.detect(video)
            if (found[0]?.rawValue) emit(found[0].rawValue)
          } catch {
            /* khung hình lỗi → bỏ qua */
          } finally {
            busy = false
          }
        }, 180)
        stopLoop = () => window.clearInterval(timer)
      } else {
        const { BrowserMultiFormatReader } = await import('@zxing/browser')
        if (cancelled) return
        const reader = new BrowserMultiFormatReader()
        const controls = await reader.decodeFromStream(stream, video, (result) => {
          if (result) emit(result.getText())
        })
        stopLoop = () => controls.stop()
      }
    }

    void start()
    return () => {
      cancelled = true
      stopLoop?.()
      stream?.getTracks().forEach((t) => t.stop())
      trackRef.current = null
    }
  }, [])

  // Esc đóng.
  useEffect(() => {
    if (compact) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && closeRef.current()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [compact])

  async function toggleTorch() {
    const track = trackRef.current
    if (!track) return
    const next = !torch.on
    try {
      await track.applyConstraints({ advanced: [{ torch: next } as MediaTrackConstraintSet] })
      setTorch({ supported: true, on: next })
    } catch {
      setTorch({ supported: false, on: false })
    }
  }

  if (compact) {
    return (
      <div role="region" aria-label="Quét mã vạch bằng camera" className="relative h-[35dvh] min-h-40 overflow-hidden rounded-card bg-black text-white">
        <video ref={videoRef} playsInline muted className="size-full object-cover" />
        {phase.kind === 'scanning' && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center" aria-hidden>
            <div className="h-1/2 w-4/5 rounded-xl border-2 border-brand-300" />
          </div>
        )}
        {phase.kind === 'starting' && <p role="status" className="absolute inset-x-0 top-1/2 m-0 -translate-y-1/2 text-center text-base">Đang mở camera…</p>}
        {phase.kind === 'error' && (
          <div role="alert" className="absolute inset-0 flex items-center justify-center bg-black p-4 text-center text-base">{phase.message}</div>
        )}
        <div className="absolute top-2 right-2 flex gap-2">
          {torch.supported && (
            <button type="button" onClick={() => void toggleTorch()} aria-pressed={torch.on} className="min-h-11 rounded-[10px] bg-black/60 px-3 text-base font-semibold">
              {torch.on ? 'Tắt đèn' : 'Bật đèn'}
            </button>
          )}
          <button type="button" onClick={onClose} className="min-h-11 rounded-[10px] bg-white px-3 text-base font-semibold text-ink">Tắt camera</button>
        </div>
      </div>
    )
  }

  return (
    <div role="dialog" aria-modal="true" aria-label="Quét mã vạch bằng camera" className="fixed inset-0 z-50 flex flex-col bg-black text-white">
      <div className="flex items-center gap-2 px-3 py-2">
        <b className="flex-1 text-base">Quét mã vạch</b>
        {torch.supported && (
          <button
            type="button"
            onClick={() => void toggleTorch()}
            aria-pressed={torch.on}
            className="min-h-11 rounded-[10px] border border-white/40 px-4 text-base font-semibold"
          >
            {torch.on ? 'Tắt đèn' : 'Bật đèn'}
          </button>
        )}
        <button type="button" onClick={onClose} className="min-h-11 rounded-[10px] bg-white px-4 text-base font-semibold text-ink">
          Đóng
        </button>
      </div>
      <div className="relative min-h-0 flex-1">
        <video ref={videoRef} playsInline muted className="size-full object-cover" />
        {phase.kind === 'scanning' && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center" aria-hidden>
            <div className="h-1/3 w-4/5 rounded-xl border-2 border-brand-300" />
          </div>
        )}
        {phase.kind === 'starting' && (
          <p role="status" className="absolute inset-x-0 top-1/2 m-0 -translate-y-1/2 text-center text-base">Đang mở camera…</p>
        )}
        {phase.kind === 'error' && (
          <div role="alert" className="absolute inset-0 flex flex-col items-center justify-center gap-4 bg-black p-6 text-center">
            <p className="m-0 max-w-sm text-base">{phase.message}</p>
            <Button onClick={onClose} size="lg">Quay lại</Button>
          </div>
        )}
      </div>
      <p aria-live="polite" className="m-0 px-4 py-3 text-center text-base text-white/80 safe-bottom">
        {lastCode ? `Đã quét: ${lastCode}` : 'Đưa mã vạch vào khung, giữ chắc tay'}
      </p>
    </div>
  )
}
