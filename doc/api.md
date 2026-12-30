# API 文档

- 基础地址：`http://<host>:14080`
- 除 `POST /api/login` 与 `GET /api/health` 外，所有接口都需要请求头 `Authorization: Bearer <token>`
- `<token>` 可以是登录 JWT，也可以是设置面板中创建的 API 令牌（`rsst_` 前缀）。
  API 令牌分两种权限：`read`（只读：订阅、分组、文章、规则、筛选、状态与诊断、任务进度等 GET 接口）
  与 `refresh`（只读 + 触发抓取/重试刷新任务，以及 `POST /api/feeds/batch` 的 `refresh` 动作）。
  写操作、账号、设置修改、备份恢复、令牌管理与其它敏感接口只接受登录 JWT（API 令牌返回 403 `api.errors.apiTokenForbidden`）。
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
      "final_url": "https://example.com/feed.xml",
      "fetch_paused": false,
      "auto_disabled": false,
      "fetch_interval": "",
      "fetch_priority": 0,
      "retention_days": null,
      "auto_disable_after_failures": 0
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
| `fetch_paused` | 是否暂停自动抓取（手动单源刷新仍可执行） |
| `auto_disabled` | 是否因连续失败达到阈值被自动暂停 |
| `fetch_interval` | 单订阅抓取间隔覆盖；空字符串表示继承全局；支持 `30m` / `@every 4h` / cron |
| `fetch_priority` | 抓取优先级：`1` 高、`0` 普通、`-1` 低；高优先级先占用并发槽位 |
| `retention_days` | 单订阅保留天数覆盖：`null` 继承全局，`0` 永不自动清理，`1-3650` 自定义 |
| `auto_disable_after_failures` | 连续失败达到该次数后自动暂停抓取；`0` 表示不自动暂停 |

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

修改订阅链接、自定义标题、所属分组、独立抓取与保留设置，字段都可选。

```json
{
  "url": "https://example.com/rss.xml",
  "custom_title": "我的博客",
  "folder_id": 2,
  "fetch_paused": true,
  "fetch_interval": "2h",
  "fetch_priority": 1,
  "retention_days": 7,
  "auto_disable_after_failures": 5
}
```

- `custom_title` 传空字符串表示恢复使用订阅源自带标题
- `url` 变化时同样会做自动发现，清空缓存验证信息并触发一次重新抓取
- `folder_id`：省略表示不改分组；显式 `null`（或 `""` / `"none"`）移到未分组；传分组 ID 移到对应分组并重排 `sort_order`
- `fetch_paused`：暂停/恢复自动抓取；恢复时会清除 `auto_disabled` 与失败退避时间，供下次调度重试
- `fetch_interval`：留空 / 空字符串恢复继承全局；非空必须是合法抓取间隔（与全局间隔规则一致）
- `fetch_priority`：只允许 `-1` / `0` / `1`
- `retention_days`：`null` 恢复继承全局；`0` 表示永不自动清理；`1-3650` 自定义天数
- `auto_disable_after_failures`：`0-100`，连续失败达到阈值后自动暂停并标记 `auto_disabled`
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
| `refresh` | 立即抓取所选订阅（忽略失败退避与暂停，同步等待最长 90 秒；已有全量刷新进行中时返回 409 `api.fetch.alreadyRunning`；`refresh` 权限的 API 令牌也可调用） | - |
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
        "starred_count": 3,
        "fetch_paused": false,
        "auto_disabled": false,
        "fetch_interval": "",
        "fetch_priority": 0,
        "retention_days": null,
        "auto_disable_after_failures": 0,
        "last_http_status": 200,
        "last_final_url": "https://example.com/feed.xml",
        "last_redirect_chain": ["https://example.com/feed.xml"]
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
> 列表中的文章/未读/收藏统计不包含命中规则被忽略隐藏的文章；最多保留每个订阅最近 20 条抓取历史。

### `GET /api/feeds/:id/diagnostics`

