// 截图工具：用于人工核对界面
// 用法：node screenshot.mjs      （截图输出到 RSS_E2E_DIR，默认 %TEMP%\rss-e2e）
import { mkdirSync, writeFileSync } from 'node:fs'

const BASE = 'http://127.0.0.1:14080'
const DEBUG = 'http://127.0.0.1:9222'
const OUT = process.env.RSS_E2E_DIR || process.env.TEMP + '\\rss-e2e'
mkdirSync(OUT, { recursive: true })

const sleep = ms => new Promise(r => setTimeout(r, ms))

const targets = await (await fetch(DEBUG + '/json/list')).json()
const page = targets.find(t => t.type === 'page')
const ws = new WebSocket(page.webSocketDebuggerUrl)
await new Promise((resolve, reject) => {
  ws.addEventListener('open', resolve)
  ws.addEventListener('error', reject)
})

let id = 0
const pending = new Map()
ws.addEventListener('message', event => {
  const msg = JSON.parse(event.data)
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id)
    pending.delete(msg.id)
    msg.error ? reject(new Error(JSON.stringify(msg.error))) : resolve(msg.result)
  }
})
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const mid = ++id
  pending.set(mid, { resolve, reject })
  ws.send(JSON.stringify({ id: mid, method, params }))
})
const evaluate = async expression => {
  const res = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
  if (res.exceptionDetails) throw new Error(res.exceptionDetails.exception?.description || res.exceptionDetails.text)
  return res.result.value
}
const waitFor = async (expr, label, timeout = 20000) => {
  const started = Date.now()
  while (Date.now() - started < timeout) {
    try { if (await evaluate(expr)) return true } catch { }
    await sleep(200)
  }
  throw new Error('timeout: ' + label)
}

const shot = async name => {
  const res = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false })
  const file = `${OUT}\\shot-${name}.png`
  writeFileSync(file, Buffer.from(res.data, 'base64'))
  console.log('saved ' + file)
}

await send('Page.enable')
await send('Runtime.enable')
await send('Network.enable')
await send('Network.setCacheDisabled', { cacheDisabled: true })

// 登录
await send('Page.navigate', { url: BASE + '/#/login' })
await waitFor(`!!document.querySelector('input[type=password]')`, 'login')
await evaluate(`(() => {
  const set = (sel, v) => { const el = document.querySelector(sel); const s = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set; s.call(el, v); el.dispatchEvent(new Event('input', { bubbles: true })); };
  set('input[type=text]', 'admin'); set('input[type=password]', 'testpass');
  document.querySelector('form').requestSubmit(); return true;
})()`)
await waitFor(`document.querySelectorAll('a[data-article-index]').length > 0`, 'cards')
await sleep(1200)

// 确保亮色
await evaluate(`localStorage.setItem('rss_theme','light'), true`)
await send('Page.reload')
await waitFor(`document.querySelectorAll('a[data-article-index]').length > 0`, 'cards after reload')
await sleep(1500)
await shot('light')

// 暗色
await evaluate(`localStorage.setItem('rss_theme','dark'), document.documentElement.classList.add('dark'), true`)
await sleep(600)
await shot('dark')

// 状态面板
await evaluate(`(() => { const el = Array.from(document.querySelectorAll('button')).find(b => (b.getAttribute('title')||'').startsWith('抓取状态')); el && el.click(); return true })()`)
await waitFor(`document.body.textContent.includes('抓取状态与诊断')`, 'status panel')
await sleep(1500)
await shot('status')
await evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), true`)
await sleep(500)

// 设置面板
await evaluate(`(() => { const el = Array.from(document.querySelectorAll('button')).find(b => (b.getAttribute('title')||'') === '设置'); el && el.click(); return true })()`)
await waitFor(`document.body.textContent.includes('历史文章保留')`, 'settings panel')
await sleep(1500)
await shot('settings')
await evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), true`)
await sleep(500)

// 自绘下拉菜单（亮色 / 暗色）
await evaluate(`document.documentElement.classList.remove('dark'), localStorage.setItem('rss_theme','light'), true`)
await sleep(500)
await evaluate(`(() => { const el = Array.from(document.querySelectorAll('button')).find(b => (b.getAttribute('title')||'') === '排序方式'); el && el.click(); return true })()`)
await sleep(600)
await shot('dropdown-light')
await evaluate(`(() => { const el = Array.from(document.querySelectorAll('button')).find(b => (b.getAttribute('title')||'') === '排序方式'); el && el.click(); return true })()`)
await sleep(400)
await evaluate(`document.documentElement.classList.add('dark'), localStorage.setItem('rss_theme','dark'), true`)
await sleep(500)
await evaluate(`(() => { const el = Array.from(document.querySelectorAll('button')).find(b => (b.getAttribute('title')||'') === '时间范围'); el && el.click(); return true })()`)
await sleep(600)
await shot('dropdown-dark')
await evaluate(`(() => { const el = Array.from(document.querySelectorAll('button')).find(b => (b.getAttribute('title')||'') === '时间范围'); el && el.click(); return true })()`)
await sleep(400)

// 移动端宽度
await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true })
await sleep(1200)
await shot('mobile')

// 移动端侧边栏（检查底部内容是否被遮挡）
await evaluate(`(() => {
  const btn = Array.from(document.querySelectorAll('header button')).find(b => b.querySelector('.ph-list'));
  if (btn) btn.click();
  return true;
})()`)
await sleep(900)
await shot('mobile-sidebar')
await send('Emulation.clearDeviceMetricsOverride')
await sleep(500)

// 桌面端侧边栏订阅搜索
await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false })
await sleep(900)
const setSidebarSearch = value => `(() => {
  const el = document.querySelector('aside input[aria-label="搜索订阅源"]');
  if (!el) return false;
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
  setter.call(el, ${JSON.stringify(value)});
  el.dispatchEvent(new Event('input', { bubbles: true }));
  return true;
})()`
await evaluate(setSidebarSearch('blog'))
await sleep(700)
await shot('sidebar-search')
await evaluate(setSidebarSearch(''))
await send('Emulation.clearDeviceMetricsOverride')

ws.close()
console.log('done')
