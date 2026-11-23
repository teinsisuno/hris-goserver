// Visit every admin page in a headless browser and report blank pages or JS errors.
// Usage: node scripts/page-sweep.mjs
import fs from 'node:fs'

const pages = JSON.parse(fs.readFileSync('scripts/pages.json', 'utf8'))
const login = await fetch('http://127.0.0.1:8090/api/login', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ email: 'superadmin@uranop.com', password: 'PassTersulit2026' }),
})
const { token } = await login.json()

const targets = await fetch('http://127.0.0.1:9222/json/list').then((r) => r.json())
const target = targets.find((t) => t.type === 'page')
const ws = new WebSocket(target.webSocketDebuggerUrl)
let id = 0
const pending = new Map()
let exceptions = []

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
    exceptions.push(msg.params.exceptionDetails.exception?.description || msg.params.exceptionDetails.text)
  }
}

await new Promise((r) => (ws.onopen = r))
await send('Runtime.enable')
await send('Page.enable')
await send('Page.navigate', { url: 'http://127.0.0.1:8090/' })
await new Promise((r) => setTimeout(r, 1500))
await send('Runtime.evaluate', { expression: `localStorage.setItem('token', ${JSON.stringify(token)})` })

const failures = []
for (const page of pages) {
  exceptions = []
  await send('Page.navigate', { url: 'http://127.0.0.1:8090' + page })
  await new Promise((r) => setTimeout(r, 2600))
  const res = await send('Runtime.evaluate', {
    returnByValue: true,
    expression: `(() => {
      const app = document.querySelector('#app')
      return {
        path: location.pathname,
        html: app ? app.innerHTML.length : 0,
        text: document.body.innerText.trim().length,
        title: document.title,
      }
    })()`,
  })
  const value = res.result?.value || {}
  const blank = value.html < 100 || value.text < 40
  const err = exceptions.find((e) => !/ResizeObserver|Tracking Prevention/.test(e))
  if (blank || err) {
    failures.push({ page, ...value, blank, err: err ? err.slice(0, 300) : '' })
    console.log(`FAIL ${page} html=${value.html} text=${value.text}${err ? ' — ' + err.slice(0, 180) : ''}`)
  } else {
    console.log(`ok   ${page}`)
  }
}

fs.writeFileSync('scripts/page-sweep-report.json', JSON.stringify(failures, null, 2))
console.log(`\n${pages.length - failures.length}/${pages.length} pages rendered`)
ws.close()
process.exit(failures.length ? 1 : 0)
