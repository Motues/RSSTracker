# API 文档

- 基础地址：`http://<host>:14080`
- 除 `POST /api/login` 与 `GET /api/health` 外，所有接口都需要请求头 `Authorization: Bearer <token>`
- 响应统一为 JSON：成功时 `code` 为 `200`，失败时为对应 HTTP 状态码（`400` / `401` / `404` / `409` / `429` / `500` / `503`）
  ```json
  { "code": 200, "message": "提示信息", "data": { } }
  ```
- 需要展示给用户的提示同时携带稳定的 `message_key` 与可选 `message_params`，前端据此按当前语言翻译；
  `message` 保留为旧客户端/日志使用的可读兜底，不参与本地化判断。例如：
  ```json
  { "code": 200, "message": "设置已保存", "message_key": "api.settings.saved", "data": { } }
  ```
- 时间字段为 RFC3339 字符串（例如 `2026-09-26T20:44:19.123+08:00`）；数据库内 `pub_date` 统一按 UTC 存储
- 未带 Token、Token 失效或会话版本已失效：`401 { "code": 401, "message": "Invalid token" }`

## 健康检查

### `GET /api/health`

无需鉴权。检查 SQLite 是否可 `Ping`，返回当前版本与运行时长：

```json
{
  "code": 200,
  "data": {
    "status": "ok",
    "database": "ok",
    "version": "1.2.3",
    "commit": "abc1234",
    "uptime_seconds": 3600
  }
}
```

数据库不可用时返回 `503`，`status` / `database` 为 `error`。Docker `HEALTHCHECK` 与反向代理探活应使用该接口。

## 认证

### `POST /api/login`

请求体：

```json
{ "username": "admin", "password": "password" }
```

成功：

```json
{ "code": 200, "message": "Login successfully", "token": "<jwt>", "using_default_credentials": true }
```

`using_default_credentials` 为 `true` 表示本次登录使用的仍是默认用户名和密码（`admin` / `password`），
前端应提醒用户尽快在设置中修改。

失败（`400`，连续失败时会提示剩余次数）：

```json
{ "code": 400, "message": "用户名或密码错误，还可尝试 3 次" }
```

同一 IP 连续失败达到 `LOGIN_MAX_ATTEMPTS`（默认 5）后锁定 `LOGIN_LOCK_MINUTES`（默认 15 分钟）：

```json
{ "code": 429, "message": "登录失败次数过多，请 15 分钟后再试" }
```

## 管理员账号

未通过环境变量或设置面板修改时，默认用户名和密码为 `admin` / `password`。
设置面板里修改后的用户名和密码哈希保存在 `settings` 表，下次登录优先于 `RSS_USER` / `RSS_PASS`。

### `GET /api/account`

读取当前管理员用户名与是否仍在使用默认凭据。

```json
{
  "code": 200,
  "data": { "username": "admin", "using_default_credentials": true }
}
```

### `PUT /api/account`

修改用户名和/或密码，请求体：

```json
{
  "current_password": "password",
  "username": "root",
  "new_password": "new-password-1"
}
```

| 字段 | 必填 | 说明 |
|---|---|---|
| `current_password` | 是 | 当前密码，用于验证身份 |
| `username` | 否 | 新用户名；省略表示不改用户名；去掉首尾空白后 1-64 个字符 |
| `new_password` | 否 | 新密码；省略或空字符串表示不改密码；8-128 位 |

- 只改用户名时省略 `new_password`；只改密码时省略 `username`。
- 若用户名和新密码都没有变化，返回 `400`。
- 当前密码不正确返回 `400`（不会触发登录限流，也不会让当前 Token 失效）：
  `{ "code": 400, "message": "当前密码不正确", "message_key": "api.errors.currentPasswordIncorrect" }`
- 修改成功后会使所有旧 Token 立即失效（会话版本递增）；响应会返回一个新 Token 供当前会话继续使用。

成功：

```json
{
  "code": 200,
  "message": "账号已更新",
  "message_key": "api.account.updated",
  "data": { "username": "root", "using_default_credentials": false, "token": "<new-jwt>" }
}
```

### `POST /api/account/logout-all`

递增会话版本号，使所有设备上已签发的 Token（包括当前请求使用的 Token）立即失效。

```json
{ "code": 200, "message": "已退出所有设备", "message_key": "api.account.loggedOutAll" }
```

## 订阅源

### `GET /api/feeds`

返回全部订阅，按「未分组优先 → 分组 → 组内排序」排列。

