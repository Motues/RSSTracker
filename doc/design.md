# RSS Tracker 设计文档

## 系统架构

* 前端：Vue 3 + Vue Router + Tailwind CSS（SPA，Hash 路由，由后端托管静态文件）
* 后端：Go + Gin
* 数据库：SQLite（GORM + 纯 Go 驱动，WAL 模式）
* 认证：JWT（HS256，1 小时有效，带会话版本号 `ver`；改密码 / 退出所有设备后旧 Token 失效）
  与可选的 API 令牌（`rsst_` 前缀，库中只存 SHA-256 哈希，分 `read` / `refresh` 权限）

## API

完整字段与示例见 [api.md](api.md)，这里只列路由总览。

| 方法 | 路由 | 功能 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查（无需鉴权，SQLite ping + 版本/运行时长） |
| POST | `/api/login` | 登录（带 IP 失败限流） |
| GET | `/api/account` | 读取管理员用户名与默认凭据状态 |
| PUT | `/api/account` | 验证当前密码后修改用户名/密码，返回新 Token |
| POST | `/api/account/logout-all` | 退出所有设备（递增会话版本） |
| GET | `/api/feeds` | 订阅列表（含分组、未读数、失败状态） |
| GET | `/api/overview` | 侧边栏聚合数据（订阅 + 分组，一次请求） |
| POST | `/api/feeds` | 添加订阅，自动发现真实 feed 地址 |
| PUT | `/api/feeds/:id` | 修改链接 / 自定义标题 / 分组 / 抓取暂停 / 间隔 / 优先级 / 保留覆盖 / 自动暂停阈值 |
| DELETE | `/api/feeds/:id` | 删除订阅及其文章 |
| POST | `/api/feeds/batch` | 批量删除 / 已读 / 刷新 / 移动分组 |
| POST | `/api/feeds/reorder` | 保存拖拽后的顺序与分组 |
| GET | `/api/feeds/status` | 抓取状态与诊断数据（只读，不再修正未读数） |
| GET | `/api/feeds/:id/diagnostics` | 单订阅诊断：配置、最近 20 条抓取历史、重定向链路 |
| POST | `/api/feeds/:id/test` | 测试当前 URL 是否可抓取解析（不写库） |
| POST | `/api/feeds/:id/reprobe` | 重新探测替代订阅链接 |
| POST | `/api/feeds/:id/reset-failures` | 重置失败计数与退避，并恢复因自动暂停的订阅 |
| GET | `/api/feeds/export` | 导出 OPML（保留分组层级） |
| POST | `/api/feeds/import` | 导入 OPML |
| POST | `/api/feeds/import/preview` | 预览 OPML：解析、校验、标记新增/重复/无效与新建分组 |
| GET | `/api/feeds/:id/suggest` | 获取自动探测到的替代链接 |
| POST | `/api/feeds/:id/apply-suggest` | 应用替代链接 |
| GET | `/api/folders` | 分组列表 |
| POST | `/api/folders` | 新建分组 |
| PUT | `/api/folders/:id` | 重命名 / 调整分组 |
| DELETE | `/api/folders/:id` | 删除分组（可选连同订阅） |
| POST | `/api/folders/reorder` | 保存分组顺序 |
| GET | `/api/articles` | 文章流（分页 / 筛选 / 搜索 / 排序 / 分组） |
| PATCH | `/api/articles/:id/read` | 标记已读 |
| PATCH | `/api/articles/:id/unread` | 标记未读 |
| PATCH | `/api/articles/:id/star` | 收藏 |
| PATCH | `/api/articles/:id/unstar` | 取消收藏 |
| POST | `/api/articles/mark-all-read` | 按当前筛选范围全部标记已读 |
| POST | `/api/articles/batch` | 批量已读 / 未读 / 收藏 / 取消收藏（返回撤销令牌） |
| POST | `/api/articles/mark-above-read` | 同一订阅下此篇及以上标记已读 |
| POST | `/api/articles/undo` | 60 秒内撤销批量 / 全部已读 / 此篇以上操作 |
| GET / POST | `/api/fetch` | GET 兼容的同步全量刷新；POST 启动异步刷新任务 |
| GET | `/api/fetch/current` | 当前运行中与最近一次刷新任务 |
| GET | `/api/fetch/jobs` · `/api/fetch/jobs/:id` | 任务历史（最多 20 条）与单个任务 |
| GET | `/api/fetch/jobs/:id/events` | SSE 实时推送任务进度 |
| POST | `/api/fetch/jobs/:id/retry` | 重试任务中失败的订阅 |
| POST | `/api/maintenance/cleanup` | 手动清理历史文章（`vacuum=true` 时回收空间） |
| GET / POST | `/api/rules` | 规则列表 / 创建规则（关键词、作者、自动已读/收藏/忽略/高亮） |
| PUT / DELETE | `/api/rules/:id` | 更新规则 / 删除规则并撤销忽略与高亮效果 |
| POST | `/api/rules/:id/apply` | 将规则应用到已有文章 |
| GET / POST | `/api/saved-filters` | 智能列表（保存的筛选）列表 / 创建 |
| PUT / DELETE | `/api/saved-filters/:id` | 更新 / 删除保存的筛选 |
| GET | `/api/backup/export` | 导出完整 JSON 备份（不含账号与 API 令牌） |
| POST | `/api/backup/import` | 覆盖恢复 JSON 备份（恢复前自动生成数据库快照） |
| GET / POST | `/api/tokens` | API 令牌列表 / 创建（明文仅返回一次） |
| DELETE | `/api/tokens/:id` | 吊销 / 删除 API 令牌 |
| GET | `/api/settings` | 读取运行时设置、取值范围与服务器检测信息 |
| PUT | `/api/settings` | 修改保留策略 / 并发数 / 抓取间隔 |

