// Đối chiếu openapi ↔ router backend ↔ lời gọi API ở frontend. Chạy: node scripts/api-coverage.mjs > handoff/api-coverage.md
import fs from 'node:fs'
import path from 'node:path'

const root = path.resolve(import.meta.dirname, '..')
const METHODS = ['get', 'post', 'put', 'patch', 'delete']
const canon = (p) => p.replace(/^\/v1(?=\/)/, '').replace(/\$\{[^}]*\}/g, '{}').replace(/\{[^}]*\}/g, '{}').replace(/\/+$/, '').replace(/\?.*$/, '') || '/'

function walk(dir, exts, skip = /node_modules|\.astro|dist|schema\.d\.ts|[\\/]mock[\\/]|mocks|\.test\.|\.spec\.|e2e|_test\.go/) {
  const out = []
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name)
    if (skip.test(p)) continue
    if (e.isDirectory()) out.push(...walk(p, exts, skip))
    else if (exts.some((x) => p.endsWith(x))) out.push(p)
  }
  return out
}

// 1. openapi
const spec = fs.readFileSync(path.join(root, 'docs/04-api/openapi.yaml'), 'utf8').split('\n')
const ops = new Map() // "METHOD canon" -> raw
let inPaths = false
let cur = null
for (const l of spec) {
  if (/^paths:/.test(l)) { inPaths = true; continue }
  if (inPaths && /^\S/.test(l)) inPaths = false
  if (!inPaths) continue
  let m = l.match(/^  (\/[^:]*):\s*$/)
  if (m) { cur = m[1]; continue }
  m = l.match(/^    (get|post|put|patch|delete):/)
  if (m && cur) ops.set(`${m[1].toUpperCase()} ${canon(cur)}`, `${m[1].toUpperCase()} ${cur}`)
}

// 2. backend routes
const be = new Map()
for (const f of walk(path.join(root, 'backend/internal'), ['.go'])) {
  const lines = fs.readFileSync(f, 'utf8').split('\n')
  const stack = [] // {depth, prefix}
  let depth = 0
  for (const l of lines) {
    const pre = stack.map((s) => s.prefix).join('')
    const rm = l.match(/\.Route\("([^"]*)"/)
    const m = l.match(/\.(Get|Post|Put|Patch|Delete)\("(\/[^"]*)"/)
    if (m) {
      be.set(`${m[1].toUpperCase()} ${canon(pre + m[2])}`, f.replace(root, '').replaceAll('\\', '/'))
    }
    const hm = l.match(/\.(?:Handle|HandleFunc|MethodFunc)\("?(?:(GET|POST|PUT|PATCH|DELETE)",\s*")?(\/[^"]*)"/)
    if (hm && !m) be.set(`${hm[1] ?? 'ANY'} ${canon(pre + hm[2])}`, f.replace(root, '').replaceAll('\\', '/'))
    const open = (l.match(/\{/g) || []).length
    const close = (l.match(/\}/g) || []).length
    if (rm) stack.push({ depth: depth + open - close, prefix: rm[1] })
    depth += open - close
    while (stack.length && depth < stack[stack.length - 1].depth) stack.pop()
  }
}

