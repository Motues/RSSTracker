// E2E 测试用的极简 RSS 服务：提供订阅源、带 feed 声明的首页、无声明的首页等
const http = require('http')

const PORT = 18081

const item = (title, guid, date, summary) =>
  `<item><title>${title}</title><link>http://localhost:${PORT}/post/${guid}</link>` +
  `<guid>${guid}</guid><pubDate>${date}</pubDate>` +
  `<description>${summary}</description></item>`

const rss = (title, items) => `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>${title}</title>
    <link>http://localhost:${PORT}/</link>
    <description>E2E 测试订阅源</description>
    ${items.join('\n    ')}
  </channel>
</rss>`

const now = new Date()
const yesterday = new Date(now.getTime() - 26 * 3600 * 1000)
const oldDate = new Date('2020-01-01T00:00:00Z')

const mainFeed = rss('E2E Main Feed', [
  item('Latest article alpha', 'post-1', now.toUTCString(), 'summary with zebra token'),
  item('Yesterday article beta', 'post-2', yesterday.toUTCString(), 'summary with quokka token'),
  item('Ancient article gamma', 'post-old', oldDate.toUTCString(), 'summary with walrus token'),
])

const blogFeed = rss('E2E Blog Feed', [item('Blog post delta', 'blog-1', now.toUTCString(), 'blog summary token')])

const homeWithLink = `<!DOCTYPE html><html><head><title>测试首页</title>
<link rel="alternate" type="application/rss+xml" title="RSS" href="/feed.xml">
</head><body><h1>测试站点首页</h1><a href="/rss.xml">RSS</a></body></html>`

const plainHtml = `<!DOCTYPE html><html><head><title>没有 feed 的页面</title></head><body>纯 HTML，没有订阅链接</body></html>`

const routes = {
  '/': { type: 'text/html; charset=utf-8', body: homeWithLink },
  '/feed.xml': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
  '/rss.xml': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
  '/blog': { type: 'text/html; charset=utf-8', body: plainHtml },
  '/blog/feed.xml': { type: 'application/rss+xml; charset=utf-8', body: blogFeed },
  '/nothing': { type: 'text/html; charset=utf-8', body: plainHtml },
  '/atom.xml': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
  '/index.xml': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
  '/rss': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
  '/feed': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
  '/feeds/posts/default': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
  '/?feed=rss2': { type: 'application/rss+xml; charset=utf-8', body: mainFeed },
}

http
  .createServer((req, res) => {
    const url = new URL(req.url, `http://localhost:${PORT}`)
    const route = routes[url.pathname + url.search] || routes[url.pathname]
    if (!route) {
      res.writeHead(404, { 'Content-Type': 'text/plain' })
      res.end('not found')
      return
    }
    res.writeHead(200, { 'Content-Type': route.type })
    res.end(route.body)
  })
  .listen(PORT, '127.0.0.1', () => console.log(`feed server on http://127.0.0.1:${PORT}`))