**接口约定**

* 登录返回 token，后续请求带 `Authorization: Bearer <token>`；也可用设置页创建的 API 令牌
  （只读 `read` 与含刷新触发的 `refresh` 两种权限，写接口与敏感接口仍只接受 JWT）
* 统一响应体：`{ "code": 200, "message": "...", "data": { } }`
* 需要前端展示的提示附带 `message_key` / `message_params`，由前端按当前语言翻译；`message` 只作兼容兜底
* Token 无效、过期或会话版本已失效返回 `401`
  ```json
  { "code": 401, "message": "Invalid token" }
  ```
* 分页参数：`size`（默认 10，上限 500）；翻页用游标 `cursor`（上一页返回的 `next_cursor`，原样回传），
  `page` 仅作为不带游标时的 offset 兜底；`total_pages` 向上取整，总数非 0 时不会出现空白页
* 排序键固定为 `pub_date` + `id`：`id` 兜底保证同一时间发布的文章顺序稳定，游标也按这组键定位
* `pub_date` 统一按 UTC 文本存储与比较；时间范围查询、排序、游标与清理使用同一套表示（启动时自动迁移历史数据并备份）

## 表结构设计

### 分组表 `folders`

| 字段 | 类型 | 约束 | 描述 |
| --- | --- | --- | --- |
| id | INTEGER | 主键 | 自增主键 |
| name | TEXT | NOT NULL | 分组名称（唯一，业务层校验） |
| sort_order | INTEGER | 默认 0 | 展示顺序，越小越靠前 |

### 订阅源表 `feeds`