```json
{
  "code": 200,
  "data": [
    {
      "id": 1,
      "url": "https://example.com/feed.xml",
      "title": "Example Feed",
      "display_title": "我的示例源",
      "custom_title": "我的示例源",
      "description": "订阅源描述",
      "folder_id": 2,
      "sort_order": 1,
      "last_fetch": "2026-09-26T20:44:19+08:00",
      "last_fetch_attempt": "2026-09-26T20:44:18+08:00",
      "next_fetch_at": "0001-01-01T00:00:00Z",
      "last_duration_ms": 412,
      "fail_count": 0,
      "is_failed": false,
      "last_error": "",
      "unread_count": 5,
      "suggested_url": "",
      "final_url": "https://example.com/feed.xml"
    }
  ]
}
```

字段说明：

| 字段 | 说明 |
|---|---|
| `display_title` | 展示用标题：`custom_title` 非空时优先，否则用抓取到的 `title`，都为空时用 `url` |
| `folder_id` | 所属分组，`null` 表示未分组 |
| `sort_order` | 组内排序，越小越靠前 |
| `last_error` | 最近一次抓取失败的原因（成功后清空） |
| `last_duration_ms` | 最近一次抓取耗时（毫秒） |
| `suggested_url` | 连续失败后自动探测到的替代链接 |
| `last_fetch_attempt` | 最近一次开始抓取的时间（成功或失败），从未抓取时为 `0001-01-01T00:00:00Z` |
| `next_fetch_at` | 失败退避后的最早下次抓取时间；零值表示无限制 |
| `final_url` | 跟随重定向后的最终地址；与 `url` 不同时可用于诊断重定向 |

### `GET /api/overview`

一次返回侧边栏需要的订阅与分组数据，减少前端轮询请求数：

```json
{
  "code": 200,
  "data": {
    "feeds": [ /* 同 GET /api/feeds 的 data */ ],
    "folders": [ /* 同 GET /api/folders 的 data */ ]
  }
}
```

### `POST /api/feeds`

添加订阅。若传入的是网站首页（不是 feed 地址），会依次尝试：页面声明的 feed `<link>`、同目录常见路径、站点根常见路径；找到后按真实 feed 地址保存。

请求体：

```json
{ "url": "https://example.com" }
```

成功（`discovered=true` 表示发生了自动发现，此时会同步完成首次抓取）：

```json
{
  "code": 200,
  "message": "已自动识别订阅链接并添加",
  "data": {
    "id": 3,
    "url": "https://example.com/feed.xml",
    "original_url": "https://example.com",
    "discovered": true,
    "title": "Example Feed",
    "new_articles": 10,
    "skipped_old": 4
  }
}
```

失败（`400`）：

| 场景 | message |
|---|---|
| 地址非法 | `链接格式不正确` / `仅支持 http/https 链接` |
| 无法访问 | `无法访问该地址: ...` / `该地址返回 HTTP 404` |
| 没有订阅 | `未找到有效的 RSS 订阅链接，请确认地址是否正确` |
| 已存在 | `该订阅已存在` 或 `已自动找到订阅链接，但它已经在订阅列表里了：<url>` |

> 首次抓取到的历史文章会被标记为已读，因此新订阅的 `unread_count` 通常为 0。
> 发布时间早于保留期（`retention_days`）的条目会被跳过，计入 `skipped_old`。

### `PUT /api/feeds/:id`

修改订阅链接、自定义标题与 / 或所属分组，字段都可选。

```json
{ "url": "https://example.com/rss.xml", "custom_title": "我的博客", "folder_id": 2 }
```

- `custom_title` 传空字符串表示恢复使用订阅源自带标题
- `url` 变化时同样会做自动发现，清空缓存验证信息并触发一次重新抓取
- `folder_id`：省略表示不改分组；显式 `null`（或 `""` / `"none"`）移到未分组；传分组 ID 移到对应分组并重排 `sort_order`
- 成功返回 `data` 为更新后的订阅对象；冲突返回 `400`（`该链接已被其他订阅使用`）

### `DELETE /api/feeds/:id`

删除订阅及其全部文章，成功：`{ "code": 200, "message": "Feed deleted successfully" }`

### `POST /api/feeds/batch`

批量操作。

```json
{ "action": "delete", "ids": [1, 2, 3], "move_to": "2" }
```

