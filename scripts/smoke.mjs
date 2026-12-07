#!/usr/bin/env node
// End-to-end smoke test for the flow shown in the demo.
// Usage: node scripts/smoke.mjs [--base=http://127.0.0.1:8090]
import fs from 'node:fs'

const base = (process.argv.find((a) => a.startsWith('--base=')) || '--base=http://127.0.0.1:8090').split('=')[1]
const ids = JSON.parse(fs.readFileSync('scripts/ids.json', 'utf8'))

const login = await fetch(`${base}/api/login`, {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ email: 'superadmin@uranop.com', password: 'PassTersulit2026' }),
})
const loginBody = await login.json().catch(() => ({}))
const token = loginBody.token
if (!token) {
  console.error('FAIL login', login.status, JSON.stringify(loginBody).slice(0, 200))
  process.exit(1)
}

const headers = { Authorization: `Bearer ${token}`, Accept: 'application/json' }
const checks = []

async function check(name, path, validate) {
  const started = Date.now()
  try {
    const res = await fetch(base + path, { headers })
    const ct = res.headers.get('content-type') || ''
    let body = null
    if (ct.includes('json')) body = await res.json().catch(() => null)
    else body = await res.text()
    const ok = res.ok && (!validate || validate(body))
    checks.push({ name, path, status: res.status, ok, ms: Date.now() - started })
    return body
  } catch (e) {
    checks.push({ name, path, status: 0, ok: false, error: e.message, ms: Date.now() - started })
    return null
  }
}

const hasData = (b) => b !== null && (Array.isArray(b) ? true : typeof b === 'object')

await check('user', '/api/user', (b) => b?.data?.permissions?.length > 0)
await check('company', '/api/company', (b) => 'name' in (b?.data || {}))
await check('dashboard', '/api/v1/dashboard', hasData)
await check('work-bases', '/api/organization/work-bases/options?active_only=1', hasData)
await check('departments', '/api/organization/departments/options', hasData)
await check('employees', `/api/v1/employees?work_base_id=${ids.work_base}&per_page=5`, (b) => Array.isArray(b?.data) || Array.isArray(b?.data?.data))
await check('employee-detail', `/api/v1/employees/${ids.employee}`, (b) => b?.data?.id === ids.employee)
await check('periods', '/api/v1/payroll/periods', hasData)
await check('payroll-components', '/api/v1/payroll/salary-components', hasData)
await check('payroll-thr-configs', '/api/v1/payroll/thr-configs', hasData)
await check('payroll-settings', '/api/v1/payroll/settings', hasData)
await check('attendance-overtime-rules', '/api/v1/attendance/overtime-rules', hasData)
await check('leave-types', '/api/v1/leave/types', hasData)
await check('attendance-recap', `/api/v1/attendance/recap?work_base_id=${ids.work_base}&period_id=${ids.period}`, hasData)
await check('payroll-gaji', `/api/v1/payroll/gaji-karyawan?work_base_id=${ids.work_base}&period_id=${ids.period}`, (b) => Array.isArray(b?.data) && b.data.length > 0)
await check('pph-roster', `/api/v1/pph/roster?work_base_id=${ids.work_base}&period_id=${ids.period}`, hasData)
await check('rekap-gaji', `/api/v1/reports/rekap-gaji?work_base_id=${ids.work_base}&period_id=${ids.period}`, hasData)
await check('laporan-kehadiran', `/api/v1/laporan/kehadiran?work_base_id=${ids.work_base}&period_id=${ids.period}`, hasData)

const spa = await fetch(`${base}/login`)
checks.push({ name: 'spa-login', path: '/login', status: spa.status, ok: spa.ok && (spa.headers.get('content-type') || '').includes('html') })

let failed = 0
for (const c of checks) {
  const tag = c.ok ? 'PASS' : 'FAIL'
  if (!c.ok) failed++
  console.log(`${tag} ${String(c.status).padEnd(4)} ${c.name.padEnd(20)} ${c.path}${c.error ? ' — ' + c.error : ''}`)
}
console.log(`\n${checks.length - failed}/${checks.length} passed`)
process.exit(failed ? 1 : 0)
