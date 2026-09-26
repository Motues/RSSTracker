# 后端架构说明

## 技术栈

| 用途 | 依赖 |
|---|---|
| HTTP 框架 | [Gin](https://github.com/gin-gonic/gin) |
| ORM | [GORM](https://gorm.io/) |
| SQLite 驱动 | [glebarez/sqlite](https://github.com/glebarez/sqlite)（纯 Go，无需 CGO） |
| RSS 解析 | [gofeed](https://github.com/mmcdole/gofeed) |
| 认证 | [golang-jwt/jwt v5](https://github.com/golang-jwt/jwt) |
| 定时任务 | [robfig/cron/v3](https://github.com/robfig/cron) |

## 目录结构说明

```bash
backend/
├── api/
│   ├── handler/        # 业务逻辑：handlers(登录/通用) articles feeds folders opml
│   └── middleware/     # auth(JWT) cors ratelimit(登录限流)
├── internal/
│   ├── database/       # 模型定义、连接初始化、结构迁移
│   ├── service/        # rss(抓取/重试/并发) discover(自动发现) cleanup(历史清理)
│   └── timer/          # 定时任务注册（定时抓取 + 定时清理）
├── utils/              # JWT、日志
├── config/             # 环境变量配置
├── main.go             # 入口：初始化 → 路由注册 → 静态文件托管
└── go.mod
```

## 关键实现

### 数据库连接与迁移

- 使用 DSN PRAGMA：`busy_timeout(10000)`、`journal_mode(WAL)`、`synchronous(NORMAL)`，并在连接池上限制最大连接数，
  避免并发抓取时出现 `database is locked`
- 启动时先执行结构迁移，再启动定时任务：

  1. 检测 `articles` 表是否存在历史遗留的**单列 `guid` 唯一索引**（旧版本缺陷：不同订阅源的相同 GUID 会互相挤掉）
  2. 若存在：先用 `VACUUM INTO` 生成 `rss.db.bak-<时间戳>` 备份（失败则退化为文件拷贝），
     再把 `articles` 重命名为 `articles_legacy_guid` → `AutoMigrate` 建新表（`(feed_id, guid)` 复合唯一索引）
     → 按列交集 `INSERT OR IGNORE ... ORDER BY id` 复制数据 → 删除旧表
  3. `AutoMigrate(&Folder{}, &Feed{}, &Article{})`

### 认证与限流

- `POST /api/login` 校验 `RSS_USER` / `RSS_PASS`（来自环境变量或 `.env`），成功后签发有效期 1 小时的 JWT（HS256）
- `middleware.AuthMiddleware` 校验 `Authorization: Bearer <token>`
- `middleware.LoginLimiter` 按 IP 记录连续失败次数，达到上限后锁定一段时间；成功登录会清零记录，
  并对已过期记录做定期清理。仅当反向代理位于本机时才信任 `X-Forwarded-For`

### RSS 抓取（service/rss.go）

- **条件请求**：携带 `If-Modified-Since`，服务端返回 `304` 时跳过解析与写库
- **失败重试**：请求错误 / `5xx` / `429` 会在同一轮抓取内重试，最多 3 次并做指数退避；解析失败不重试
- **失败计数**：只有整轮抓取结束后才记一次失败（`fail_count`、`last_error`），连续 5 次失败标记 `is_failed`
  并触发替代链接扫描；抓取成功会清零失败状态
- **并发**：`FetchAll` 用带缓冲信号量控制并发度（`FETCH_CONCURRENCY`，1-10），支持 `context` 超时与提前退出
- **入库**：按 `(feed_id, guid)` 查重；GUID 缺失时用 `title + link + published` 的 MD5 兜底；
  首次同步的文章直接标记为已读，避免一次性刷出大量未读

### 订阅自动发现（service/discover.go）

按以下顺序尝试，命中即返回：

1. 目标地址本身就是合法 feed（校验响应体确实包含 `rss` / `feed` / `rdf:RDF` 且能被 gofeed 解析）
2. 抓取目标页面，解析 `<link rel="alternate" type="application/rss+xml|atom+xml|feed+json">`
3. 同目录下的常见文件名（`/blog` → `/blog/feed.xml`），再回退到站点根目录的常见路径
4. 页面内形如 `rss` / `atom` / `feed` 的链接

准备阶段单次请求 12 秒超时、最多读取 4MB；整个探测过程有 60 秒总超时。

### 历史文章清理（service/cleanup.go）

删除条件为 `is_read = true AND is_starred = false AND pub_date < now - N 天`，未读与收藏永不删除。
清理后尽力执行一次 `VACUUM` 回收磁盘空间。由定时任务按 `CLEANUP_INTERVAL_MINUTES` 执行，
也可通过 `POST /api/maintenance/cleanup` 手动触发。

### 定时任务（timer/cron.go）

| 任务 | 间隔 | 说明 |
|---|---|---|
| 抓取 | `FETCH_INTERVAL`（默认 `8h`） | 读取全部订阅后交给 `FetchAll` 并发抓取 |
| 清理 | `CLEANUP_INTERVAL_MINUTES`（默认 12 小时）+ 启动 30 秒后一次 | `ARTICLE_RETENTION_DAYS = 0` 时不注册 |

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

    B -->|Cron Job| T1[读取 feeds 表]
    T1 --> T2[并发抓取, 单源失败重试退避]
    T2 --> T3{文章是否存在?}
    T3 -->|否| T4[插入新文章并增加未读计数]
    T3 -->|是| T5[跳过]
    T2 --> T6[记录耗时/错误, 连续失败则探测替代链接]
```