| action | 说明 | 额外参数 |
|---|---|---|
| `delete` | 删除订阅及其文章 | - |
| `mark_read` | 把所选订阅的全部文章标记为已读 | - |
| `refresh` | 立即抓取所选订阅（同步等待，最长 90 秒；忽略失败退避，已有全量刷新进行中时返回 409 `api.fetch.alreadyRunning`） | - |
| `move` | 移动到分组 | `move_to`：分组 ID 字符串，`"none"` 或空串表示未分组 |

响应包含受影响数量，`refresh` 还会返回抓取汇总：

```json
{ "code": 200, "message": "刷新完成", "data": { "affected": 1, "summary": { "total": 1, "succeeded": 1, "failed": 0, "new_articles": 4, "skipped_old": 0, "skipped_backoff": 0, "timed_out": false } } }
```

### `POST /api/feeds/reorder`

保存侧边栏拖拽后的分组归属与顺序（`folder_id` 为 `null` 表示未分组）。

```json
{
  "items": [
    { "id": 1, "folder_id": null, "sort_order": 1 },
    { "id": 2, "folder_id": 3, "sort_order": 1 }
  ]
}
```

### `GET /api/feeds/status`

抓取状态与诊断面板的数据源。

```json
{
  "code": 200,
  "data": {
    "feeds": [
      {
        "id": 1,
        "display_title": "Example Feed",
        "url": "https://example.com/feed.xml",
        "final_url": "https://example.com/feed.xml",
        "folder_id": 2,
        "folder_name": "技术",
        "last_fetch": "2026-09-26T20:44:19+08:00",
        "last_fetch_attempt": "2026-09-26T20:44:18+08:00",
        "next_fetch_at": null,
        "fetching": false,
        "last_duration_ms": 412,
        "fail_count": 0,
        "is_failed": false,
        "last_error": "",
        "suggested_url": "",
        "unread_count": 5,
        "article_count": 120,
        "starred_count": 3
      }
    ],
    "summary": {
      "feeds": 12,
      "folders": 3,
      "articles": 2400,
      "unread": 37,
      "starred": 8,
      "failed_feeds": 1,
      "retention_days": 30,
      "retention_scope": "read",
      "fetch_interval": "@every 8h",
      "concurrency": 4
    }
  }
}
```

> 该接口为只读接口，不再修改 `feeds.unread_count`；计数由写操作事务维护，并由后台定时任务批量校准。
> `fetching` 为内存态（当前是否正在抓取），`next_fetch_at` 在失败退避时才有值。
> `final_url` 为重定向后的最终地址，`last_fetch_attempt` 为最近一次开始抓取的时间。

### `GET /api/feeds/export`

导出 OPML 2.0，按分组输出嵌套 `outline`；未分组的订阅放在顶层。响应为 `application/xml` 附件。

### `POST /api/feeds/import`

`multipart/form-data` 上传 OPML 文件，字段名为 `file`。

- 递归解析 `<outline>`，分组层级用 `父 / 子` 形式写入分组名
- 已存在的订阅会跳过
- 上传文件限制 2MB，超过返回 `400`，`message_key` 为 `api.errors.fileTooLarge`
- 每个订阅链接都会校验（仅允许合法 `http/https` 地址），非法链接跳过并计入 `invalid`
- 导入完成后在后台并发抓取新订阅

```json
{
  "code": 200,
  "message": "导入完成：新增 12 个，跳过 3 个（已存在），新建分组 2 个",
  "data": { "imported": 12, "skipped": 3, "invalid": 0, "new_folders": 2, "fetch_started": true, "background_sync": 12 }
}
```

### `GET /api/feeds/:id/suggest` · `POST /api/feeds/:id/apply-suggest`

获取 / 应用自动探测到的替代订阅链接。

```json
{ "code": 200, "data": { "suggested_url": "https://example.com/rss.xml" } }
```

## 分组

### `GET /api/folders`

```json
{
  "code": 200,
  "data": [ { "id": 2, "name": "技术", "sort_order": 1, "feed_count": 4, "unread_count": 12 } ]
}
```

### `POST /api/folders`

```json
{ "name": "技术" }
```

成功返回 `data: { "id": 2, "name": "技术", "sort_order": 1 }`；名称为空或重名返回 `400`。

### `PUT /api/folders/:id`

```json
{ "name": "技术博客", "sort_order": 1 }
```

### `DELETE /api/folders/:id`

- 默认：删除分组，其中的订阅移到「未分组」
- `?with_feeds=true`：连同分组内的订阅及文章一起删除

