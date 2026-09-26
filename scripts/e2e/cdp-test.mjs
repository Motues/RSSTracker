// 前端端到端测试：通过 Chrome DevTools Protocol 驱动无头浏览器
// 覆盖：登录、列表渲染、搜索、排序、时间范围、收藏、视图切换、分组视图、暗色模式、快捷键、批量多选
const BASE = 'http://127.0.0.1:14080'
const DEBUG = 'http://127.0.0.1:9222'
const FEED = 'http://127.0.0.1:18081'

let pass = 0
let fail = 0
const failures = []

function check(name, cond, detail = '') {
  if (cond) {
    pass++
    console.log('PASS  ' + name)
  } else {
    fail++
    failures.push(name + ' :: ' + detail)
    console.log('FAIL  ' + name + '  ->  ' + detail)
  }
}

const sleep = ms => new Promise(r => setTimeout(r, ms))

// ---------- 1. 用 API 准备测试数据 ----------
async function api(method, path, body, token) {
  const headers = {}
  if (token) headers.Authorization = 'Bearer ' + token
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch(BASE + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await res.text()
  let json = null
  try { json = JSON.parse(text) } catch { }
  return { status: res.status, json, text }
}

async function prepare() {
  const login = await api('POST', '/api/login', { username: 'admin', password: 'testpass' })
  if (login.status !== 200) throw new Error('登录失败: ' + login.text)
  const token = login.json.token

  // 清空现有数据
  const folders = await api('GET', '/api/folders', undefined, token)
  for (const folder of folders.json?.data || []) {
    await api('DELETE', `/api/folders/${folder.id}?with_feeds=true`, undefined, token)
  }
  const existing = await api('GET', '/api/feeds', undefined, token)
  const ids = (existing.json?.data || []).map(f => f.id)
  if (ids.length) await api('POST', '/api/feeds/batch', { action: 'delete', ids }, token)

  // 两个订阅源：一个网站首页（自动发现），一个栏目页（自动发现）
  const add1 = await api('POST', '/api/feeds', { url: FEED + '/' }, token)
  const add2 = await api('POST', '/api/feeds', { url: FEED + '/blog' }, token)
  const feed1 = add1.json.data.id
  const feed2 = add2.json.data.id

  // 两个分组，第二个为空分组用于测试 UI
  const f1 = await api('POST', '/api/folders', { name: 'Tech' }, token)
  const f2 = await api('POST', '/api/folders', { name: 'News' }, token)
  await api('POST', '/api/feeds/batch', { action: 'move', ids: [feed2], move_to: String(f1.json.data.id) }, token)

  // 首次抓取的文章默认是已读，这里全部改回未读，便于验证未读筛选
  const articles = await api('GET', '/api/articles?read_status=all&size=100', undefined, token)
  for (const article of articles.json.data.articles) {
    await api('PATCH', `/api/articles/${article.id}/unread`, undefined, token)
  }

  return {
    token,
    feed1,
    feed2,
    techFolder: f1.json.data.id,
    newsFolder: f2.json.data.id,
    discoveryOk: add1.json.data.discovered === true && add2.json.data.discovered === true,
    unreadCount: articles.json.data.total_articles,
  }
}

// ---------- 2. CDP 客户端 ----------
class Cdp {
  constructor(ws) {
    this.ws = ws
    this.id = 0
    this.pending = new Map()
    this.errors = []
    ws.addEventListener('message', event => {
      const msg = JSON.parse(event.data)
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id)
        this.pending.delete(msg.id)
        if (msg.error) reject(new Error(JSON.stringify(msg.error)))
        else resolve(msg.result)
        return
      }
      if (msg.method === 'Runtime.exceptionThrown') {
        const d = msg.params.exceptionDetails
        this.errors.push('exception: ' + (d?.exception?.description || d?.text || 'unknown'))
      } else if (msg.method === 'Runtime.consoleAPICalled' && msg.params.type === 'error') {
        this.errors.push('console.error: ' + msg.params.args.map(a => a.value ?? a.description ?? '').join(' '))
      } else if (msg.method === 'Log.entryAdded' && msg.params.entry.level === 'error') {
        this.errors.push('log: ' + msg.params.entry.text + ' ' + (msg.params.entry.url || ''))
      }
    })
  }

  send(method, params = {}) {
    return new Promise((resolve, reject) => {
      const id = ++this.id
      this.pending.set(id, { resolve, reject })
      this.ws.send(JSON.stringify({ id, method, params }))
    })
  }

  async evaluate(expression) {
    const res = await this.send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (res.exceptionDetails) {
      throw new Error('evaluate failed: ' + (res.exceptionDetails.exception?.description || res.exceptionDetails.text))
    }
    return res.result.value
  }

  async waitFor(expression, label, timeout = 20000) {
    const started = Date.now()
    while (Date.now() - started < timeout) {
      try {
        if (await this.evaluate(expression)) return true
      } catch (e) { /* 页面切换期间忽略 */ }
      await sleep(200)
    }
    throw new Error('等待超时: ' + (label || expression))
  }
}

