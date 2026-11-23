// Drive the real login form through CDP and verify the dashboard loads.
const targets = await fetch('http://127.0.0.1:9222/json/list').then((r) => r.json())
const target = targets.find((t) => t.type === 'page')
const ws = new WebSocket(target.webSocketDebuggerUrl)
let id = 0
const pending = new Map()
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
    console.log('EXCEPTION:', msg.params.exceptionDetails.exception?.description || msg.params.exceptionDetails.text)
  }
}

await new Promise((r) => (ws.onopen = r))
await send('Runtime.enable')
await send('Page.enable')
await send('Page.navigate', { url: 'http://127.0.0.1:8090/' })
await new Promise((r) => setTimeout(r, 2000))
await send('Runtime.evaluate', { expression: 'localStorage.clear()' })
await send('Page.navigate', { url: 'http://127.0.0.1:8090/login' })
await new Promise((r) => setTimeout(r, 2500))

const result = await send('Runtime.evaluate', {
  awaitPromise: true,
  returnByValue: true,
  expression: `(async () => {
    const setVal = (el, v) => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
      setter.call(el, v);
      el.dispatchEvent(new Event('input', { bubbles: true }));
    };
    const email = document.querySelector('input[type=email], input[name=email]');
    const pass = document.querySelector('input[type=password], input[name=password]');
    if (!email || !pass) return { error: 'inputs not found', html: document.body.innerText.slice(0, 300) };
    setVal(email, 'superadmin@uranop.com');
    setVal(pass, 'PassTersulit2026');
    await new Promise(r => setTimeout(r, 300));
    const btn = [...document.querySelectorAll('button')].find(b => /sign in|masuk/i.test(b.textContent));
    if (!btn) return { error: 'button not found' };
    btn.click();
    await new Promise(r => setTimeout(r, 5000));
    return {
      path: location.pathname,
      token: !!localStorage.getItem('token'),
      hasDashboard: document.body.innerText.includes('Dashboard'),
      greeting: document.body.innerText.includes('Selamat'),
      snippet: document.body.innerText.slice(0, 200),
    };
  })()`,
})
console.log(JSON.stringify(result.result?.value ?? result, null, 2))
ws.close()
process.exit(0)