```json
{ "code": 200, "message": "分组已删除，其中的订阅已移到未分组", "data": { "feeds": 4 } }
```

### `POST /api/folders/reorder`

```json
{ "ids": [3, 1, 2] }
```

## 文章

### `GET /api/articles`

| 查询参数 | 说明 | 默认 |
|---|---|---|
| `feed_id` | 只看某个订阅源 | - |
| `folder_id` | 只看某个分组；`none` 表示只看未分组 | - |
| `read_status` | `unread` / `read` / `all` | `unread` |
| `starred` | `true` 只看收藏，`false` 只看未收藏 | - |
| `q` | 关键词，匹配标题或摘要（`%` `_` 已转义） | - |
| `range` | `all` / `today` / `3d` / `7d` / `30d`，按发布时间过滤 | `all` |
| `sort` | `desc`（最新在前）/ `asc` | `desc` |
| `group` | `feed` 时按 `feed_id` 排序，便于前端按源分节 | - |
| `page` | 页码，从 1 开始；仅在**不带** `cursor` 时用于 offset 分页 | `1` |
| `cursor` | 游标分页：上一页返回的 `next_cursor`，原样回传即可。带了 `cursor` 就忽略 `page` | - |
| `size` | 每页数量，上限 500 | `10` |
| `include_description` | 传 `1` / `true` 时返回完整 `description` | 不返回（`description` 置空） |

```json
{
  "code": 200,
  "data": {
    "total_articles": 37,
    "total_pages": 4,
    "current_page": 1,
    "page_size": 10,
    "next_cursor": "MjAyNi0xMC0wMSAxMDowMDowMCswMDowMHwyMw",
    "articles": [
      {
        "id": 101,
        "feed_id": 1,
        "feed_title": "Example Feed",
        "folder_id": 2,
        "folder_name": "技术",
        "guid": "post-1",
        "title": "Example Article",
        "link": "https://example.com/article.html",
        "pub_date": "2026-09-26T20:44:19+08:00",
        "summary": "服务端生成的纯文本摘要（跳过脚本/样式，压缩空白，最多 300 字）",
        "description": "",
        "is_read": false,
        "is_starred": false
      }
    ]
  }
}
```

> `total_pages` 为向上取整，`total_articles` 为 0 时返回 1，保证前端分页控件不会出现空白页。
>
> **分页用 `cursor`，不要用 `page` 翻页。** 结果集在 `read_status=unread` 下会随阅读变化：
> 读完第一页的 10 篇后，这 10 篇从集合里消失，`page=2` 的 offset 就会跳过原本的第 11~20 篇，
> 后台抓到新文章时又会造成重复。`cursor` 记录的是上一页最后一条的 `(pub_date, id)`，
> 翻页只取"排在它之后"的记录，因此边读边翻也不会漏条或重条。
> 排序键固定为 `pub_date` + `id`（`id` 兜底，保证同一时间发布的文章顺序稳定）。
> 游标是不透明字符串，原样回传即可；非法游标返回 400。
> `next_cursor` 为空表示已经到底；`group=feed` 的分组视图不返回游标，但前端可用 `page` / `size` 的 offset 分页继续加载。
> 列表默认只返回截断后的纯文本 `summary`，`description` 为空以减小响应体积；搜索仍匹配完整的标题与摘要。

### `PATCH /api/articles/:id/read` · `PATCH /api/articles/:id/unread`

标记已读 / 未读，并同步所属订阅的 `unread_count`。

### `PATCH /api/articles/:id/star` · `PATCH /api/articles/:id/unstar`

收藏 / 取消收藏，返回 `data: { "is_starred": true }`。

### `POST /api/articles/mark-all-read`

把**当前筛选范围**内的未读文章标记为已读，查询参数与 `GET /api/articles` 的筛选参数一致（`page` / `size` / `sort` / `group` 会被忽略）。

```json
{ "code": 200, "message": "已标记为已读", "data": { "affected": 12 } }
```

## 抓取与维护

### `GET /api/fetch`

手动触发全部订阅更新，**同步等待**抓取结束（最长 3 分钟），返回统计：

```json
{
  "code": 200,
  "message": "更新完成",
  "data": { "total": 12, "succeeded": 11, "failed": 1, "new_articles": 8, "skipped_old": 23, "skipped_backoff": 0, "timed_out": false }
}
```