| 字段 | 类型 | 约束 | 描述 |
| --- | --- | --- | --- |
| id | INTEGER | 主键 | 自增主键 |
| url | TEXT | 唯一、非空 | 真实订阅源地址 |
| title | TEXT | | 抓取到的标题 |
| custom_title | TEXT | | 用户自定义标题，非空时优先展示，不被抓取覆盖 |
| description | TEXT | | 订阅源描述 |
| folder_id | INTEGER | 可空、索引 | 所属分组，NULL 表示未分组 |
| sort_order | INTEGER | 默认 0 | 组内顺序 |
| last_fetch | TIMESTAMP | | 最后一次成功抓取时间 |
| last_duration_ms | INTEGER | | 最后一次抓取耗时（毫秒） |
| last_fetch_attempt | TIMESTAMP | | 最近一次开始抓取的时间（成功或失败） |
| next_fetch_at | TIMESTAMP | | 失败退避后的最早下次抓取时间 |
| final_url | TEXT | | 跟随重定向后的最终地址（诊断用） |
| etag / last_modified | TEXT | | 服务端缓存验证信息，用于条件请求 |
| unread_count | INTEGER | 默认 0 | 未读文章数（写操作事务维护 + 定时批量校准） |
| fail_count | INTEGER | 默认 0 | 连续失败次数 |
| is_failed | BOOLEAN | 默认 false | 连续失败 ≥ 5 次置为 true |
| last_error | TEXT | | 最近一次失败原因，成功后清空 |
| suggested_url | TEXT | | 失效后自动探测到的替代链接 |
| has_synced | BOOLEAN | 默认 false | 是否成功抓取过；用于判断「首次同步」（老库升级时按 `last_fetch`/文章数补齐） |
| fetch_paused | BOOLEAN | 默认 false | 是否暂停自动抓取（手动单源刷新仍可执行） |
| auto_disabled | BOOLEAN | 默认 false | 是否因连续失败达到阈值而自动暂停 |
| fetch_interval | TEXT | | 单订阅抓取间隔覆盖，空表示继承全局 |
| fetch_priority | INTEGER | 默认 0 | 抓取优先级（1 高 / 0 普通 / -1 低） |
| retention_days | INTEGER | 可空 | 单订阅保留天数覆盖（NULL 继承全局，0 永不自动清理） |
| auto_disable_after_failures | INTEGER | 默认 0 | 连续失败达到该次数后自动暂停（0 关闭） |

### 文章表 `articles`

| 字段 | 类型 | 约束 | 描述 |
| --- | --- | --- | --- |
| id | INTEGER | 主键 | 自增主键 |
| feed_id | INTEGER | 索引 | 所属订阅源 |
| guid | TEXT | 与 feed_id 组成复合唯一索引 | 文章唯一标识，缺失时用内容哈希兜底 |
| title | TEXT | | 标题 |
| link | TEXT | | 原文链接 |
| pub_date | TIMESTAMP | 索引 | 发布时间（统一 UTC 存储；过滤、排序、游标与清理依据） |
| description | TEXT | | 摘要 |
| author | TEXT | | 作者（来自 feed 条目） |
| is_read | BOOLEAN | 默认 false、索引 | 是否已读 |
| is_starred | BOOLEAN | 默认 false、索引 | 是否收藏 |
| is_ignored | BOOLEAN | 默认 false、索引 | 命中规则「忽略」；入库但列表与未读统计隐藏 |
| highlight_label / highlight_color | TEXT | | 命中「高亮」规则后的标签与颜色 |
| ignored_rule_id / highlight_rule_id | INTEGER | 可空、索引 | 效果来源规则，删除规则时据此撤销 |

> 复合唯一索引 `(feed_id, guid)` 取代了旧版的全局 `guid` 唯一索引，
> 避免不同订阅源的相同 GUID 互相挤掉；升级时自动迁移并生成数据库备份。
> 此外还通过手写迁移创建复合索引 `(pub_date, id)`、`(is_read, pub_date, id)`、
> `(feed_id, is_read, pub_date, id)`、`(is_starred, pub_date, id)` 与 `feeds(folder_id, sort_order)` 以支撑高频筛选与排序。
> 过滤列表与统计时始终排除 `is_ignored = true` 的文章；FTS5 虚表 `articles_fts` 及其触发器同步维护标题/摘要全文索引。

### 删除记录表 `article_tombstones`

被自动/手动清理掉的文章会在这里留一条记录，抓取时命中就直接跳过，
解决「删掉 30 天前的文章，下次更新又被加回来并变成未读」的问题。

| 字段 | 类型 | 约束 | 描述 |
| --- | --- | --- | --- |
| id | INTEGER | 主键 | 自增主键 |
| feed_id | INTEGER | 索引，与 guid 组成复合唯一索引 | 所属订阅源 |
| guid | TEXT | 与 feed_id 组成复合唯一索引 | 文章唯一标识 |
| removed_at | TIMESTAMP | 索引 | 删除时间，超过当前保留期后回收该记录 |

### 设置表 `settings`

`name` / `value` 键值对，保存界面里可改的运行时设置（保留天数与范围、抓取并发数、抓取间隔）。
没有落库的项回退到环境变量默认值；删除订阅时会一并清掉它的墓碑记录。

