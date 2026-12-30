# RSSTracker — Agent 指南

## 项目概述

RSSTracker 是一个**单人自用**的自托管 RSS 订阅跟踪器：Go + Gin 后端提供 API 并托管前端静态文件，
Vue 3 SPA 提供界面。支持订阅分组、文章搜索/筛选/收藏、暗色模式、批量操作、抓取状态诊断与历史文章自动清理。

**不做站内阅读**：文章卡片直接跳转原文（并且不带 Referer）。

### 技术栈

| 层 | 技术 |
| --- | --- |
| 后端 | Go 1.26 + Gin |
| 前端 | Vue 3 + Vue Router（Hash 路由）+ Tailwind CSS（`darkMode: 'class'`）+ Vite |
| 数据库 | SQLite（GORM + `glebarez/sqlite` 纯 Go 驱动，WAL 模式） |
| 认证 | JWT（HS256，1 小时，带会话版本 `ver`）+ 登录失败 IP 限流 + 后台可改账号密码（bcrypt 哈希，默认 admin/password） |
| RSS 解析 | gofeed |
| 定时任务 | robfig/cron/v3 |
| 部署 | 前后端同域：后端托管 `backend/dist` 构建产物 |

## 项目结构

```
RSSTracker/
├── backend/
│   ├── api/
│   │   ├── handler/        # handlers(登录/通用/账号) articles feeds folders opml settings
│   │   └── middleware/     # auth(JWT + 会话版本) cors ratelimit(登录限流) accesslog(访问日志)
│   ├── config/             # 环境变量配置（作为运行时设置的默认值）
│   ├── internal/
│   │   ├── database/       # models.go(模型) db.go(连接 + 结构迁移)
│   │   ├── account/        # 管理员账号：默认凭据、bcrypt 哈希、落库与修改
│   │   ├── service/        # rss(抓取/重试/并发/单飞) discover(自动发现) cleanup(清理) netguard(SSRF)
│   │   ├── settings/       # 运行时设置(保留策略/并发/间隔) + 服务器信息检测
│   │   └── timer/          # cron.go 定时抓取 + 定时清理（抓取间隔可运行时重排）
│   ├── utils/              # JWT、日志
│   ├── dist/               # 前端构建产物（gitignore，由 Vite 生成）
│   └── main.go             # 入口 + 路由注册
├── frontend/
│   ├── src/
│   │   ├── components/     # 展示组件（Sidebar/AppHeader/ArticleList/ArticleCard/BaseDropdown/弹窗/StatusPanel/AppToast…）
│   │   ├── i18n/           # 自研轻量 i18n：index.js + locales/{zh-CN,en-US}.js
│   │   ├── composables/    # useToast useTheme useUiState useKeyboard
│   │   ├── utils/format.js # 格式化 + 无 Referer 跳转
│   │   ├── views/          # Login.vue / Dashboard.vue（状态编排层）
│   │   ├── api/index.js    # Axios 实例与各接口封装
│   │   └── router/index.js
│   ├── public/favicon.svg
│   └── index.html          # 含 no-referrer meta 与主题防闪白脚本
├── doc/                    # api.md(接口全量) design.md backend.md
├── scripts/e2e/            # 端到端回归脚本（见该目录 README）
└── README.md
```

## 核心功能

- **订阅**：添加（粘贴网站首页会自动发现真实 feed 地址）、编辑链接/自定义标题、删除、分组（文件夹）与拖拽排序、批量操作、OPML 导入导出（保留层级）
- **文章**：分页列表、按订阅源/分组/已读/收藏/关键词/时间范围筛选、排序、收藏、已读切换、三种视图（卡片/紧凑/标题）、按订阅源分组展示
- **界面**：简体中文 / English 切换（登录页、设置、顶栏，偏好本地记忆）、暗色模式（亮/暗/跟随系统）、键盘快捷键、界面偏好与滚动位置本地记忆、Toast 与确认弹窗
- **维护**：并发抓取 + 失败重试退避 + 错误记录、失效订阅替代链接探测、抓取状态诊断面板、历史文章自动清理（删除后不会复活）
- **设置**：顶栏齿轮打开「设置」弹窗，可改管理员用户名/密码、保留天数/范围、抓取并发数（按 CPU 与内存给建议）、抓取间隔（改完立即重排定时任务）；默认账号密码登录时提醒修改

## 数据库设计

### `folders`（分组，扁平结构）

`id` / `name` / `sort_order`

### `feeds`

`id` / `url`(唯一) / `title` / `custom_title`(优先展示且不被抓取覆盖) / `description` /
`folder_id`(可空) / `sort_order` / `last_fetch` / `last_duration_ms` / `last_fetch_attempt` / `next_fetch_at` /
`unread_count` / `fail_count` / `is_failed` / `last_error` / `suggested_url` / `has_synced`(是否成功抓取过，用于判断首次同步) /
`final_url`(重定向最终地址) / `etag` / `last_modified`(条件请求缓存验证)