返回单个订阅的配置、最近 20 条抓取历史与最新重定向链路：

```json
{
  "code": 200,
  "data": {
    "feed": { /* 同 GET /api/feeds 的订阅对象 */ },
    "history": [
      {
        "id": 10,
        "attempted_at": "2026-12-30T10:00:00Z",
        "status_code": 200,
        "final_url": "https://example.com/feed.xml",
        "redirect_chain": ["https://example.com/feed.xml"],
        "duration_ms": 412,
        "not_modified": false,
        "success": true,
        "error": ""
      }
    ],
    "latest_redirect_chain": ["https://example.com/feed.xml"]
  }
}
```

### `POST /api/feeds/:id/test`

对当前订阅 URL 执行一次探测请求并解析订阅，不写入数据库，不改变文章/失败计数：

```json
{
  "code": 200,
  "data": {
    "ok": true,
    "status_code": 200,
    "final_url": "https://example.com/feed.xml",
    "redirect_chain": ["https://example.com/feed.xml"],
    "duration_ms": 380,
    "content_type": "application/rss+xml",
    "title": "Example Feed",
    "item_count": 10,
    "error": ""
  }
}
```

### `POST /api/feeds/:id/reprobe`

立即重新探测替代订阅链接并更新 `suggested_url`（最长约 90 秒）：

```json
{ "code": 200, "message": "已找到替代链接", "message_key": "api.feed.reprobed", "data": { "suggested_url": "https://example.com/rss.xml" } }
```

未找到时返回 200，`message_key` 为 `api.feed.noAlternativeFound`，`data.suggested_url` 为空。

### `POST /api/feeds/:id/reset-failures`

重置失败计数、错误信息与退避时间；如果订阅因连续失败自动暂停（`auto_disabled=true`），同时恢复抓取。
手动暂停（`fetch_paused=true` 但 `auto_disabled=false`）保持不变：

```json
{ "code": 200, "message": "已重置失败状态并恢复订阅", "message_key": "api.feed.failuresReset", "data": { /* 更新后的订阅对象 */ } }
```

### `GET /api/feeds/export`

导出 OPML 2.0，按分组输出嵌套 `outline`；未分组的订阅放在顶层。响应为 `application/xml` 附件。

### `POST /api/feeds/import`

`multipart/form-data` 上传 OPML 文件，字段名为 `file`；可选表单字段：

| 字段 | 说明 | 默认 |
|---|---|---|
| `selected` | JSON 数组，按预览返回的 `index` 选择要导入的项（如 `[0,2]`）；省略表示全部 | 全部 |
| `auto_discover` | `true` 时对选中的地址自动发现真实 RSS/Atom/friend 链接 | `false` |
| `fetch_mode` | 首次抓取策略：`background` 后台抓取 / `none` 暂不抓取（推迟到下一个调度周期）/ `sync` 同步抓取 | `background` |

- 递归解析 `<outline>`，分组层级用 `父 / 子` 形式写入分组名
- 已存在的订阅会跳过
- 未选中的项计入 `not_selected`；无效链接计入 `invalid`
- 上传文件限制 2MB，超过返回 `400`，`message_key` 为 `api.errors.fileTooLarge`
- 每个订阅链接都会校验（仅允许合法 `http/https` 地址），非法链接跳过并计入 `invalid`
- `background` 模式会创建异步刷新任务并返回 `job_id`，可在刷新任务进度中查看首轮抓取结果

```json
{
  "code": 200,
  "message": "导入完成：新增 12 个，跳过 3 个（已存在），新建分组 2 个",
  "data": { "imported": 12, "skipped": 3, "invalid": 0, "not_selected": 0, "new_folders": 2, "fetch_started": true, "background_sync": 12, "fetch_mode": "background", "job_id": "a1b2c3d4" }
}
```

### `POST /api/feeds/import/preview`

上传同样的 `multipart/form-data` OPML 文件（字段 `file`），只解析并校验，不写入数据库：