管理员账号也复用该表：`account_username` 保存用户名，`account_password_hash` 保存密码哈希，
`account_token_version` 保存会话版本号（修改凭据或退出所有设备时递增）
（先 SHA-256 预处理再 bcrypt，避免 bcrypt 的 72 字节限制）。没有保存过时回退到
`RSS_USER` / `RSS_PASS`，二者也未设置时默认 `admin` / `password`；设置接口不会暴露密码哈希。

### 规则表 `rules`

自动处理规则：`name`、`enabled`、可空 `feed_id`（为空匹配全部订阅）、`keyword`、`author` 条件，
以及动作 `mark_read`、`star`、`ignore`、`highlight_label`、`highlight_color` 和 `sort_order`。
条件按 AND 组合；新文章抓取入库时按 `sort_order` 依次应用，也可通过接口手动应用到已有文章。

### 抓取历史表 `feed_fetch_histories`

记录每个订阅的抓取尝试：`feed_id`、`attempted_at`、`status_code`、`final_url`、`redirect_chain`（JSON）、
`duration_ms`、`not_modified`、`success`、`error`。每个订阅保留最近 20 条，删除订阅时一并清理；
供诊断接口与状态面板展示 HTTP 状态、重定向链与耗时。

### 保存的筛选表 `saved_filters`

后端持久化的智能列表：`name`（唯一）、`params`（JSON 文本，保存关键词、状态、时间范围、排序、视图、分页与订阅/分组筛选）
与 `sort_order`。接口返回时解析为结构化 `params`。

### API 令牌表 `api_tokens`

`name`、`token_hash`（SHA-256，唯一）、`prefix`（展示用前缀）、`scope`（`read` / `refresh`）、
`created_at`、`last_used_at`。明文不落库，仅在创建时返回一次；账号修改/退出所有设备不会使 API 令牌失效，
删除令牌即吊销。

## 前端结构

```
frontend/src/
├── components/          # 展示组件
│   ├── Sidebar.vue            # 品牌区 + 主导航 + 订阅分组树 + 搜索 + 拖拽排序 + 多选入口
│   ├── FeedRow.vue            # 单个订阅行（可拖拽、可勾选）
│   ├── BatchBar.vue           # 批量操作栏
│   ├── AppHeader.vue          # 标题、搜索、筛选、排序、视图、主题
│   ├── LocaleSwitcher.vue     # 顶栏快捷切换 / 登录页与设置页的分段切换
│   ├── ArticleList.vue        # 列表 / 按源分组 / 骨架屏 / 空状态 / 分页
│   ├── ArticleCard.vue        # 三种视图形态（卡片 / 紧凑 / 标题）
│   ├── ArticleActionButtons.vue
│   ├── ArticleBatchBar.vue    # 文章多选批量操作栏
│   ├── OpmlImportModal.vue    # OPML 预览与选择性导入
│   ├── RulesModal.vue         # 规则引擎管理
│   ├── ShortcutsModal.vue     # 快捷键帮助
│   ├── RedirectChain.vue      # 重定向链路展示
│   ├── SkeletonList.vue
│   ├── AppToast.vue           # 全局提示与确认弹窗
│   ├── BaseModal.vue          # 弹窗基础组件（焦点圈定/初始焦点/关闭恢复/滚动锁）
│   ├── BaseDropdown.vue       # 自绘下拉选择器（替代原生 select，Teleport 防裁切，ID 模块级唯一）
│   ├── BaseActionMenu.vue     # 操作菜单（订阅管理 / 分组管理，Teleport 定位）
│   ├── AddFeedModal.vue / EditFeedModal.vue / FolderPromptModal.vue
│   ├── StatusPanel.vue        # 抓取状态与诊断面板（异步任务进度、抓取历史、测试/重探、清理防重复）
│   └── SettingsModal.vue      # 账号安全、运行时设置、外观、JSON 备份、API 令牌、服务器检测
├── i18n/                # 自研轻量 i18n（无外部依赖）
│   ├── index.js               # 响应式 locale、t() 插值/复数/回退、HTML lang 与持久化
│   └── locales/               # zh-CN.js / en-US.js
├── composables/         # 组合式逻辑
│   ├── useToast.js            # Toast 队列 + Promise 风格确认框
│   ├── useTheme.js            # 亮色 / 暗色 / 跟随系统
│   ├── useAppearance.js       # 强调色与列表密度
│   ├── useFetchJob.js         # 异步刷新任务：启动、SSE 实时进度、轮询兜底、失败重试
│   ├── useUiState.js          # 界面偏好与滚动位置持久化
│   └── useKeyboard.js         # 键盘快捷键
├── utils/
│   ├── format.js             # 时间/文本格式化、无 Referer 跳转、外链协议白名单
│   ├── requestGate.js        # 请求序号 + AbortController，只接受最新响应
│   ├── optimistic.js         # 乐观更新与失败回滚
│   ├── prefs.js              # 界面偏好默认值与严格校验
│   ├── settingsValidation.js # 设置表单边界校验
│   └── focus.js              # 弹窗焦点圈定与恢复
├── views/               # Login / Dashboard（编排层）
├── api/index.js         # Axios 实例与接口封装
├── router/index.js
└── test/                # vitest 测试初始化（组件/工具单测与源码同目录 *.test.js）
```

