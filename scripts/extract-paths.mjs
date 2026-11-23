#!/usr/bin/env node
// Extract every /api/... path literal used by the Vue frontend.
// Output: scripts/api-paths.json (sorted unique normalized paths).
import fs from 'node:fs'
import path from 'node:path'

const root = path.resolve('web/src')
const out = new Map()

function walk(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) walk(full)
    else if (/\.(vue|js)$/.test(entry.name)) scan(full)
  }
}

function scan(file) {
  const src = fs.readFileSync(file, 'utf8')
  // Direct string literals and template literals containing /api/
  const re = /(['"`])(\/api\/[^'"`\s]*)\1/g
  let m
  while ((m = re.exec(src))) {
    let p = m[2]
    if (p.includes('${')) {
      p = p.replace(/\$\{[^}]*\}/g, ':id')
    }
    p = p.split('?')[0].replace(/\/+$/, '')
    if (!p.startsWith('/api/')) continue
    if (!out.has(p)) out.set(p, new Set())
    out.get(p).add(path.relative(root, file).replaceAll('\\', '/'))
  }
}

walk(root)
const rows = [...out.entries()]
  .sort(([a], [b]) => a.localeCompare(b))
  .map(([p, files]) => ({ path: p, files: [...files].sort() }))

fs.mkdirSync('scripts', { recursive: true })
fs.writeFileSync('scripts/api-paths.json', JSON.stringify(rows, null, 2))
console.log(`extracted ${rows.length} distinct API paths`)