```json
{
  "code": 200,
  "data": {
    "entries": [
      { "index": 0, "title": "New Feed", "url": "https://example.com/new.xml", "normalized_url": "https://example.com/new.xml", "folder": "技术 / 前端", "status": "new" },
      { "index": 1, "title": "Existing", "url": "https://example.com/old.xml", "normalized_url": "https://example.com/old.xml", "folder": "", "status": "duplicate", "existing_id": 3 },
      { "index": 2, "title": "Bad", "url": "ftp://example.com/bad.xml", "folder": "", "status": "invalid", "error": "仅支持 http/https 链接" }
    ],
    "summary": { "total": 3, "new": 1, "duplicate": 1, "invalid": 1, "new_folders": 1 }
  }
}
```

`status` 为 `new` / `duplicate` / `invalid`；文件内重复项也会标记 `duplicate` 并带 `duplicate_in_file: true`。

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
| `q` | 搜索词，支持 FTS5 全文检索与搜索语法（见下方「搜索语法」）；短于 3 字符的词或 FTS 不可用时回退 `LIKE` | - |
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
        "author": "",
        "is_read": false,
        "is_starred": false,
        "is_ignored": false,
        "highlight_label": "",
        "highlight_color": ""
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
>
> 命中规则 `ignore` 的文章会写入数据库但默认从所有文章列表与未读统计中隐藏（`is_ignored=true`）；
> `highlight` 规则会写入 `highlight_label` / `highlight_color`，供前端显示标签。

#### 搜索语法

`q` 支持以下操作符，多个条件按 AND 组合，可同时出现多次同类条件：

| 语法 | 说明 |
|---|---|
| `is:unread` / `is:read` | 按已读状态过滤；`is:starred` / `is:unstarred` 按收藏状态过滤 |
| `feed:<id 或文本>` | 订阅 ID，或对自定义标题 / 原始标题 / URL 做不区分大小写的包含匹配 |
| `folder:<id 或 none 或文本>` | 分组 ID、`none`（未分组），或分组名包含匹配（含子订阅） |
| `after:YYYY-MM-DD` / `before:YYYY-MM-DD` | 发布时间（UTC）下限（含当天 00:00） / 上限（不含当天 00:00） |
| `"多词短语"` | 引号内按短语匹配，支持 `\"` 与 `\\` 转义 |

- 未知前缀、未知 `is:` 值或空操作符值按普通搜索词处理。
- 自由文本词在 FTS 可用且每个词不少于 3 个字符时使用 FTS5（trigram 分词）MATCH，否则对这些词回退 `LIKE`（`%` `_` 已转义）。
- 日期非法时返回 `400`，`message_key` 为 `api.errors.invalidSearchQuery`，`message_params.detail` 指出非法 token。
- `read_status`、`feed_id`、`folder_id`、`starred`、`range` 等传统查询参数仍独立生效并与 `q` 中的条件 AND；因此搜索 `is:read` / `is:starred` 时前端会同时传 `read_status=all` 避免与默认未读过滤冲突。

### `PATCH /api/articles/:id/read` · `PATCH /api/articles/:id/unread`

标记已读 / 未读，并同步所属订阅的 `unread_count`。

### `PATCH /api/articles/:id/star` · `PATCH /api/articles/:id/unstar`

收藏 / 取消收藏，返回 `data: { "is_starred": true }`。

### `POST /api/articles/mark-all-read`

把**当前筛选范围**内的未读文章标记为已读，查询参数与 `GET /api/articles` 的筛选参数一致（`page` / `size` / `sort` / `group` 会被忽略）。

```json
{ "code": 200, "message": "已标记为已读", "data": { "affected": 12, "undo_token": "..." } }
```

> `undo_token` 可在 60 秒内通过 `POST /api/articles/undo` 撤销本次标记；过期或非法返回 400。

### `POST /api/articles/batch`

批量标记文章状态：

```json
{ "action": "mark_read", "ids": [101, 102, 103] }
```

