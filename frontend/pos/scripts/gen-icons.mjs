// Sinh icon PWA PNG (192/512/maskable/apple-touch) không cần thư viện ngoài: nền hồng thương hiệu + hình lon sữa.
import { writeFileSync } from 'node:fs'
import { deflateSync } from 'node:zlib'

const PINK = [0xbe, 0x18, 0x5d], CREAM = [0xfd, 0xf2, 0xf8], MINT = [0x34, 0xd3, 0x99]

function crc32(buf) {
  let c, crc = ~0
  for (const b of buf) { c = (crc ^ b) & 0xff; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; crc = (crc >>> 8) ^ c }
  return ~crc >>> 0
}
function chunk(type, data) {
  const len = Buffer.alloc(4); len.writeUInt32BE(data.length)
  const td = Buffer.concat([Buffer.from(type), data])
  const crc = Buffer.alloc(4); crc.writeUInt32BE(crc32(td))
  return Buffer.concat([len, td, crc])
}
function roundRect(x, y, x0, y0, x1, y1, r) {
  if (x < x0 || x > x1 || y < y0 || y > y1) return false
  const cx = Math.min(Math.max(x, x0 + r), x1 - r), cy = Math.min(Math.max(y, y0 + r), y1 - r)
  return (x - cx) ** 2 + (y - cy) ** 2 <= r * r
}
function icon(size, { maskable = false } = {}) {
  const s = size / 512
  const raw = Buffer.alloc(size * (size * 4 + 1))
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0
    for (let x = 0; x < size; x++) {
      const X = x / s, Y = y / s
      // Vùng an toàn maskable: thu nhỏ hình 80% quanh tâm
      const k = maskable ? 0.8 : 1, U = 256 + (X - 256) / k, V = 256 + (Y - 256) / k
      let col = null, a = 255
      const bg = maskable ? true : roundRect(X, Y, 0, 0, 511, 511, 112)
      if (bg) col = PINK; else a = 0
      if (bg && roundRect(U, V, 196, 150, 316, 204, 8)) col = CREAM
      if (bg && roundRect(U, V, 166, 196, 346, 396, 40)) col = CREAM
      if (bg && (U - 256) ** 2 / 30 ** 2 + (V - 302) ** 2 / 36 ** 2 <= 1) col = MINT
      const o = y * (size * 4 + 1) + 1 + x * 4
      ;[raw[o], raw[o + 1], raw[o + 2]] = col ?? [0, 0, 0]
      raw[o + 3] = a
    }
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(size, 0); ihdr.writeUInt32BE(size, 4); ihdr[8] = 8; ihdr[9] = 6
  return Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), chunk('IHDR', ihdr), chunk('IDAT', deflateSync(raw)), chunk('IEND', Buffer.alloc(0))])
}
writeFileSync('public/pwa-192.png', icon(192))
writeFileSync('public/pwa-512.png', icon(512))
writeFileSync('public/pwa-512-maskable.png', icon(512, { maskable: true }))
writeFileSync('public/apple-touch-icon.png', icon(180, { maskable: true }))
console.log('ok')
