#!/usr/bin/env node
// Hit every GET path the Vue frontend calls and report status + response shape.
// Usage: node scripts/sweep.mjs [--all] [--base=http://127.0.0.1:8090]
import fs from 'node:fs'

const args = process.argv.slice(2)
const base = (args.find((a) => a.startsWith('--base=')) || '--base=http://127.0.0.1:8090').split('=')[1]
const includeHeavy = args.includes('--all')

const paths = JSON.parse(fs.readFileSync('scripts/api-paths.json', 'utf8'))
const ids = JSON.parse(fs.readFileSync('scripts/ids.json', 'utf8'))

const idFor = (p) => {
  if (p.includes('/employees/') && !p.includes('/contracts') && !p.includes('/documents') && !p.includes('/families'))
    return ids.employee
  if (p.includes('/work-bases/')) return ids.work_base
  if (p.includes('/periods/') || p.includes('/pay-periods/')) return ids.period
  if (p.includes('/contracts/')) return ids.contract
  if (p.includes('/leave/requests/')) return ids.leave_request
  if (p.includes('/leave/types/')) return ids.leave_type
  if (p.includes('/departments/')) return ids.department
  if (p.includes('/positions/')) return ids.position
  if (p.includes('/shifts/')) return ids.shift
  if (p.includes('/work-patterns/')) return ids.work_pattern
  if (p.includes('/calendars/')) return ids.calendar
  if (p.includes('/holidays/')) return ids.holiday
  if (p.includes('/salary-records/')) return ids.salary
  if (p.includes('/roster/') || p.includes('/rosters/')) return ids.roster
  if (p.includes('/roles/')) return ids.role
  if (p.includes('/permissions/')) return ids.permission
  if (p.includes('/admins/')) return ids.user
  if (p.includes('/attendance/') || p.includes('/audit/')) return ids.attendance
  return 1
}

const defaults = new URLSearchParams({
  work_base_id: String(ids.work_base),
  period_id: String(ids.period),
  pay_period_id: String(ids.period),
  year: '2026',
  month: '11',
  start_date: '2026-10-25',
  end_date: '2026-11-24',
  employee_id: String(ids.employee),
  per_page: '15',
  page: '1',
})

function fill(p) {
  if (p.includes('options:id')) return null
  const id = idFor(p)
  let replaced = p.replace(/:id/g, String(id))
  replaced += (replaced.includes('?') ? '&' : '?') + defaults.toString()
  return replaced
}

function skip(p) {
  if (!includeHeavy && /\/(export|print|download|template|excel|preview|pdf)(\/|$)/.test(p)) return true
  if (/\/(login|logout)/.test(p)) return true
  return false
}

const login = await fetch(`${base}/api/login`, {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ email: 'superadmin@uranop.com', password: 'PassTersulit2026' }),
})
if (!login.ok) {
  console.error('login failed', login.status)
  process.exit(1)
}
const { token } = await login.json()

const results = []
for (const { path } of paths) {
  if (skip(path)) continue
  const filled = fill(path)
  if (!filled) continue
  const url = base + filled
  let status = 0
  let keys = ''
  let error = ''
  try {
    const res = await fetch(url, { headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' } })
    status = res.status
    const ct = res.headers.get('content-type') || ''
    if (ct.includes('json')) {
      const body = await res.json().catch(() => null)
      if (body && typeof body === 'object') {
        keys = Object.keys(body).slice(0, 8).join(',')
        if (!res.ok && body.message) error = String(body.message).slice(0, 120)
      }
    } else {
      keys = ct.split(';')[0]
    }
  } catch (e) {
    error = e.message
  }
  results.push({ path, url, status, keys, error })
}

const counts = {}
for (const r of results) counts[r.status] = (counts[r.status] || 0) + 1
results.sort((a, b) => a.status - b.status || a.path.localeCompare(b.path))
fs.writeFileSync('scripts/sweep-report.json', JSON.stringify(results, null, 2))

console.log('status counts:', counts)
for (const r of results.filter((r) => r.status !== 200)) {
  console.log(String(r.status).padEnd(4), r.path, r.error ? '— ' + r.error : '')
}
console.log(`\n${results.length} endpoints checked, report: scripts/sweep-report.json`)