| `action` | 说明 |
|---|---|
| `mark_read` / `mark_unread` | 批量标记已读 / 未读并校准未读计数 |
| `star` / `unstar` | 批量收藏 / 取消收藏 |

`ids` 必填且不超过 1000 条；返回 `affected` 与一次性 `undo_token`（60 秒内可撤销，超出有效范围或已使用时返回 400）：

```json
{ "code": 200, "message": "批量操作已应用", "data": { "affected": 3, "undo_token": "..." } }
```

### `POST /api/articles/mark-above-read`

把同一订阅下发布时间不早于当前文章的其它文章标记为已读（按 `(pub_date, id)` 升序）：`{ "article_id": 101 }`。

```json
{ "code": 200, "message": "已标记此篇及以上为已读", "data": { "affected": 8, "undo_token": "..." } }
```

### `POST /api/articles/undo`

使用服务端保存的撤销令牌恢复最近一次批量/全部已读/此篇以上操作修改过的文章字段（纯内存，60 秒 TTL，重启后失效）：

```json
{ "token": "..." }
```

成功返回 `{ "affected": 8 }`；令牌不存在或已过期返回 400 `api.errors.invalidUndoToken`。

## 抓取与维护

### `POST /api/fetch`

异步触发刷新任务（推荐使用），立即返回任务对象，不阻塞请求：

```json
{ "feed_ids": [1, 2] }
```

- 请求体可省略或 `feed_ids` 为空，表示刷新全部订阅；`feed_ids` 只刷新对应订阅。
- 同一时间只允许一个刷新任务；若已有任务在运行，返回 `409`，`message_key` 为 `api.fetch.alreadyRunning`，`data.job` 带当前任务。
- 跳过的订阅会在任务明细中记录原因（`paused` 暂停、`backoff` 退避中、`not_due` 未到自定义抓取间隔）；手动传入 `feed_ids` 刷新会忽略暂停、退避与间隔。
- 任务结构与 `GET /api/fetch/jobs/:id` 相同（见下）。

### `GET /api/fetch/current`

返回当前运行中的刷新任务与最近一次已完成任务：`{ "job": { ... } | null, "last": { ... } | null }`。

### `GET /api/fetch/jobs`

返回最近的任务历史（最多 20 条，按创建时间倒序）：`{ "jobs": [ ... ] }`。

任务对象示例：

```json
{
  "id": "a1b2c3d4",
  "status": "running",
  "created_at": "2026-12-30T10:00:00Z",
  "started_at": "2026-12-30T10:00:00Z",
  "finished_at": null,
  "total": 2,
  "completed": 1,
  "succeeded": 1,
  "failed": 0,
  "new_articles": 5,
  "ignored_articles": 2,
  "skipped_paused": 0,
  "skipped_backoff": 0,
  "skipped_not_due": 0,
  "failed_ids": [],
  "feeds": [
    {
      "feed_id": 1,
      "title": "Example Feed",
      "status": "succeeded",
      "new_articles": 5,
      "ignored_articles": 2,
      "duration_ms": 410,
      "error": "",
      "reason": ""
    }
  ]
}
```

`status` 为 `running` / `completed`（全部成功）/ `partial`（部分失败）/ `failed`；订阅项 `status` 为 `pending` / `running` / `succeeded` / `failed` / `skipped`。

### `GET /api/fetch/jobs/:id`

按任务 ID 读取任务对象；不存在返回 404 `api.errors.fetchJobNotFound`。

### `GET /api/fetch/jobs/:id/events`

SSE 实时任务进度流（`Content-Type: text/event-stream`），`event: progress` 推送任务对象 JSON；任务结束后推送最终状态并关闭连接。前端在断开时自动回退到每秒轮询 `GET /api/fetch/jobs/:id`。

### `POST /api/fetch/jobs/:id/retry`

重试任务中失败的订阅：成功返回新的任务对象（`feed_ids` 为上次失败源）；没有可重试的失败项返回 400 `api.errors.fetchJobNotRetryable`。

### `GET /api/fetch`

