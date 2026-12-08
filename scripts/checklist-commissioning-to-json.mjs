#!/usr/bin/env node
// Ubah checklist commissioning Markdown menjadi JSON template yang dipakai
// seeder. Sumber manusia: docs/checklist-commissioning-core.md.
//
// Usage: node scripts/checklist-commissioning-to-json.mjs
import fs from 'node:fs'
import path from 'node:path'

const source = 'docs/checklist-commissioning-core.md'
const target = 'internal/modules/commissioning/templates/core-v1.json'

const lines = fs.readFileSync(source, 'utf8').split(/\r?\n/)
const sections = []
const items = []
let section = null
let page = null
let sectionOrder = 0
let itemOrder = 0

const clean = (value) => value
  .replace(/\*\*/g, '')
  .replace(/`/g, '')
  .trim()

for (const line of lines) {
  const trimmed = line.trim()
  if (!trimmed.startsWith('|')) continue
  const cells = trimmed.split('|').slice(1, -1).map((cell) => cell.trim())
  if (cells.length !== 5) continue

  const [first, second] = cells
  const sectionMatch = first.match(/^\*\*(\d+)\*\*$/)
  if (sectionMatch) {
    sectionOrder += 1
    section = {
      no: Number(sectionMatch[1]),
      title: clean(second),
      sort_order: sectionOrder,
    }
    sections.push(section)
    page = null
    continue
  }

  const pageMatch = first.match(/^\d+\.\d+$/)
  if (pageMatch) {
    page = { no: first, title: clean(second) }
    continue
  }

  if (first === '' && second.startsWith('- ') && section && page) {
    itemOrder += 1
    const raw = second.replace(/^-\s*/, '').trim()
    const isBackfill = /^\*\*Backfill:\*\*/i.test(raw) || /^Backfill:/i.test(raw)
    items.push({
      section_no: section.no,
      page_no: page.no,
      page_title: page.title,
      process_text: clean(raw.replace(/^\*\*Backfill:\*\*\s*/i, '').replace(/^Backfill:\s*/i, '')),
      is_backfill: isBackfill,
      sort_order: itemOrder,
    })
  }
}

if (sections.length === 0 || items.length === 0) {
  console.error('Tidak ada section/item yang terbaca dari', source)
  process.exit(1)
}

const template = {
  code: 'core',
  version: 1,
  title: 'Commissioning Core',
  source_doc: source,
  sections,
  items,
}

fs.mkdirSync(path.dirname(target), { recursive: true })
fs.writeFileSync(target, JSON.stringify(template, null, 2) + '\n')
console.log(`wrote ${target}: ${sections.length} sections, ${items.length} items`)