### `articles`

`id` / `feed_id` / `guid` / `title` / `link` / `pub_date` / `description` / `is_read` / `is_starred`

> **`(feed_id, guid)` 是复合唯一索引**，取代了旧版的全局 `guid` 唯一索引（旧版会让不同订阅源的相同 GUID 互相挤掉）。
> 启动时会自动检测旧索引并重建表，迁移前用 `VACUUM INTO` 生成 `rss.db.bak-<时间戳>` 备份。

### `article_tombstones`（删除记录）

`id` / `feed_id`+`guid`(复合唯一) / `removed_at`。清理掉的文章在这里留一条墓碑，
抓取时命中即跳过，解决"删掉的老文章下次更新又回来并变成未读"；超过当前保留期后回收。
删除订阅时会一并清掉它名下的墓碑。

### `settings`（运行时设置）

`name`(主键) / `value` 键值对：`retention_days` / `retention_scope`(read|all) /
`fetch_concurrency`(1-32) / `fetch_interval` / `account_username` / `account_password_hash` / `account_token_version`。
环境变量只是默认值，界面里改过的值落库并立即生效；账号未改过时回退 `RSS_USER` / `RSS_PASS` 或默认 `admin` / `password`。

## 开发指南

### 环境要求

Go 1.26+ / Node.js 18+ / pnpm（前端）

### 启动后端

```bash
cd backend
go run main.go        # 监听 :14080
```

### 前端开发

```bash
cd frontend
pnpm install
pnpm dev              # Vite 开发服务器，/api 代理到 :14080
pnpm build            # 产物输出到 ../backend/dist
```

> 若 `pnpm build` 因依赖状态检查报 `ERR_PNPM_ABORTED_REMOVE_MODULES_DIR_NO_TTY`，
> 可直接用 `node node_modules/vite/bin/vite.js build`。