兼容旧调用方的同步全量刷新，等待抓取结束（最长 3 分钟），返回汇总统计；新前端已改用 `POST /api/fetch` 异步任务：

```json
{
  "code": 200,
  "message": "更新完成",
  "data": { "total": 12, "succeeded": 11, "failed": 1, "new_articles": 8, "ignored_articles": 2, "skipped_old": 23, "skipped_backoff": 0, "skipped_paused": 0, "skipped_not_due": 0, "timed_out": false }
}
```

- `skipped_old`：本次抓取被跳过的条目数（发布时间早于保留期，或此前已被清理删除）。
- `skipped_backoff`：因失败退避尚未到期而跳过的订阅数；手动刷新会忽略退避，因此通常为 0。
- 若已有一轮全量刷新正在进行，返回 `409`，`message_key` 为 `api.fetch.alreadyRunning`，不会重复发起抓取。
- 并发数取自运行时设置（`GET /api/settings`）。
- 定时调度器每分钟检查到期的订阅，按每源 `fetch_interval` 覆盖与优先级排序执行，同样会创建可查询进度的任务。
- 单订阅连续失败达到 `auto_disable_after_failures`（>0）后会暂停并置 `auto_disabled=true`；`POST /api/feeds/:id/reset-failures` 或 `PUT /api/feeds/:id` 恢复抓取会清除该状态。

### `POST /api/maintenance/cleanup`

手动清理历史文章。未显式传 `days`/`scope` 时按运行时设置里的全局默认值作为策略执行；
每个订阅设置了 `retention_days` 覆盖时优先使用该订阅的值（`0` 表示该订阅永不自动清理），收藏文章始终保留。

| 查询参数 | 说明 | 默认 |
|---|---|---|
| `days` | 保留天数（0-3650）；显式传 `0` 表示不清理；非法值返回 400 | 未传时按全局策略并尊重每订阅覆盖 |
| `scope` | `read` 只删已读；`all` 超期的都删（收藏始终保留）；非法值返回 400 | 设置里的 `retention_scope` |
| `vacuum` | 传 `true` 且实际删除了文章时执行 `VACUUM` 回收磁盘空间 | `false`（定时清理不执行 VACUUM） |

删除前会把 `(feed_id, guid)` 写进 `article_tombstones`，所以**被清理掉的文章在后续抓取中不会被重新写回**，也不会重新变成未读。

```json
{ "code": 200, "message": "已清理 128 篇历史文章", "data": { "deleted": 128, "retention_days": 30, "scope": "read", "vacuumed": true } }
```

### 定时调度行为

- 调度器每分钟检查一遍到期的订阅（`next_fetch_at <= now`），不再依赖固定全局间隔的批量触发；
  修改全局 `fetch_interval` 或单订阅 `fetch_interval` 后下一次到期时间立即按新策略计算。
- 优先级 `fetch_priority` 高的订阅先执行；暂停（`fetch_paused`）、自动暂停（`auto_disabled`）、
  退避未到期（`next_fetch_at` 在未来）或自定义间隔未到期的订阅会被跳过并记录原因。
- 定时清理任务与手动清理共享同一套每订阅保留策略；订阅被删除时同时清理其抓取历史与绑定规则。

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

## 规则引擎

规则在抓取到新文章时自动执行，也可手动应用到已有文章。条件为「订阅（可选）+ 关键词 + 作者」按 AND 组合；
关键词 / 作者对标题、摘要、作者做不区分大小写的包含匹配，两者至少填写一个。动作可多选：

| 字段 | 说明 |
|---|---|
| `name` | 规则名称（必填，≤80 字符） |
| `enabled` | 是否启用；创建默认 `true` |
| `feed_id` | 仅作用于某个订阅；`null` / `0` 表示全部订阅 |
| `keyword` | 关键词（≤200 字符） |
| `author` | 作者（≤100 字符，匹配文章 `author`） |
| `mark_read` | 命中后自动标记已读 |
| `star` | 命中后自动收藏 |
| `ignore` | 命中后隐藏文章：仍入库，但文章列表与未读统计默认排除（`is_ignored=true`） |
| `highlight_label` | 命中后显示的高亮标签（≤40 字符） |
| `highlight_color` | 高亮颜色：`amber` / `blue` / `green` / `red` / `purple` / `gray`；有标签时默认 `amber` |
| `sort_order` | 执行顺序，升序；数值越小越先执行 |

