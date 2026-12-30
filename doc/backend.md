# 后端架构说明

## 技术栈

| 用途 | 依赖 |
|---|---|
| HTTP 框架 | [Gin](https://github.com/gin-gonic/gin) |
| ORM | [GORM](https://gorm.io/) |
| SQLite 驱动 | [glebarez/sqlite](https://github.com/glebarez/sqlite)（纯 Go，无需 CGO） |
| RSS 解析 | [gofeed](https://github.com/mmcdole/gofeed) |
| 认证 | [golang-jwt/jwt v5](https://github.com/golang-jwt/jwt) |
| 密码哈希 | [golang.org/x/crypto/bcrypt](https://pkg.go.dev/golang.org/x/crypto/bcrypt) |
| 定时任务 | [robfig/cron/v3](https://github.com/robfig/cron) |

## 目录结构说明

```bash
backend/
├── api/
│   ├── handler/        # 业务逻辑：handlers(登录/通用) account articles feeds folders opml settings health overview
│   └── middleware/     # auth(JWT + 会话版本) cors ratelimit(登录限流) accesslog(访问日志)
├── internal/
│   ├── apperr/         # 带本地化 key 的 error 类型（message_key / message_params）
│   ├── account/        # 管理员账号（默认凭据、bcrypt 哈希、落库与修改）
│   ├── database/       # 模型定义、连接初始化、结构迁移
│   ├── service/        # rss(抓取/重试/并发/单飞) discover(自动发现) cleanup(历史清理) netguard(SSRF 防护)
│   ├── settings/       # 运行时设置（保留策略/并发/抓取间隔）+ 服务器信息检测
│   └── timer/          # 定时任务注册（定时抓取 + 定时清理，抓取间隔可运行时重排）
├── utils/              # JWT、分级日志与轮转
├── config/             # 环境变量配置（作为设置的默认值）
├── main.go             # 入口：初始化 → 路由注册 → 静态文件托管 → 优雅退出
└── go.mod
```

## 关键实现

### API 提示与错误 key

- 需要前端展示的成功/失败提示都附带稳定的 `message_key` 与可选 `message_params`；`message` 保留为兼容旧客户端的可读兜底
- `api/handler/messages.go` 提供 `withMessage` / `fail` / `failErr` 统一输出格式；`internal/apperr` 让校验错误和自动发现错误携带 key，无需前端解析中文
- 设置接口的并发建议依据返回结构化 `recommend_reason_items`（`settings.reason.*` + 参数），保留中文 `recommend_reason` 兼容
- 抓取失败写入 `feeds.last_error` 的仍是原始错误文本，不做本地化

### 数据库连接与迁移

- 使用 DSN PRAGMA：`busy_timeout(10000)`、`journal_mode(WAL)`、`synchronous(NORMAL)`，并在连接池上限制最大连接数，
  避免并发抓取时出现 `database is locked`
- 启动时先执行结构迁移，再启动定时任务：

  1. 检测 `articles` 表是否存在历史遗留的**单列 `guid` 唯一索引**（旧版本缺陷：不同订阅源的相同 GUID 会互相挤掉）
  2. 若存在：先用 `VACUUM INTO` 生成 `rss.db.bak-<时间戳>` 备份（失败则退化为文件拷贝），
     再把 `articles` 重命名为 `articles_legacy_guid` → `AutoMigrate` 建新表（`(feed_id, guid)` 复合唯一索引）
     → 按列交集 `INSERT OR IGNORE ... ORDER BY id` 复制数据 → 删除旧表
  3. `AutoMigrate(&Folder{}, &Feed{}, &Article{}, &ArticleTombstone{}, &Setting{})`
  4. **时间统一为 UTC**：检测 `articles.pub_date`、`article_tombstones.removed_at`、`feeds.last_fetch / last_fetch_attempt / next_fetch_at`
     是否存在非 `+00:00` 偏移的时间文本；存在时先备份数据库，再逐行转换为 UTC 文本。
     这样排序、游标、时间范围筛选与清理都可以使用同一套 UTC 文本比较，不再混用 `julianday()`
  5. 手写迁移创建高频查询复合索引：`articles(pub_date, id)`、`articles(is_read, pub_date, id)`、
     `articles(feed_id, is_read, pub_date, id)`、`articles(is_starred, pub_date, id)`、`feeds(folder_id, sort_order)`

> 新增/修改唯一索引都必须手写迁移（SQLite 不能直接改索引），并在动数据前备份。

### 运行时设置（internal/settings）

环境变量只是**默认值**，真正生效的值存在 `settings` 表（`name` / `value` 键值对）里，可在界面「设置」里修改：

| 键 | 说明 | 范围 |
|---|---|---|
| `retention_days` | 历史文章保留天数，`0` 表示不自动清理 | 0 - 3650 |
| `retention_scope` | `read` 只删已读；`all` 超期的都删（收藏始终保留） | read / all |
| `fetch_concurrency` | 抓取并发数，改动会同步调整 HTTP 连接池 | 1 - 32 |
| `fetch_interval` | 抓取间隔，改动后立即重排 cron 任务，无需重启 | 任意合法 cron / `@every`，最小 1 分钟 |

- `Store` 在内存里缓存当前值（`RWMutex`），读取无锁竞争；写入时**先严格校验再归一化**，越界直接报错
- `GET /api/settings` 还会返回 CPU 核心数与内存（Linux 读 `/proc/meminfo`，Windows 调 `GlobalMemoryStatusEx`）、
  订阅源/文章数量，并按「CPU 核心数 × 4（夹在 4-32）→ 受可用内存（每并发约 128MB）与订阅源数量约束」给出建议并发数

### 管理员账号（internal/account）

- 默认用户名/密码为 `admin` / `password`；环境变量 `RSS_USER` / `RSS_PASS` 可覆盖初始值，但只在数据库还没有保存账号时生效
- 在设置面板修改后，`account_username` 与 `account_password_hash` 写入 `settings` 表并优先于环境变量；密码不保存明文
- 密码先做 SHA-256 再做 bcrypt（随机盐），因此不受 bcrypt 72 字节输入上限影响；启动时从数据库加载并校验
- 修改凭据必须提供当前密码，可只改用户名或只改密码；新密码要求 8-128 位，用户名 1-64 字符
- `GET /api/account` 返回当前用户名和 `using_default_credentials`；`PUT /api/account` 修改凭据时递增会话版本号
  （`account_token_version`），旧 Token 立即失效，并在响应里返回带新版本号的 Token 给当前会话继续使用
- `POST /api/account/logout-all` 同样递增会话版本号，使所有设备上的 Token 失效

### 认证与限流

- `POST /api/login` 通过 `internal/account` 校验密码哈希（数据库保存值优先，回退 `RSS_USER` / `RSS_PASS` / 默认 `admin`+`password`），
  成功后签发有效期 1 小时的 JWT（HS256，携带 `username` / `ver` / `iat` / `exp`），并返回 `using_default_credentials` 供前端在默认凭据登录时提醒修改
- `middleware.AuthMiddleware` 校验 `Authorization: Bearer <token>`：`jwt.WithValidMethods([]string{"HS256"})`、
  必须带有效期（`WithExpirationRequired`），且 Token 里的 `ver` 必须等于当前账号的 `token_version`
- 启动时若 `JWT_SECRET` 仍为 `default-secret-key` 或仍在使用默认账号密码，会输出明确的安全告警日志
- `middleware.LoginLimiter` 按 IP 记录连续失败次数，达到上限后锁定一段时间；成功登录会清零记录，
  并对已过期记录做定期清理。仅当反向代理位于本机时才信任 `X-Forwarded-For`

### RSS 抓取（service/rss.go）

- **条件请求**：保存服务端返回的 `ETag` / `Last-Modified`（`feeds.etag` / `feeds.last_modified`），
  后续请求携带 `If-None-Match` / `If-Modified-Since`；服务端返回 `304` 时只更新 `last_fetch` 与验证信息，跳过下载解析与写库
- **最终地址**：跟随重定向后的地址记录到 `feeds.final_url` 供诊断面板展示（不改变用户配置的 `url`）
- **协议白名单**：文章链接只接受 `http/https`，其余入库时置空；前端也会再次校验，非法链接不渲染可点击卡片
- **时间语义**：`pub_date` 统一转 UTC 后入库，历史数据由启动迁移归一化
- **响应大小限制**：读取响应时多读 1 字节判断是否超过 8MB 上限，超限返回明确错误而不是静默截断
- **抓取状态**：内存态 `fetching` + 持久化 `last_fetch_attempt`、失败退避的 `next_fetch_at`，供状态面板展示
- **互斥与超时收尾**：`FetchAll` 持有全局互斥锁，已有一轮抓取时返回 `AlreadyRunning`（接口返回 409 `api.fetch.alreadyRunning`）；
  同一订阅的并发抓取按 feed singleflight 合并；结果只通过通道由主 goroutine 汇总，超时也等待 worker 收尾，避免返回后继续写共享状态
- **失败退避**：连续失败按 15 分钟起指数退避（上限 24 小时），并尊重 `Retry-After`；定时抓取跳过未到 `next_fetch_at` 的源，手动刷新可强制忽略退避
- **语法容错**：`parseFeedXML`（`service/feedparse.go`）先按 gofeed 原样解析，失败时尝试修复常见 XML 语法问题
  （BOM/前导垃圾、非法字符与非法 UTF-8、裸 `&` 与 HTML 命名实体、未闭合/错配标签、未加引号属性、未闭合 CDATA 等）后重试；
  修复成功会记录日志，仍失败才按解析失败处理。抓取与自动发现共用这套解析逻辑
- **失败重试**：请求错误 / `5xx` / `429` 会在同一轮抓取内重试，最多 3 次并做指数退避；解析失败不重试
- **失败计数**：只有整轮抓取结束后才记一次失败（`fail_count`、`last_error`），连续 5 次失败标记 `is_failed`
  并触发替代链接扫描；抓取成功会清零失败状态
- **并发**：`FetchAll` 用带缓冲信号量控制并发度（设置里的 `fetch_concurrency`，1-32），支持 `context` 超时；
  按并发数调整连接池容量（`MaxIdleConns = 并发数 × 2`，至少 20）
- **批量入库**：先分块查出本批 `guid` 已存在的文章，再用 `CreateInBatches` 批量写入；
  文章插入、订阅元数据与 `unread_count` 更新放在同一事务中。GUID 缺失时用 `title + link + published` 的 MD5 兜底；
   **首次同步**（`feeds.has_synced = false`）的文章直接标记为已读，避免一次性刷出大量未读。
  用 `has_synced` 而不是「文章数为 0」判断，避免文章被清理干净后又被当成首次同步
- **不复活老文章**：抓取时先查 `article_tombstones`，命中 `(feed_id, guid)` 的条目直接跳过；
  发布时间早于保留期（`retention_days`）的条目同样跳过，从源头杜绝「删掉的老文章又回来且变成未读」

### 订阅自动发现（service/discover.go）

按以下顺序尝试，命中即返回：

1. 目标地址本身就是合法 feed（校验响应体确实包含 `rss` / `feed` / `rdf:RDF` 标签，或符合 JSON Feed 结构，且能被容错解析器解析）
2. 抓取目标页面，解析 `<link rel="alternate" type="application/rss+xml|atom+xml|feed+json">`
3. 同目录下的常见文件名（`/blog` → `/blog/feed.xml`），再回退到站点根目录的常见路径
4. 页面内形如 `rss` / `atom` / `feed` 的链接

准备阶段单次请求 12 秒超时、最多读取 4MB；整个探测过程有 60 秒总超时。

### SSRF 防护（service/netguard.go）

- `ALLOW_PRIVATE_NETWORKS` 默认 `true`（兼容局域网/本机订阅）；设为 `false` 时启用防护：
  URL 校验、HTTP 拨号阶段 DNS 解析后的 IP 校验以及重定向目标校验都会拒绝私有/回环/链路本地/多播/未指定等地址
- 拨号阶段按解析结果逐个校验并直接连接 IP，防止 DNS 重绑定绕过；重定向限制最多 10 次且仅允许 `http/https`
- 拒绝时错误 key 为 `api.errors.privateNetworkBlocked`

### 历史文章清理（service/cleanup.go）

删除条件为 `is_starred = false AND pub_date < now - N 天`，`retention_scope = read` 时额外要求 `is_read = true`
（未读与收藏永不删除）；`retention_scope = all` 时超期的都删，但收藏仍然保留。

- 分批处理（每批 500 行）：先 `SELECT`，再把 `(feed_id, guid)` 写入 `article_tombstones`（`ON CONFLICT DO NOTHING`），
  最后按 id 删除；`scope = all` 时同步扣减 `feeds.unread_count`
- 墓碑会按当前保留期回收（`removed_at < now - N 天`）：此时这些文章早已早于保留期，抓取阶段本来就会跳过
- **不再自动 VACUUM**：WAL 模式下会长时间阻塞写入；仅当手动清理传 `vacuum=true` 且实际删除文章时执行一次 `VACUUM`
- 删除订阅时会一并清掉它名下的墓碑，避免重建同名订阅被旧记录挡住
- 由定时任务按 `CLEANUP_INTERVAL_MINUTES` 执行，也可通过 `POST /api/maintenance/cleanup` 手动触发
- 定时清理任务与启动任务会调用 `RecalibrateUnreadCounts` 批量校准 `feeds.unread_count`；
  写操作（标记已读/未读、批量操作、抓取、清理）在事务中维护计数，`GET /api/feeds/status` 不再产生写操作

### 定时任务（timer/cron.go）

| 任务 | 间隔 | 说明 |
|---|---|---|
| 抓取 | 设置里的 `fetch_interval`（默认 `8h`） | 读取全部订阅后交给 `FetchAll` 并发抓取；`Scheduler.UpdateFetchInterval` 支持运行时重排 |
| 清理 | `CLEANUP_INTERVAL_MINUTES`（默认 12 小时）+ 启动 30 秒后一次 | 先校准未读数，再按设置清理；`retention_days = 0` 跳过清理（无需重启） |

### 日志、健康检查与优雅退出

- **日志**：`utils/logger.go` 始终输出 stdout；`LOG_FILE` 非空时同时写入该文件并按大小轮转（`LOG_MAX_SIZE_MB` / `LOG_MAX_BACKUPS` / `LOG_MAX_AGE_DAYS`），
  目录不可写时降级为仅 stdout 而不是致命退出；`LOG_LEVEL` 支持 `debug` / `info` / `warn` / `error`；
  访问日志（`[ACCESS]`）与业务日志（`[INFO]` / `[WARN]` / `[ERROR]`）分开打标
- **健康检查**：`GET /api/health` 无需鉴权，检查 SQLite `Ping` 并返回 `status` / `database` / `version` / `commit` / `uptime_seconds`，
  失败返回 503；Docker `HEALTHCHECK` 使用该接口
- **构建版本**：通过 `-ldflags "-X main.version=... -X main.commit=..."` 注入，设置接口与健康检查都会返回
- **优雅退出与监听地址**：使用 `http.Server`，捕获 `SIGINT` / `SIGTERM` 后 15 秒超时 `Shutdown`，停止 cron 并关闭数据库；
  `LISTEN_ADDR` 优先，其次 `PORT`（默认 14080）

## 运行流程图

```mermaid
graph TD
    A[用户请求/定时触发] --> B{请求类型}

    B -->|登录请求| L[限流检查]
    L -->|已锁定| L0[返回 429]
    L -->|未锁定| L1{用户名密码}
    L1 -->|失败| L2[记录失败次数并返回 400]
    L1 -->|成功| L3[清零失败记录, 签发 JWT]

    B -->|API 操作| M[JWT 中间件校验]
    M -->|有效| C{具体功能}
    M -->|无效/过期| M1[返回 401]

    C -->|添加订阅| F1[自动发现真实 feed 地址]
    F1 -->|找到| F2[写入 feeds 表]
    F2 --> F3[同步执行首次抓取]
    F1 -->|未找到| F0[返回 400, 不保存]

    C -->|获取文章| A1[按订阅/分组/已读/收藏/关键词/时间范围过滤]
    A1 --> A2[分页返回并附带订阅源标题]

    C -->|标记已读| R1[更新 article.is_read]
    R1 --> R2[unread_count 减 1]

    C -->|批量操作| B1[删除/已读/刷新/移动分组]

    C -->|拖拽排序| O1[批量写入 folder_id 与 sort_order]

    C -->|修改设置| S1[校验并写入 settings 表]
    S1 --> S2[并发数调整连接池 / 间隔重排 cron]

    B -->|Cron Job| T1[读取 feeds 表]
    T1 --> T2[并发抓取, 单源失败重试退避]
    T2 --> T0{在墓碑里或早于保留期?}
    T0 -->|是| T5[跳过]
    T0 -->|否| T3{文章是否存在?}
    T3 -->|否| T4[插入新文章并增加未读计数]
    T3 -->|是| T5
    T2 --> T6[记录耗时/错误, 连续失败则探测替代链接]
```
