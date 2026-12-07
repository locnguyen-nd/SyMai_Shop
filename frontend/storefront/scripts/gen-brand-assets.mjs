// Sinh ảnh PNG thương hiệu (OG 1200×630, icon 512/180/32) từ favicon.svg + font self-host.
// Chạy: node scripts/gen-brand-assets.mjs  (cần Playwright + Edge/Chromium). Kết quả commit vào public/.
import { chromium } from '@playwright/test'
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { dirname, join } from 'node:path'

const root = join(dirname(fileURLToPath(import.meta.url)), '..', 'public')
const svg = readFileSync(join(root, 'favicon.svg'), 'utf8')
const font = (w, sub) => pathToFileURL(join(root, 'fonts', `be-vietnam-pro-${sub}-${w}.woff2`)).href
const faces = [400, 700]
  .flatMap((w) => ['vietnamese', 'latin'].map((s) => `@font-face{font-family:'BVP';font-weight:${w};src:url(${font(w, s)}) format('woff2')}`))
  .join('')

const og = `<html><body style="margin:0"><style>${faces}
.c{width:1200px;height:630px;background:linear-gradient(135deg,#be185d,#f472b6);display:flex;align-items:center;gap:56px;padding:0 80px;box-sizing:border-box;font-family:BVP,sans-serif;color:#fff}
.i{width:240px;height:240px;flex:none}.i svg{width:100%;height:100%}
h1{font-size:92px;line-height:1.05;margin:0;font-weight:700}p{margin:18px 0 0;font-size:38px;font-weight:400;opacity:.95}
b{display:inline-block;margin-top:30px;background:#fff;color:#9d174d;border-radius:999px;padding:10px 28px;font-size:32px}</style>
<div class="c"><div class="i">${svg}</div><div><h1>Sỹ Mai Shop</h1><p>Sữa · Bỉm · Đồ ăn dặm chính hãng cho mẹ và bé</p><b>Miễn phí giao hàng · 0965 789 728</b></div></div></body></html>`

const icon = (n) => `<html><body style="margin:0"><div style="width:${n}px;height:${n}px">${svg.replace('<svg ', `<svg width="${n}" height="${n}" `)}</div></body></html>`

const browser = await chromium.launch({ channel: process.env.PW_CHANNEL ?? 'msedge' })
async function shot(html, w, h, file) {
  const page = await browser.newPage({ viewport: { width: w, height: h }, deviceScaleFactor: 1 })
  await page.setContent(html)
  await page.evaluate(() => document.fonts.ready)
  writeFileSync(join(root, file), await page.screenshot({ type: 'png', omitBackground: true }))
  await page.close()
}
await shot(og, 1200, 630, 'og-default.png')
await shot(icon(512), 512, 512, 'icon-512.png')
await shot(icon(180), 180, 180, 'apple-touch-icon.png')
await shot(icon(32), 32, 32, 'favicon-32.png')
await browser.close()
console.log('ok')