### `GET /api/rules`

按 `sort_order`、`id` 升序返回全部规则，`data` 为规则数组。

### `POST /api/rules`

创建规则，请求体字段见上表（`name` 与至少一个条件、一个动作必填）：

```json
{
  "name": "过滤营销",
  "enabled": true,
  "feed_id": null,
  "keyword": "spam",
  "author": "",
  "mark_read": true,
  "star": false,
  "ignore": true,
  "highlight_label": "营销",
  "highlight_color": "red"
}
```

成功返回 `data` 为创建的规则对象。校验失败返回 400（如 `api.errors.ruleConditionRequired`、`api.errors.ruleActionRequired`）。

### `PUT /api/rules/:id`

部分更新规则；字段语义同创建。未提供的字段保持不变，`feed_id: 0` 可清空订阅条件。
规则更新不会回溯已有文章，需要时调用 `POST /api/rules/:id/apply`。

### `DELETE /api/rules/:id`

删除规则，并撤销该规则此前造成的忽略与高亮效果（解除 `is_ignored` / 高亮字段），随后校准未读计数；
因该规则被标记已读或收藏的状态保持不变。不存在的规则返回 404。

### `POST /api/rules/:id/apply`

将规则应用到已有文章（会临时把规则视为启用，不修改 `enabled` 字段）：

```json
{ "code": 200, "message": "规则已应用到已有文章", "data": { "affected": 12 } }
```

## 保存的筛选（智能列表）

前端把当前筛选、排序、视图与分页偏好保存到后端，用于侧边栏智能列表。

筛选条件对象 `params`：

| 字段 | 取值 | 默认 |
|---|---|---|
| `keyword` | 搜索关键词（≤200 字符，支持搜索语法） | `""` |
| `filter_status` | `unread` / `read` / `all` | `unread` |
| `starred_only` | 布尔 | `false` |
| `time_range` | `all` / `today` / `3d` / `7d` / `30d` | `all` |
| `sort_order` | `desc` / `asc` | `desc` |
| `view_mode` | `card` / `compact` / `title` | `card` |
| `grouped` | 布尔，是否按订阅分组 | `false` |
| `page_size` | `10` / `20` / `50` / `100` | `10` |
| `feed_id` | 订阅 ID，可为 `null` | `null` |
| `folder_id` | 分组 ID，可为 `null` | `null` |

### `GET /api/saved-filters`

返回保存的筛选数组，按 `sort_order`、`id` 升序：

```json
{
  "code": 200,
  "data": [
    {
      "id": 1,
      "name": "未读技术文章",
      "params": {
        "keyword": "is:unread", "filter_status": "unread", "starred_only": false,
        "time_range": "all", "sort_order": "desc", "view_mode": "card",
        "grouped": false, "page_size": 20, "feed_id": null, "folder_id": 2
      },
      "sort_order": 1,
      "created_at": "2026-12-30T10:00:00Z",
      "updated_at": "2026-12-30T10:00:00Z"
    }
  ]
}
```

### `POST /api/saved-filters`

请求体 `{ "name": "未读技术文章", "params": { ... }, "sort_order": 1 }`；`name`（≤60 字符）与 `params` 必填，
未提供的条件字段使用默认值。同名返回 400 `api.errors.savedFilterNameExists`；订阅/分组不存在或条件非法返回 400。

### `PUT /api/saved-filters/:id`

部分更新 `name` / `params` / `sort_order`；`params` 一旦提供会整体替换条件对象。不存在返回 404。

### `DELETE /api/saved-filters/:id`

删除保存的筛选；不存在返回 404。