- `skipped_old`：本次抓取被跳过的条目数（发布时间早于保留期，或此前已被清理删除）。
- `skipped_backoff`：因失败退避尚未到期而跳过的订阅数；手动刷新会忽略退避，因此通常为 0。
- 若已有一轮全量刷新正在进行，返回 `409`，`message_key` 为 `api.fetch.alreadyRunning`，不会重复发起抓取。
- 并发数取自运行时设置（`GET /api/settings`）。

### `POST /api/maintenance/cleanup`

手动清理历史文章。默认使用运行时设置里的保留天数与保留范围。

| 查询参数 | 说明 | 默认 |
|---|---|---|
| `days` | 保留天数（0-3650），`0` 表示不清理；非法值返回 400 | 设置里的 `retention_days` |
| `scope` | `read` 只删已读；`all` 超期的都删（收藏始终保留）；非法值返回 400 | 设置里的 `retention_scope` |
| `vacuum` | 传 `true` 且实际删除了文章时执行 `VACUUM` 回收磁盘空间 | `false`（定时清理不执行 VACUUM） |

删除前会把 `(feed_id, guid)` 写进 `article_tombstones`，所以**被清理掉的文章在后续抓取中不会被重新写回**，也不会重新变成未读。

```json
{ "code": 200, "message": "已清理 128 篇历史文章", "data": { "deleted": 128, "retention_days": 30, "scope": "read", "vacuumed": true } }
```

## 运行时设置

### `GET /api/settings`

读取当前设置、环境变量默认值、取值范围、预设以及服务器检测信息（用于给出并发建议）。

```json
{
  "code": 200,
  "data": {
    "settings": {
      "retention_days": 30,
      "retention_scope": "read",
      "fetch_concurrency": 4,
      "fetch_interval": "@every 8h"
    },
    "defaults": { "retention_days": 30, "retention_scope": "read", "fetch_concurrency": 4, "fetch_interval": "@every 8h" },
    "limits": { "min_concurrency": 1, "max_concurrency": 32, "max_retention_days": 3650, "min_interval_minutes": 1 },
    "presets": {
      "retention": [{ "days": 7, "label": "7 天" }, { "days": 90, "label": "3 个月" }, { "days": 0, "label": "不自动清理" }],
      "interval": ["30m", "1h", "4h", "8h", "12h", "24h"],
      "scope": [{ "value": "read", "label": "仅已读（未读与收藏保留）" }]
    },
    "server": {
      "cpu_cores": 4,
      "memory_total_mb": 8192,
      "memory_available_mb": 5120,
      "feeds": 12,
      "articles": 2400,
      "removed_records": 137,
      "go_version": "go1.26.0",
      "os": "linux",
      "arch": "amd64",
      "version": "1.2.3",
      "commit": "abc1234"
    },
    "recommended_concurrency": 12,
    "recommend_reason": "4 核 × 4，可用内存 5120MB，订阅源只有 12 个",
    "recommend_reason_items": [
      { "key": "settings.reason.cpu", "params": { "cores": 4, "count": 4 } },
      { "key": "settings.reason.availableMemory", "params": { "mb": 5120 } },
      { "key": "settings.reason.feedCount", "params": { "count": 12 } }
    ]
  }
}
```

> `recommend_reason_items` 是并发建议依据的结构化片段（`key` + `params`），前端按当前语言拼接展示；
> `recommend_reason` 保留中文兜底。`presets` 里的 `label` 同理保留兼容，前端按 `value`/`days` 查本地字典。

> `memory_*` 在 Linux（读 `/proc/meminfo`）与 Windows（`GlobalMemoryStatusEx`）上有值，
> 其它平台为 `0`（前端显示「不可读取」，建议值只按 CPU 核心数与订阅源数量计算）。

### `PUT /api/settings`

部分更新，请求体里只带要改的字段：

```json
{ "retention_days": 90, "retention_scope": "read", "fetch_concurrency": 12, "fetch_interval": "4h" }
```

- 校验失败（并发超出 1-32、保留天数超出 0-3650、间隔非法）返回 `400`。
- `fetch_interval` 支持 `30m` / `8h` / `@every 8h` / 标准 cron（如 `0 */6 * * *`），保存后**立即重排定时任务，无需重启**。
- 修改并发数会同步调整抓取用的 HTTP 连接池。

```json
{
  "code": 200,
  "message": "设置已保存，抓取间隔已生效",
  "data": { "settings": { "retention_days": 90, "retention_scope": "read", "fetch_concurrency": 12, "fetch_interval": "@every 4h" }, "rescheduled": true }
}
```
