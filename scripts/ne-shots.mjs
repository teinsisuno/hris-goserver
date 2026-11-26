// Ambil tangkapan layar halaman modul Non Karyawan lewat CDP.
// Prasyarat: server di PORT dan Edge headless dengan --remote-debugging-port.
const PORT = process.env.PORT || '8171'
const BASE = `http://127.0.0.1:${PORT}`
const OUT = process.env.OUT || 'shots'
const PAGES = [
  ['/admin/non-employee', 'non-employee-data'],
  ['/admin/non-employee/pph', 'non-employee-pph'],
  ['/admin/non-employee/laporan', 'non-employee-laporan'],
  ['/admin/pph/laporan-tahunan', 'pph-tahunan'],
]

import { writeFileSync, mkdirSync } from 'node:fs'

const login = await fetch(`${BASE}/api/login`, {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ email: 'superadmin@uranop.com', password: 'PassTersulit2026' }),
}).then((r) => r.json())

if (!login.token) {
  console.error('LOGIN GAGAL', login)
  process.exit(1)
}

const targets = await fetch('http://127.0.0.1:9222/json/list').then((r) => r.json())
const target = targets.find((t) => t.type === 'page')
if (!target) {
  console.error('Tidak ada target page')
  process.exit(1)
}

const ws = new WebSocket(target.webSocketDebuggerUrl)
let id = 0
const pending = new Map()
const errors = []

const send = (method, params = {}) =>
  new Promise((resolve) => {
    const msgId = ++id
    pending.set(msgId, resolve)
    ws.send(JSON.stringify({ id: msgId, method, params }))
  })

ws.onmessage = (event) => {
  const msg = JSON.parse(event.data)
  if (msg.id && pending.has(msg.id)) {
    pending.get(msg.id)(msg.result)
    pending.delete(msg.id)
  }
  if (msg.method === 'Runtime.exceptionThrown') {
    errors.push(msg.params.exceptionDetails.exception?.description || msg.params.exceptionDetails.text)
  }
  if (msg.method === 'Log.entryAdded' && msg.params.entry.level === 'error') {
    errors.push(msg.params.entry.text)
  }
}

await new Promise((resolve) => (ws.onopen = resolve))
await send('Page.enable')
await send('Runtime.enable')
await send('Log.enable')

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function goto(url, wait = 2200) {
  await send('Page.navigate', { url })
  await sleep(wait)
}

// Halaman login memuat SPA; set token lalu pindah ke halaman modul.
await goto(`${BASE}/login`)
await send('Runtime.evaluate', {
  expression: `localStorage.setItem('token', ${JSON.stringify(login.token)})`,
})

mkdirSync(OUT, { recursive: true })

for (const [path, name] of PAGES) {
  await goto(`${BASE}${path}`, 2600)
  const shot = await send('Page.captureScreenshot', { format: 'png' })
  writeFileSync(`${OUT}/${name}.png`, Buffer.from(shot.data, 'base64'))

  const info = await send('Runtime.evaluate', {
    expression: `JSON.stringify({
      url: location.pathname,
      rows: document.querySelectorAll('tbody tr').length,
      title: document.querySelector('.ui-page-title')?.textContent?.trim() || null,
      empty: document.querySelector('.ui-empty')?.textContent?.trim() || null
    })`,
    returnByValue: true,
  })
  console.log(name, info.result.value)
}

if (errors.length) {
  console.log('--- console errors ---')
  errors.slice(0, 10).forEach((line) => console.log(line))
}

ws.close()
