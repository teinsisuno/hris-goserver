// Temporary harness: render the Employee Placement board headlessly and dump the
// unplaced column so we can see what the browser actually shows.
import { setTimeout as sleep } from 'node:timers/promises'

const BASE = 'http://127.0.0.1:8090'
const CDP = 'http://127.0.0.1:9222'

async function cdpTarget() {
  for (let i = 0; i < 40; i++) {
    try {
      const list = await (await fetch(`${CDP}/json/list`)).json()
      const page = list.find((t) => t.type === 'page')
      if (page) return page
    } catch {}
    await sleep(250)
  }
  throw new Error('no CDP target')
}

const target = await cdpTarget()
const ws = new WebSocket(target.webSocketDebuggerUrl)
await new Promise((res, rej) => {
  ws.onopen = res
  ws.onerror = rej
})

let id = 0
const pending = new Map()
ws.onmessage = (ev) => {
  const msg = JSON.parse(ev.data)
  if (msg.id && pending.has(msg.id)) {
    pending.get(msg.id)(msg)
    pending.delete(msg.id)
  }
}

function send(method, params = {}) {
  const msgId = ++id
  ws.send(JSON.stringify({ id: msgId, method, params }))
  return new Promise((res) => pending.set(msgId, res))
}

await send('Page.enable')
await send('Runtime.enable')

async function evaluate(expression, awaitPromise = true) {
  const res = await send('Runtime.evaluate', { expression, awaitPromise, returnByValue: true })
  if (res.result?.exceptionDetails) {
    throw new Error(JSON.stringify(res.result.exceptionDetails))
  }
  return res.result?.result?.value
}

async function goto(url) {
  await send('Page.navigate', { url })
  await sleep(2500)
}

const login = await (await fetch(`${BASE}/api/login`, {
  method: 'POST',
  headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
  body: JSON.stringify({ email: 'superadmin@uranop.com', password: 'PassTersulit2026' }),
})).json()

await goto(`${BASE}/login`)
await evaluate(`localStorage.setItem('token', ${JSON.stringify(login.token)}); true`)
await goto(`${BASE}/admin/employees/daftar-karyawan?tab=placement`)
await sleep(3000)

const dump = await evaluate(`(() => {
  const cols = [...document.querySelectorAll('div.flex.flex-col.w-72')]
  return cols.map((col) => ({
    header: (col.querySelector('.text-xs.font-bold')?.textContent || '').trim(),
    count: (col.querySelector('.shrink-0.text-\\\\[11px\\\\]')?.textContent || '').trim(),
    cards: [...col.querySelectorAll('h4')].map((h) => h.textContent.trim()).slice(0, 10),
    emptyText: (col.querySelector('p.italic')?.textContent || '').trim(),
  }))
})()`)

console.log(JSON.stringify(dump, null, 2))
const bodyText = await evaluate(`document.body.innerText.slice(0, 3000)`)
console.log('---BODY---')
console.log(bodyText)
ws.close()