// 3. frontend calls
const fe = new Map() // key -> Set(files)
const FE_DIRS = ['frontend/pos/src', 'frontend/storefront/src', 'frontend/packages/api/src']
const add = (k, f) => { if (!fe.has(k)) fe.set(k, new Set()); fe.get(k).add(f) }
for (const d of FE_DIRS) {
  for (const f of walk(path.join(root, d), ['.ts', '.tsx', '.astro'])) {
    const src = fs.readFileSync(f, 'utf8')
    const rel = f.replace(root, '').replaceAll('\\', '/').replace(/^\//, '')
    const re = /(?:\b(GET|POST|PUT|PATCH|DELETE)\(\s*|\bcall(?:<[^>]*>)?\(\s*['"](GET|POST|PUT|PATCH|DELETE)['"],\s*|\b(?:fetch|request|rawGet|http\.(?:get|post|put|patch|del))\(\s*)([`'"])(\/[^`'"]*)\3/g
    let m
    while ((m = re.exec(src))) {
      const method = m[1] || m[2] || 'ANY'
      add(`${method} ${canon(m[4])}`, rel)
    }
  }
}

let corpus = ''
for (const d of FE_DIRS) for (const f of walk(path.join(root, d), ['.ts', '.tsx', '.astro'])) corpus += fs.readFileSync(f, 'utf8') + ' '
// CrudTab gọi động /admin/${name}
const crudNames = [...corpus.matchAll(/name=["']([a-z-]+)["']\s+title=/gs)].map((m) => m[1])
for (const n of crudNames) for (const suffix of ['', '/{}']) for (const mt of ['GET', 'POST', 'PUT', 'DELETE']) add(`${mt} /admin/${n}${suffix}`, 'pos/src/features/marketing/crud.tsx')
const loose = (p) => {
  const pre = p.replace(/\/\{.*$/, '')
  return pre.length > 3 && (corpus.includes(`'${pre}`) || corpus.includes('`' + pre) || corpus.includes(`"${pre}`))
}
const feKeys = [...fe.keys()]
const feHas = (key) => {
  if (fe.has(key)) return fe.get(key)
  const [meth, p] = key.split(' ')
  if (fe.has(`ANY ${p}`)) return fe.get(`ANY ${p}`)
  return null
}
const files = (s) => [...s].map((x) => x.replace(/^frontend\//, '')).slice(0, 2).join(', ')

const rows = []
for (const [key, raw] of ops) {
  const inBe = be.has(key) || be.has(`ANY ${key.split(' ')[1]}`)
  let f = feHas(key)
  if (!f && loose(key.split(' ')[1])) f = new Set(['(gọi gián tiếp, khớp tiền tố)'])
  rows.push({ raw, inBe, fe: f })
}
const missingFe = rows.filter((r) => r.inBe && !r.fe)
const missingBe = rows.filter((r) => !r.inBe)
const feOnly = feKeys.filter((k) => !ops.has(k) && !k.startsWith('ANY ') && !ops.has(`${k.split(' ')[0]} ${k.split(' ')[1]}`))
const beOnly = [...be.keys()].filter((k) => !ops.has(k) && !k.startsWith('ANY '))

const out = []
out.push('# Đối chiếu API: openapi ↔ backend ↔ frontend')
out.push('')
out.push('Sinh bằng `node scripts/api-coverage.mjs` (so khớp tĩnh theo đường dẫn chuẩn hóa; `{id}` và `${id}` coi như nhau). Bảng chỉ liệt kê điểm lệch, mục đã nối không liệt kê.')
out.push('')
out.push(`- Thao tác trong openapi: ${ops.size}; route backend dò được: ${be.size}; lời gọi frontend dò được: ${fe.size}.`)
out.push(`- Có ở openapi + backend nhưng frontend chưa gọi: ${missingFe.length}.`)
out.push(`- Có ở openapi nhưng backend chưa có route: ${missingBe.length}.`)
out.push('')
const table = (title, head, items) => {
  out.push(`## ${title}`, '')
  if (!items.length) { out.push('Không có.', ''); return }
  out.push(head, head.replace(/[^|]/g, '-'))
  for (const i of items) out.push(i)
  out.push('')
}
table('A. Backend đã có, frontend chưa gọi', '| Thao tác | Ghi chú |', missingFe.map((r) => `| \`${r.raw}\` | |`).sort())
table('B. Openapi có, backend chưa có route', '| Thao tác |', missingBe.map((r) => `| \`${r.raw}\` |`).sort())
table('C. Frontend gọi nhưng openapi không có', '| Lời gọi | Tệp |', feOnly.map((k) => `| \`${k}\` | ${files(fe.get(k))} |`).sort())
table('D. Backend có route nhưng openapi không có', '| Route | Tệp |', beOnly.map((k) => `| \`${k}\` | ${be.get(k)} |`).sort())
process.stdout.write(out.join('\n'))