### 配置（环境变量或 `backend/.env`）

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `RSS_USER` / `RSS_PASS` | `admin` / `password` | 管理员初始账号（设置页修改后落库优先，密码哈希保存） |
| `DB_PATH` | `./data/rss.db` | SQLite 路径 |
| `JWT_SECRET` | `default-secret-key` | JWT 签名密钥 |
| `STATIC_PATH` | `./dist` | 前端产物目录 |
| `FETCH_INTERVAL` | `8h` | 定时抓取间隔，支持 `8h` / `30m` / `@every 8h`（界面可改，环境变量只是默认值） |
| `FETCH_CONCURRENCY` | `4` | 并发抓取数（1-32，界面可改） |
| `ARTICLE_RETENTION_DAYS` | `30` | 历史文章保留天数，`0` 关闭自动清理（界面可改） |
| `CLEANUP_INTERVAL_MINUTES` | `720` | 清理任务间隔 |
| `LOGIN_MAX_ATTEMPTS` | `5` | 同 IP 连续登录失败上限，`0` 不限制 |
| `LOGIN_LOCK_MINUTES` | `15` | 触发上限后的锁定时长 |
| `LISTEN_ADDR` / `PORT` | `:14080` | 监听地址，`LISTEN_ADDR` 优先 |
| `ALLOW_PRIVATE_NETWORKS` | `true` | 是否允许私有/本地网络；`false` 启用 SSRF 防护 |
| `LOG_FILE` | 空 | 可选日志文件（按大小轮转）；为空仅 stdout |
| `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
| `LOG_MAX_SIZE_MB` / `LOG_MAX_BACKUPS` / `LOG_MAX_AGE_DAYS` | `10` / `5` / `30` | 日志轮转限制 |

### API

所有受保护接口需要 `Authorization: Bearer <token>`。完整字段与示例见 `doc/api.md`。

## 架构约定（改代码前先看）

- **状态集中在 `views/Dashboard.vue`**：子组件只接收 props、上抛事件，不引入额外状态管理库（不用 Pinia）
- **不要用 `alert()` / `confirm()`**：统一用 `composables/useToast.js`（`toast.success/error/warn/info`、`await toast.confirm({...})`）
- **外链必须不泄露 Referer**：用 `utils/format.js` 的 `openExternal()`，或 `<a target="_blank" rel="noreferrer noopener">`
- **界面文案必须走 i18n**：组件模板用 `$t(key)`、脚本用 `t(key, params)`，不要硬编码可见中英文；
  新文案同时补 `locales/zh-CN.js` 与 `locales/en-US.js`，并运行 `pnpm i18n:check`（校验 key/占位符/复数/未使用 key）
- **语言偏好**存 `localStorage.rss_locale`（默认中文），切换时同步 `<html lang>`；新增语言只需加字典并注册到 `i18n/index.js`
- **API 展示提示用稳定 key**：后端返回 `message_key` + `message_params`，`message` 仅保留兼容；设置页标签/建议依据由前端按结构化数据生成；
  抓取错误详情 `last_error` 保持原文，不做翻译
- **分组是扁平结构**：OPML 深层嵌套用 `父 / 子` 拼进分组名，不做树形层级
- **搜索**：SQLite `LIKE`（标题 + 摘要），特殊字符用 `escapeLike()` 转义；量级很大时再考虑 FTS5
- **改模型 = 改迁移**：新增字段走 `AutoMigrate`；**新增/修改唯一索引时必须手写迁移**（SQLite 不能直接改索引，
  参考 `internal/database/db.go` 中 `rebuildArticleTable` 的建新表→复制→替换写法），并在动数据前备份
- **抓取失败计数只在整轮结束后记一次**（不要在每次重试里累加），否则订阅会被过早标记为失效
- **手动刷新是同步等待**（最长 3 分钟），前端相应请求超时设为 `FETCH_TIMEOUT`；全量抓取有全局互斥，重复触发返回 409 `api.fetch.alreadyRunning`
- **`pub_date` 统一 UTC**：入库转 UTC，历史数据启动迁移并备份；排序、游标、时间范围与清理都用同一 UTC 表示
- **抓取互斥与退避**：同一 feed 的并发抓取 singleflight 合并；`FetchAll` 用结果通道汇总并等待 worker 收尾；失败源按 15m 起指数退避（上限 24h）并尊重 `Retry-After`
- **文章链接只允许 http/https**：后端入库时置空非法链接，前端 `openExternal` 再做白名单且非法链接不渲染可点击卡片
- **GET 接口不能有写副作用**：`GET /api/feeds/status` 只读；`unread_count` 由写操作事务维护并由定时任务 `RecalibrateUnreadCounts` 校准
- **清理不自动 VACUUM**：定时清理不回收空间，手动清理传 `vacuum=true` 且实际删除时才执行
- **SSRF 防护可配置**：默认允许私有网络；`ALLOW_PRIVATE_NETWORKS=false` 时在 URL 校验、DNS 拨号与重定向阶段拒绝私有地址
- **日志**：统一用 `utils.Infof/Warnf/Errorf/Debugf`（访问日志用 middleware.AccessLog）；始终输出 stdout，`LOG_FILE` 可选轮转
- **首次同步的文章默认标记为已读**（以 `feeds.has_synced` 判断，不要用「文章数为 0」，文章被清理干净会误判）；
  未读只统计后续新增
- **清理必须写墓碑**：`CleanupOldArticles` 删文章前先把 `(feed_id, guid)` 写进 `article_tombstones`，
  抓取时同时过滤墓碑与超出保留期的条目，否则老文章会被重新写回并变成未读
- **设置改动要立即生效**：改并发调 `service.ConfigureConcurrency`，改间隔调 `Scheduler.UpdateFetchInterval`；
  设置校验用 `settings.Validate`（严格报错），`settings.Normalize` 只用于读取环境变量/历史值

## 验证方式

改动后至少做：`go vet ./...` + `go build` + `go test ./...` + `pnpm i18n:check` + `pnpm test` + `vite build`（产物进 `backend/dist`）。

> 若 Go 构建在沙箱里因缓存不可写失败，设置 `GOCACHE=/tmp/go-build`；本机曾遇到并行编译崩溃，可加 `GOMAXPROCS=1 -p 1`。

端到端回归用 `scripts/e2e/`（临时库 + 本地假 RSS 服务 + 无头 Chrome，不碰真实数据）：

| 脚本 | 断言 |
| --- | --- |
| `api-test.ps1` | 132 项后端接口（含设置接口、墓碑防复活、保留范围） |
| `cdp-test.mjs` | 78 项界面交互（真实点击、0 JS 运行时错误，含订阅源搜索、自绘下拉菜单、设置输入框深色适配、设置面板、移动端侧边栏布局与中英文切换） |
| `pnpm test`（frontend） | vitest 单测：BaseDropdown/BaseModal/AppToast 行为、外链协议白名单、请求竞态、偏好与设置校验、乐观更新回滚 |
| `migration-test.ps1` | 10 项旧库迁移 |
| `screenshot.mjs` | 亮/暗/状态面板/设置/下拉菜单/移动端/移动端侧边栏/侧边栏搜索截图 |

> `api-test.ps1` 是 **ASCII only** 的（PowerShell 5.1 会按 ANSI 读文件）：
> 在里面写中文注释可能吃掉下一行代码，新增内容请用英文注释。

跑法、前置条件与坑（例如"限流会锁 IP，跑界面套件前要重启后端"）见 `scripts/e2e/README.md`。

## 注意事项

1. 首次运行自动创建数据库文件和目录
2. 升级老库时会自动迁移并生成 `rss.db.bak-*` 备份，确认无误后可删除
3. 前端产物必须放到 `STATIC_PATH`（默认 `backend/dist`），改了前端记得重新构建
4. 生产环境务必修改默认 `JWT_SECRET` 与密码
5. 文档要同步更新：接口改 `doc/api.md`，结构与设计改 `doc/design.md` / `doc/backend.md`，用户可见变化改 `README.md`