设计要点：

- **状态集中在 `views/Dashboard.vue`**，子组件只负责展示与事件上抛，不引入额外状态管理库
- **异步刷新进度**：`POST /api/fetch` 启动任务后 `useFetchJob` 订阅 SSE 推送实时进度，连接断开或初始失败时回退轮询任务接口；
  任务结束后刷新文章/侧边栏；失败项可通过任务面板重试
- **外观**：`useAppearance` 把强调色写入 `<html data-accent>`，密度写入 `<html data-density>`；
  `style.css` 用 CSS 变量与紧凑密度覆盖规则实现，无需重装组件
- **搜索**：支持 `is:` / `feed:` / `folder:` / `after:` / `before:` 与引号短语；命中 `is:` 时前端同时发送 `read_status=all`，
  避免默认未读筛选与语法条件冲突；FTS 不可用或词短于 3 字符时后端自动回退 LIKE
- **文章多选与撤销**：批量、全部已读与此篇以上操作返回 60 秒撤销令牌，前端用带操作按钮的 Toast 调用撤销接口
- **智能列表**：保存筛选落在后端数据库，侧边栏点击恢复关键词、状态、排序、视图、分页与订阅/分组范围
- **规则与忽略**：忽略的文章仍入库但不进入列表与计数；规则高亮在卡片上显示标签，删除规则时后端撤销其效果
- **界面文案统一走 i18n**：组件模板用 `$t(key)`，脚本用 `t(key, params)`，不要硬编码可见文案；
  中英文字典缺一不可，`pnpm i18n:check` 会校验 key 对齐、占位符、复数形式与未使用 key
- **i18n 约定**：语言保存在 `localStorage.rss_locale`（默认 `zh-CN`），切换时同步 `<html lang>`；
  插值写成 `{name}`；英文复数用同名字典项下的 `one` / `other` 子项（按 `params.count` 选择，中文可直接用字符串）；
  缺失 key 回退中文。新增语言只需复制一份字典文件，在 `i18n/index.js` 注册并补充 `SUPPORTED_LOCALES`
- **后端只返回稳定 key**：接口提示用 `message_key` + `message_params`，`message` 仅作兼容；
  设置页的保留期预设、清理范围与并发建议依据由前端按 `days` / `value` / `recommend_reason_items` 生成；
  抓取错误详情（`last_error`）保留原始文本，不参与翻译
- 界面偏好（视图、排序、筛选、页码、选中集合）与每个列表的滚动位置写入 `localStorage`，刷新后恢复现场
- 文章卡片由容器 + 独立链接区 + 操作按钮组成：合法外链用 `<a target="_blank" rel="noreferrer noopener">`，
  避免 `<a>` 嵌套 `<button>`；非法/空链接不渲染可点击的 `<a>`；前端 `openExternal` 也做 `http/https` 白名单，
  不向目标站点发送 Referer