## 完整备份与恢复

### `GET /api/backup/export`

导出当前全部业务数据的 JSON 文件（`Content-Disposition: attachment; filename="rss-tracker-backup-YYYYMMDD-HHMMSS.json"`）：

```json
{
  "version": 1,
  "exported_at": "2026-12-30T10:00:00Z",
  "app_version": "0.2.1",
  "settings": { "retention_days": 30, "retention_scope": "read", "fetch_concurrency": 4, "fetch_interval": "@every 8h" },
  "folders": [ /* 全部分组 */ ],
  "feeds": [ /* 全部订阅及字段 */ ],
  "articles": [ /* 全部文章 */ ],
  "tombstones": [ /* 全部已清理记录 */ ],
  "rules": [ /* 全部规则 */ ],
  "saved_filters": [ /* 全部保存的筛选 */ ]
}
```

- 不包含管理员账号、密码哈希、会话版本与 API 令牌。
- `feeds[].display_title` 在导出中置空，恢复后由数据库与其他字段重新计算。

### `POST /api/backup/import`

从 JSON 备份文件**覆盖恢复**（先清空业务表，再写入备份内容）：

- 支持 `multipart/form-data` 字段 `file` 上传（≤50MB），或直接以 `Content-Type: application/json` 提交备份 JSON。
- 恢复前自动调用 `BackupDatabase` 生成当前数据库快照 `rss.db.bak-restore-<时间戳>`（与数据库同目录）并在 `data.backup_file` 返回文件名。
- 保留当前管理员账号与 API 令牌不被覆盖。
- 恢复后会刷新运行时设置缓存，并重新应用抓取并发与调度间隔。
- 存在运行中的刷新任务时返回 `409 api.fetch.alreadyRunning`；备份格式/版本不合法返回 `400 api.errors.invalidBackup`。

```json
{
  "code": 200,
  "message": "备份已恢复",
  "data": {
    "folders": 3, "feeds": 12, "articles": 2400, "tombstones": 25,
    "rules": 4, "saved_filters": 2, "backup_file": "rss.db.bak-restore-20261230-180000"
  }
}
```

## API 令牌

用于脚本 / 自动化调用，仅管理员登录 JWT 可管理令牌。

### `GET /api/tokens`

返回全部令牌（不含明文与哈希）：`id`、`name`、`prefix`、`scope`、`created_at`、`last_used_at`。

### `POST /api/tokens`

```json
{ "name": "Home automation", "scope": "read" }
```

- `name` 必填且 ≤60 字符；`scope` 为 `read` 或 `refresh`。
- 明文仅在创建响应返回一次，数据库只保存 SHA-256 哈希与展示用 `prefix`：

```json
{
  "code": 200,
  "message": "令牌已创建，请立即保存明文（仅显示一次）",
  "data": {
    "id": 1, "name": "Home automation", "prefix": "rsst_F_1dET-",
    "scope": "read", "created_at": "2026-12-30T10:00:00Z",
    "token": "rsst_F_1dET--glKnqMtdr76BY7yfqCDFKoQzvN5twe4IpkE"
  }
}
```

权限说明：

- `read`：所有 GET 查询接口（订阅、分组、文章、规则、保存筛选、新状态诊断、任务进度与历史、设置等），
  以及 `POST /api/feeds/:id/test`、`POST /api/feeds/import/preview`、`GET /api/feeds/export`；
- `refresh`：`read` 全部权限，外加 `GET /api/fetch`、`POST /api/fetch`、`POST /api/fetch/jobs/:id/retry`
  与 `POST /api/feeds/batch` 的 `refresh` 动作；
- 其它写接口、批量修改、账号/设置、备份恢复与令牌管理只接受登录 JWT，API 令牌访问返回 403
  （`api.errors.apiTokenForbidden`）；调用成功后更新 `last_used_at`。

### `DELETE /api/tokens/:id`

吊销并删除令牌；不存在返回 404 `api.errors.tokenNotFound`。
