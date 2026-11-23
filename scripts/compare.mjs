// Compare top-level response shapes between the Laravel oracle (:8000) and Go (:8090).
// Usage: node scripts/compare.mjs
const paths = [
  '/api/organization/work-bases/options?active_only=1',
  '/api/organization/departments/options',
  '/api/organization/positions/options',
  '/api/organization/salary-grades',
  '/api/v1/employees?work_base_id=1&per_page=5',
  '/api/v1/employees/stats?work_base_id=1',
  '/api/v1/employees/71',
  '/api/v1/employees/salary-grid?work_base_id=1&pay_period_id=11',
  '/api/v1/employees/grouping/period?work_base_id=1&pay_period_id=11',
  '/api/v1/payroll/periods',
  '/api/v1/payroll/gaji-karyawan?work_base_id=1&period_id=11',
  '/api/v1/attendance/recap?work_base_id=1&period_id=11',
  '/api/v1/leave/requests?work_base_id=1&per_page=5',
  '/api/v1/leave/balances?work_base_id=1&period_id=11',
  '/api/v1/pph/roster?work_base_id=1&period_id=11',
  '/api/v1/reports/rekap-gaji?work_base_id=1&period_id=11',
  '/api/v1/laporan/kehadiran?work_base_id=1&period_id=11',
  '/api/v1/dashboard',
  '/api/v1/statistik/kehadiran',
  '/api/v1/settings/general',
  '/api/v1/settings/page-settings/admin.dashboard',
  '/api/v1/kasbon?work_base_id=1&pay_period_id=11',
  '/api/v1/attendance/prepare/list?work_base_id=1&period_id=11&per_page=5',
  '/api/v1/attendance/logs?work_base_id=1&period_id=11&per_page=5',
  '/api/v1/attendance/configs/sync-kehadiran',
  '/api/v1/employees/contracts?work_base_id=1&per_page=5',
  '/api/v1/employees/compensation?work_base_id=1&period_id=11',
  '/api/v1/employees/salary-records?work_base_id=1&pay_period_id=11&per_page=5',
  '/api/v1/employees/working-groups?work_base_id=1',
  '/api/v1/settings/payroll-configs/components',
  '/api/v1/settings/bpjs-configs',
  '/api/v1/settings/report-configs/rekap_gaji',
  '/api/v1/payroll/bpjs/keanggotaan?work_base_id=1&period_id=11',
  '/api/v1/pph/annual?year=2026&work_base_id=1',
  '/api/v1/statistik/payroll',
  '/api/v1/statistik/payroll/komposisi',
  '/api/v1/reports/lembur-uang-makan/resume?work_base_id=1&period_id=11',
  '/api/v1/reports/uang-makan/rekap?work_base_id=1&period_id=11',
  '/api/v1/reports/bpjs/bpjs?work_base_id=1&period_id=11',
  '/api/schedule/shifts',
  '/api/schedule/work-patterns',
  '/api/schedule/roster?work_base_id=1&period_id=11',
]

async function login(base) {
  const res = await fetch(`${base}/api/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: 'superadmin@uranop.com', password: 'PassTersulit2026' }),
  })
  const body = await res.json().catch(() => ({}))
  return body.token
}

const goToken = await login('http://127.0.0.1:8090')
const phpToken = await login('http://127.0.0.1:8000')
if (!goToken || !phpToken) {
  console.log('login failed', { go: !!goToken, php: !!phpToken })
  process.exit(1)
}

const shape = (v, depth = 0) => {
  if (Array.isArray(v)) return v.length ? [shape(v[0], depth + 1)] : []
  if (v && typeof v === 'object' && depth < 1) {
    const out = {}
    for (const k of Object.keys(v).sort()) out[k] = shape(v[k], depth + 1)
    return out
  }
  return v === null ? null : typeof v
}

async function get(base, token, path) {
  const res = await fetch(base + path, { headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' } })
  const text = await res.text()
  let body = null
  try {
    body = JSON.parse(text)
  } catch {}
  return { status: res.status, body, text }
}

let mismatches = 0
for (const path of paths) {
  const [go, php] = await Promise.all([get('http://127.0.0.1:8090', goToken, path), get('http://127.0.0.1:8000', phpToken, path)])
  const goShape = JSON.stringify(shape(go.body))
  const phpShape = JSON.stringify(shape(php.body))
  const same = go.status === php.status && goShape === phpShape
  if (!same) {
    mismatches++
    console.log(`DIFF ${path}`)
    console.log(`  go : ${go.status} ${goShape.slice(0, 220)}`)
    console.log(`  php: ${php.status} ${phpShape.slice(0, 220)}`)
  } else {
    console.log(`SAME ${path} (${go.status})`)
  }
}
console.log(`\n${paths.length - mismatches}/${paths.length} shapes identical`)