- 图标通过 npm `@phosphor-icons/web` 本地打包（只保留 woff2 字体），不依赖外部 CDN，离线可用
- 列表请求用 `requestGate` 只接受最新响应，乐观更新失败会回滚阅读状态与计数；`pnpm test` 用 vitest + jsdom 覆盖关键交互与工具函数
- 所有交互反馈走 Toast / 确认弹窗，不再使用原生 `alert()` / `confirm()`
- 移动端整体高度用 `100dvh`（`style.css` 的 `.app-viewport`，回退 `100vh`），避免手机浏览器地址栏
  让 `100vh` 超出可视区域、侧边栏抽屉底部被遮挡；侧边栏再加 `env(safe-area-inset-bottom)` 避开 Home 指示条
- 侧边栏计数由 `Dashboard.vue` 每 30 秒轮询 `GET /api/overview`（一次返回 feeds + folders）同步（`document.hidden` 时暂停），
  只更新计数、不重载文章列表，避免打断阅读；分组未读数直接由订阅未读数求和，阅读/标记已读后立即生效
- 按源分组视图支持「加载更多」：首次请求 `page=1&size=300`，追加后续 offset 页，筛选变化/刷新时重置
- 订阅行固定 32px 高，编辑/删除按钮用 `invisible → group-hover:visible` 常驻占位，hover 不改变行高与标题宽度
- 侧边栏订阅搜索在客户端过滤 `display_title` / `custom_title` / `title` / `url`，不额外请求后端；
  搜索期间自动展开命中分组并禁用拖拽，避免在过滤结果里重排出错
- 下拉选择器统一走 `BaseDropdown.vue`，操作类菜单（订阅管理 / 分组管理）统一走 `BaseActionMenu.vue`：
  菜单 Teleport 到 `body` 并用 `fixed` 定位，避免被 header / 侧边栏滚动容器裁切；Esc 只关闭菜单、不连带关闭外层弹窗
- 深色样式不要写成 `:global(.dark) .foo`：Vue scoped 转换会丢掉 `.foo`，只把规则落到 `<html>` 上；
  直接写 `.dark .foo` 即可（输入框深色适配就依赖这一点）

## 时序图

```mermaid
sequenceDiagram
    participant U as 前端 (Vue)
    participant A as 后端 (Gin)
    participant D as 数据库 (SQLite)
    participant R as 外部站点

    rect rgb(240, 240, 240)
    Note over U, A: 身份验证
    U->>A: POST /api/login (credentials)
    A->>A: 限流检查 → 校验密码哈希 → 签发 Token
    A-->>U: 200 (Token + 默认凭据标记) / 400 / 429
    end

    rect rgb(220, 240, 255)
    Note over U, R: 添加订阅（含自动发现）
    U->>A: POST /api/feeds (URL + Token)
    A->>R: 探测：直连 feed → 页面 link 标签 → 常见路径
    R-->>A: 命中 RSS/Atom
    A->>D: 写入 feeds
    A->>R: 首次抓取
    A->>D: 写入 articles（首屏标记为已读）
    A-->>U: 200 (最终链接 + 标题 + 新增数)
    end

    rect rgb(230, 255, 230)
    Note over U, D: 阅读与整理
    U->>A: GET /api/articles (筛选/搜索/排序/分页)
    A-->>U: 文章列表（含订阅源标题）
    U->>A: PATCH /api/articles/:id/read
    A->>D: is_read = true, unread_count -= 1
    U->>A: PATCH /api/articles/:id/star
    A->>D: is_starred = true
    U->>A: POST /api/feeds/reorder (拖拽排序)
    A->>D: 批量写入 folder_id / sort_order
    U->>A: POST /api/articles/batch (批量标记) / POST /api/articles/undo (撤销)
    A->>D: 事务更新字段并校准 unread_count
    U->>U: rel="noreferrer" 打开原文（不带 Referer）
    end

    rect rgb(255, 245, 235)
    Note over A, D: 定时维护
    A->>D: 每分钟检查到期订阅，按优先级/每源间隔并发抓取（跳过暂停、退避、墓碑与超期条目）
    A->>D: 抓取入库时应用规则（已读/收藏/忽略/高亮）并记录抓取历史
    U->>A: GET /api/fetch/jobs/:id/events（SSE 进度）
    A->>D: 定时清理按每订阅保留策略删除超期文章（收藏保留，写入墓碑）
    U->>A: PUT /api/settings（保留策略 / 并发 / 抓取间隔）
    U->>A: POST /api/backup/import（恢复前自动快照）
    end
```
