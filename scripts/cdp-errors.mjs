// Capture console errors and uncaught exceptions from a page via CDP.
// Usage: node scripts/cdp-errors.mjs <url> [ms]
const url = process.argv[2]
const wait = Number(process.argv[3] || 15000)

const targets = await fetch('http://127.0.0.1:9222/json/list').then((r) => r.json())
let target = targets.find((t) => t.type === 'page')
if (!target) {
  target = await fetch('http://127.0.0.1:9222/json/new?about:blank', { method: 'PUT' }).then((r) => r.json())
}

const ws = new WebSocket(target.webSocketDebuggerUrl)
let id = 0
const send = (method, params = {}) => ws.send(JSON.stringify({ id: ++id, method, params }))

ws.onopen = () => {
  send('Runtime.enable')
  send('Log.enable')
  send('Page.enable')
  send('Page.navigate', { url })
}

ws.onmessage = (event) => {
  const msg = JSON.parse(event.data)
  if (msg.method === 'Runtime.exceptionThrown') {
    const d = msg.params.exceptionDetails
    console.log('EXCEPTION:', d.text, d.exception?.description || d.exception?.value || '')
  }
  if (msg.method === 'Runtime.consoleAPICalled' && ['error', 'warning'].includes(msg.params.type)) {
    const text = msg.params.args.map((a) => a.value ?? a.description ?? '').join(' ')
    console.log(msg.params.type.toUpperCase() + ':', text.slice(0, 500))
  }
  if (msg.method === 'Log.entryAdded' && ['error', 'warning'].includes(msg.params.entry.level)) {
    console.log('LOG:', msg.params.entry.text.slice(0, 500))
  }
}

setTimeout(() => {
  ws.close()
  process.exit(0)
}, wait)