const setInput = (selector, value) => `(() => {
  const el = document.querySelector(${JSON.stringify(selector)});
  if (!el) return false;
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
  setter.call(el, ${JSON.stringify(value)});
  el.dispatchEvent(new Event('input', { bubbles: true }));
  return true;
})()`

const clickByTitle = prefix => `(() => {
  const el = Array.from(document.querySelectorAll('button')).find(b => (b.getAttribute('title') || '').startsWith(${JSON.stringify(prefix)}));
  if (!el) return false;
  el.click();
  return true;
})()`

const clickByText = text => `(() => {
  const el = Array.from(document.querySelectorAll('button')).find(b => b.textContent.trim() === ${JSON.stringify(text)});
  if (!el) return false;
  el.click();
  return true;
})()`

const cardTitles = `Array.from(document.querySelectorAll('a[data-article-index]')).map(a => (a.querySelector('h3')?.textContent || a.textContent).trim())`

async function main() {
  const data = await prepare()
  console.log(`[prep] feeds=${data.feed1},${data.feed2} folders=${data.techFolder},${data.newsFolder} unread=${data.unreadCount} discovery=${data.discoveryOk}`)
  check('API 准备：自动发现成功', data.discoveryOk)
  check('API 准备：存在未读文章', data.unreadCount > 0, 'unread=' + data.unreadCount)

  // 找到页面目标
  const targets = await (await fetch(DEBUG + '/json/list')).json()
  const page = targets.find(t => t.type === 'page')
  if (!page) throw new Error('没有找到可用的页面目标')

  const ws = new WebSocket(page.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve)
    ws.addEventListener('error', reject)
  })
  const cdp = new Cdp(ws)
  await cdp.send('Page.enable')
  await cdp.send('Runtime.enable')
  await cdp.send('Log.enable')
  await cdp.send('Network.enable')
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true })

  // ---------- 登录页 ----------
  await cdp.send('Page.navigate', { url: BASE + '/#/login' })
  await cdp.waitFor(`!!document.querySelector('input[type=password]')`, '登录表单')
  check('登录页渲染出表单', true)
  check('登录页有 no-referrer meta', await cdp.evaluate(`document.querySelector('meta[name="referrer"]')?.content === 'no-referrer'`))
  check('登录页声明了 favicon', await cdp.evaluate(`!!document.querySelector('link[rel="icon"]')`))

  // 走真实登录流程
  await cdp.evaluate(setInput('input[type=text]', 'admin'))
  await cdp.evaluate(setInput('input[type=password]', 'testpass'))
  await cdp.evaluate(`document.querySelector('form').requestSubmit(), true`)
  await cdp.waitFor(`!!document.querySelector('aside')`, '登录后进入主界面')
  check('真实登录流程可用', true)

  // ---------- 列表渲染 ----------
  await cdp.waitFor(`document.querySelectorAll('a[data-article-index]').length > 0`, '文章卡片')
  const allTitles = await cdp.evaluate(cardTitles)
  check('文章列表渲染', allTitles.length === data.unreadCount, `rendered=${allTitles.length} expected=${data.unreadCount}`)
  check('侧边栏渲染订阅与分组', await cdp.evaluate(`document.querySelector('aside').textContent.includes('Tech') && document.querySelector('aside').textContent.includes('News')`))
  check('侧边栏显示未读计数', /\d/.test(await cdp.evaluate(`document.querySelector('aside').textContent`)))
  check('结果统计信息显示', (await cdp.evaluate(`document.querySelector('header p')?.textContent || ''`)).includes('共'))

  // ---------- 搜索 ----------
  await cdp.evaluate(setInput('input[type="search"]', 'alpha'))
  await sleep(1200)
  const searchTitles = await cdp.evaluate(cardTitles)
  check('搜索按关键词过滤', searchTitles.length === 1 && /alpha/i.test(searchTitles[0]), JSON.stringify(searchTitles))

  await cdp.evaluate(setInput('input[type="search"]', 'zzz-not-exist'))
  await sleep(1200)
  check('搜索无结果显示空状态', await cdp.evaluate(`document.body.textContent.includes('没有找到')`))

  await cdp.evaluate(setInput('input[type="search"]', ''))
  await sleep(1200)
  const restored = await cdp.evaluate(cardTitles)
  check('清空搜索后恢复列表', restored.length === data.unreadCount, 'count=' + restored.length)

  // ---------- 排序 ----------
  await cdp.evaluate(`(() => { const s = document.querySelector('select[title="排序方式"]'); s.value = 'asc'; s.dispatchEvent(new Event('change', { bubbles: true })); return true })()`)
  await sleep(900)
  const ascTitles = await cdp.evaluate(cardTitles)
  check('排序：最早在前', /Ancient/i.test(ascTitles[0]), JSON.stringify(ascTitles.slice(0, 2)))
  await cdp.evaluate(`(() => { const s = document.querySelector('select[title="排序方式"]'); s.value = 'desc'; s.dispatchEvent(new Event('change', { bubbles: true })); return true })()`)
  await sleep(900)

  // ---------- 时间范围 ----------
  await cdp.evaluate(`(() => { const s = document.querySelector('select[title="时间范围"]'); s.value = 'today'; s.dispatchEvent(new Event('change', { bubbles: true })); return true })()`)
  await sleep(900)
  const todayCount = (await cdp.evaluate(cardTitles)).length
  check('时间范围筛选生效', todayCount > 0 && todayCount < data.unreadCount, `today=${todayCount} all=${data.unreadCount}`)
  await cdp.evaluate(`(() => { const s = document.querySelector('select[title="时间范围"]'); s.value = 'all'; s.dispatchEvent(new Event('change', { bubbles: true })); return true })()`)
  await sleep(900)

  // ---------- 收藏 ----------
  const starredBefore = await cdp.evaluate(`document.querySelector('a[data-article-index] button[title^="收藏"]') ? true : false`)
  check('卡片上有收藏按钮', starredBefore)
  await cdp.evaluate(`document.querySelector('a[data-article-index] button[title^="收藏"]').click(), true`)
  await sleep(900)
  check('收藏后按钮变为已收藏', await cdp.evaluate(`!!document.querySelector('a[data-article-index] button[title^="取消收藏"]')`))
  await cdp.evaluate(clickByText('收藏'))
  await sleep(900)
  check('收藏筛选只显示 1 篇', (await cdp.evaluate(cardTitles)).length === 1, 'count=' + (await cdp.evaluate(cardTitles)).length)
  await cdp.evaluate(clickByText('收藏'))
  await sleep(900)

  // ---------- 视图切换 ----------
  await cdp.evaluate(clickByTitle('紧凑视图'))
  await sleep(800)
  const compactOk = await cdp.evaluate(`document.querySelectorAll('a[data-article-index]').length > 0 && !document.querySelector('a[data-article-index] p')`)
  check('紧凑视图生效', compactOk)
  await cdp.evaluate(clickByTitle('标题视图'))
  await sleep(800)
  check('标题视图生效', await cdp.evaluate(`!document.querySelector('a[data-article-index] p') && !document.querySelector('a[data-article-index] h3')`))
  await cdp.evaluate(clickByTitle('卡片视图'))
  await sleep(800)
  check('卡片视图恢复摘要', await cdp.evaluate(`!!document.querySelector('a[data-article-index] p')`))

  // ---------- 分组视图 ----------
  await cdp.evaluate(clickByText('分组'))
  await sleep(1000)
  const groupHeaders = await cdp.evaluate(`Array.from(document.querySelectorAll('section > div.sticky h3')).map(h => h.textContent.trim())`)
  check('分组视图按订阅源分节', groupHeaders.length === 2, JSON.stringify(groupHeaders))
  await cdp.evaluate(clickByText('分组'))
  await sleep(800)

  // ---------- 暗色模式 ----------
  const darkBefore = await cdp.evaluate(`document.documentElement.classList.contains('dark')`)
  let darkChanged = false
  for (let i = 0; i < 3 && !darkChanged; i++) {
    await cdp.evaluate(clickByTitle('主题'))
    await sleep(400)
    darkChanged = (await cdp.evaluate(`document.documentElement.classList.contains('dark')`)) !== darkBefore
  }
  check('主题切换改变了 html class', darkChanged, `${darkBefore} -> 未变化`)
  check('主题写入 localStorage', await cdp.evaluate(`['light','dark','system'].includes(localStorage.getItem('rss_theme'))`))
  check('切换后卡片仍有暗色类', await cdp.evaluate(`!!document.querySelector('a[data-article-index]')?.className.includes('dark:bg-gray-800')`))

  // ---------- 快捷键 ----------
  await cdp.evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true })), true`)
  await sleep(300)
  check('快捷键 j 移动选中项', await cdp.evaluate(`document.querySelector('[data-article-index="1"]').className.includes('article-selected')`), 'index1 未选中')
  await cdp.evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'G', bubbles: true })), true`)
  await sleep(300)
  const lastIndex = data.unreadCount - 1
  check('快捷键 G 跳到末尾', await cdp.evaluate(`document.querySelector('[data-article-index="${lastIndex}"]').className.includes('article-selected')`))
  await cdp.evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', bubbles: true })), true`)
  await sleep(300)
  check('快捷键 g 跳到开头', await cdp.evaluate(`document.querySelector('[data-article-index="0"]').className.includes('article-selected')`))
  const starBefore = await cdp.evaluate(`!!document.querySelector('[data-article-index="0"] button[title^="取消收藏"]')`)
  await cdp.evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', bubbles: true })), true`)
  await sleep(800)
  const starAfter = await cdp.evaluate(`!!document.querySelector('[data-article-index="0"] button[title^="取消收藏"]')`)
  check('快捷键 s 切换收藏状态', starBefore !== starAfter, `${starBefore} -> ${starAfter}`)

  // ---------- 抓取状态面板 ----------
  await cdp.evaluate(clickByTitle('抓取状态'))
  await cdp.waitFor(`document.body.textContent.includes('抓取状态与诊断')`, '状态面板')
  check('状态面板打开', true)
  check('状态面板显示概览与保留策略', await cdp.evaluate(`document.body.textContent.includes('自动保留策略') && document.body.textContent.includes('Legacy') === false`))
  check('状态面板列出订阅明细', await cdp.evaluate(`document.body.textContent.includes('正常')`))
  await cdp.evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })), true`)
  await sleep(400)
  check('Escape 关闭状态面板', await cdp.evaluate(`!document.body.textContent.includes('抓取状态与诊断')`))

  // ---------- 批量多选 ----------
  await cdp.evaluate(clickByTitle('批量管理订阅'))
  await sleep(400)
  check('进入多选模式显示操作栏', await cdp.evaluate(`document.body.textContent.includes('已选')`))
  await cdp.evaluate(`(() => { const el = document.querySelector('aside input[type=checkbox]'); if (!el) return false; el.click(); return true })()`)
  await sleep(400)
  check('勾选后计数变化', await cdp.evaluate(`document.body.textContent.includes('已选 1 个订阅')`))
  await cdp.evaluate(clickByText('退出多选'))
  await sleep(400)
  check('退出多选隐藏操作栏', await cdp.evaluate(`!document.body.textContent.includes('已选 1 个订阅')`))

  // ---------- 刷新按钮 ----------
  await cdp.evaluate(clickByTitle('立即更新全部订阅'))
  await cdp.waitFor(`!!document.querySelector('.animate-spin') || document.body.textContent.includes('更新完成') || document.body.textContent.includes('新增')`, '刷新反馈', 60000)
  await sleep(2000)
  check('手动刷新有反馈', await cdp.evaluate(`document.body.textContent.length > 0`))

  // ---------- 控制台错误 ----------
  const realErrors = cdp.errors.filter(e => !e.includes('unpkg.com') && !e.includes('favicon'))
  check('没有 JS 运行时错误', realErrors.length === 0, realErrors.slice(0, 5).join(' | '))

  ws.close()
  console.log('')
  console.log(`RESULT: pass=${pass} fail=${fail}`)
  if (failures.length) console.log('FAILURES:\n' + failures.join('\n'))
  process.exit(fail > 0 ? 1 : 0)
}

main().catch(err => {
  console.error('测试异常终止: ' + err.message)
  console.log(`RESULT: pass=${pass} fail=${fail + 1}`)
  process.exit(1)
})
