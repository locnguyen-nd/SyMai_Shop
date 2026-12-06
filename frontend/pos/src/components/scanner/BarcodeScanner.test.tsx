import { render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { BarcodeScanner } from './BarcodeScanner'

afterEach(() => {
  vi.unstubAllGlobals()
  Reflect.deleteProperty(navigator, 'mediaDevices')
})

describe('BarcodeScanner', () => {
  it('không có camera → thông báo thân thiện, có nút quay lại', async () => {
    Object.defineProperty(navigator, 'mediaDevices', { value: undefined, configurable: true })
    const onClose = vi.fn()
    render(<BarcodeScanner onDetect={() => {}} onClose={onClose} />)
    expect(await screen.findByRole('alert')).toHaveTextContent('không hỗ trợ camera')
    screen.getByRole('button', { name: 'Quay lại' }).click()
    expect(onClose).toHaveBeenCalled()
  })

  it('từ chối quyền camera → nhắc cấp quyền', async () => {
    const getUserMedia = vi.fn().mockRejectedValue(new DOMException('x', 'NotAllowedError'))
    Object.defineProperty(navigator, 'mediaDevices', { value: { getUserMedia }, configurable: true })
    render(<BarcodeScanner onDetect={() => {}} onClose={() => {}} />)
    expect(await screen.findByRole('alert')).toHaveTextContent('Chưa cấp quyền')
  })

  it('BarcodeDetector đọc được mã → gọi onDetect đúng 1 lần dù khung hình lặp', async () => {
    const track = { stop: vi.fn(), getCapabilities: () => ({}) }
    const stream = { getTracks: () => [track], getVideoTracks: () => [track] }
    Object.defineProperty(navigator, 'mediaDevices', {
      value: { getUserMedia: vi.fn().mockResolvedValue(stream) },
      configurable: true,
    })
    vi.stubGlobal('BarcodeDetector', class { detect = async () => [{ rawValue: '4902705000001' }] })
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue()
    vi.spyOn(HTMLMediaElement.prototype, 'readyState', 'get').mockReturnValue(4)
    const onDetect = vi.fn()
    const { unmount } = render(<BarcodeScanner onDetect={onDetect} onClose={() => {}} />)
    await waitFor(() => expect(onDetect).toHaveBeenCalledWith('4902705000001'), { timeout: 3000 })
    await new Promise((r) => setTimeout(r, 450))
    expect(onDetect).toHaveBeenCalledTimes(1)
    unmount()
    expect(track.stop).toHaveBeenCalled()
  })
})
