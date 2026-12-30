# 更新日志 · Changelog

本文件按版本倒序记录每次发布的内容。中文版在前，英文版紧随其后；本次发布没有内容的分区整块省略。

版本号遵循 [SemVer](https://semver.org/lang/zh-CN/)，并与 `package.json` 的 `version` 一致；日期使用 `YYYY-MM-DD`。

## [0.2.1] - 2026-12-30

#### 新增功能

- 设置页支持修改管理员用户名与密码，密码以 bcrypt 哈希保存；使用默认账号密码登录时会自动提醒修改。
- 支持「退出所有设备」：登录令牌携带会话版本，修改密码或退出后旧令牌立即失效，修改账号后自动换发新令牌。
- 新增可配置的 SSRF 防护：`ALLOW_PRIVATE_NETWORKS=false` 时在链接校验、DNS 解析与重定向阶段拒绝私有/本地地址；OPML 导入限制 2MB 并跳过非法订阅。
- 新增分级日志、按大小/数量/天数轮转的日志文件与访问日志，支持 `LOG_LEVEL`、`LOG_FILE` 等配置；日志文件不可写时自动降级为仅输出 stdout。
- 文章列表新增服务端生成的纯文本摘要 `summary`（可用 `include_description` 获取完整摘要），并新增 `/api/health` 健康检查与 `/api/overview` 概览接口。
- 抓取新增失败指数退避（15 分钟起、上限 24 小时，并尊重 `Retry-After`）与 `ETag`/`Last-Modified` 条件请求。
- 新增弹窗焦点管理（打开时聚焦、Tab 循环、关闭后恢复焦点并锁定背景滚动），补全操作按钮的无障碍标签；图标改为本地打包的 Phosphor 资源，支持离线使用。
- 抓取改为异步任务并实时推送进度：新增任务启动/历史/重试与 SSE 进度流接口（前端断线自动轮询兜底），调度器每分钟检查到期订阅；支持单订阅暂停、自定义抓取间隔与优先级、保留天数覆盖、连续失败自动暂停。
- 新增规则引擎：按订阅源、关键词或作者自动将新文章标记已读、收藏、隐藏（仍入库但列表与未读计数排除）或加上彩色高亮标签；规则可管理并应用到已有文章。
- 搜索升级为 SQLite FTS5 全文检索（中文 trigram），支持 `is:`、`feed:`、`folder:`、`after:`、`before:` 与引号短语，短词或索引不可用时自动回退 `LIKE`。
- 文章支持多选批量标记已读/未读/收藏，新增「标记此篇及以上为已读」与 60 秒内撤销批量操作；保存的筛选可作为智能列表存入后端数据库。
- OPML 导入支持预览、选择性导入与自动发现开关，并可选择首次抓取策略（后台 / 不抓取 / 同步）。
- 诊断增强：记录每次抓取的 HTTP 状态、耗时与重定向链，支持单订阅诊断、URL 测试、重新探测替代链接与重置失败状态。
- 新增完整 JSON 备份导出与覆盖恢复（恢复前自动生成数据库快照，保留当前账号与 API 令牌），以及只读/可触发刷新的 API 令牌。
- 新增外观设置（多套强调色与紧凑列表密度）、快捷键帮助弹窗与 Toast 撤销按钮。
- 文章新增作者字段，搜索、筛选与清理均支持忽略规则文章与每订阅保留策略。

#### 体验优化

- 文章列表、概览与状态轮询会取消过期请求，只接受最新响应；已读/收藏采用乐观更新，失败自动回滚。
- 设置表单严格校验保留天数、并发数与抓取间隔，本地偏好加载校验失败时自动回落到默认值。
- 文章卡片展示服务端摘要并限制可点击链接协议，按订阅源分组视图支持「加载更多」，状态面板显示抓取中、最终地址与退避时间。
- 订阅编辑合并为一次 PUT 请求，可同时修改自定义标题、URL 与分组；手动清理支持 `vacuum=true` 回收磁盘空间，定时清理不再自动 VACUUM。
- 时间字段统一按 UTC 存储并在启动时迁移（迁移前自动备份），文章筛选与排序使用统一时区并补齐查询索引。
- 文章批量写入、已读/未读操作与未读计数更新改为事务处理，非首次同步才累加未读，定时任务会校准未读计数。
- 移动端允许页面缩放，移除 `maximum-scale` 与 `user-scalable` 限制；暗色主题同步适配图标与下拉菜单。
- 手动清理默认按每订阅保留策略执行，显式传入参数时仍可整体覆盖；订阅与分组删除会同步清理抓取历史与绑定规则。
- 设置面板整合外观、完整备份与 API 令牌管理；状态面板展示异步任务进度、每源诊断与抓取历史。

#### 问题修复

- 修复文章链接可能不是 http/https 的问题：入库时只保留合法链接，前端按协议白名单渲染。
- 修复失败订阅源重复抓取与结果互相覆盖的问题：全量抓取互斥，同一订阅的并发抓取会合并。
- 修复 JWT 校验不足的问题：鉴权固定使用 HS256，并要求令牌带有有效有效期。
- 修复多个弹窗同时打开时下拉菜单 ID 重复的问题，并补充确认弹窗默认聚焦取消按钮与 Escape 关闭。

#### 其他变更

- 构建时注入版本号与提交号，Docker 健康检查改用无需鉴权的 `/api/health`。
- 补充前后端单元测试（覆盖弹窗焦点、下拉菜单、Toast、外链协议白名单、请求竞态、偏好与设置校验、乐观更新回滚、异步任务与 SSE、规则、FTS 与搜索语法、备份恢复、API 令牌权限、外观与撤销 Toast 等），并适配 E2E 选择器。
- 新增 `.env.example` 配置模板与 MIT 许可证，同步更新 README 与 API/后端/设计文档，忽略本地 `.env` 文件。
- 同步 API、设计、后端文档与中英文 README。

### English

#### Added

- You can now change the admin username and password in Settings; passwords are stored as bcrypt hashes, and logging in with the default credentials prompts you to change them.
- Added "log out of all devices": tokens carry a session version, so old tokens stop working immediately after a password change or logout, and a new token is returned after changing account settings.
- Added configurable SSRF protection: with `ALLOW_PRIVATE_NETWORKS=false`, private and local addresses are rejected during URL validation, DNS resolution, and redirects; OPML imports are limited to 2MB and skip invalid feeds.
- Added leveled logging, size/count/age-rotated log files, and access logs, configurable via `LOG_LEVEL`, `LOG_FILE`, and related settings; if the log file is not writable, logging falls back to stdout only.
- The article list now returns a server-generated plain-text `summary` (pass `include_description` for the full description), and new `/api/health` and `/api/overview` endpoints are available.
- Fetching now uses exponential backoff on failures (starting at 15 minutes, capped at 24 hours, and honoring `Retry-After`) and `ETag`/`Last-Modified` conditional requests.
- Added modal focus management (focus on open, Tab trapping, focus restore on close, and background scroll lock) with accessible labels for action buttons; icons now use locally bundled Phosphor assets for offline use.
- Fetching now runs as asynchronous jobs with live progress: endpoints for starting jobs, history, retries, and an SSE progress stream (the frontend falls back to polling when disconnected), and the scheduler checks due feeds every minute. Feeds can be paused, given custom intervals and priorities, per-feed retention overrides, and automatic pause after repeated failures.
- Added a rules engine that can automatically mark read, star, hide (still stored but excluded from lists and unread counts), or highlight new articles with a colored label based on feed, keyword, or author; rules can be managed and applied to existing articles.
- Search now uses SQLite FTS5 (with trigram tokenization for Chinese) and supports `is:`, `feed:`, `folder:`, `after:`, `before:`, and quoted phrases, falling back to `LIKE` for short tokens or when FTS is unavailable.
- Articles support multi-select batch read/unread/star/unstar, "mark this and above read", and 60-second undo for batch actions; saved filters can be stored as smart lists in the backend database.
- OPML import now supports preview, selective import, an auto-discover option, and a first-fetch mode (background / none / sync).
- Enhanced diagnostics record HTTP status, duration, and redirect chains for each fetch, with per-feed diagnostics, URL testing, replacement-link re-probing, and failure reset.
- Added full JSON backup export and overwrite restore (with an automatic database snapshot before restoring and current account/API tokens preserved), plus read-only and refresh-capable API tokens.
- Added appearance settings (multiple accent colors and compact list density), a keyboard shortcuts help dialog, and undo action buttons in toasts.
- Articles now include an author field; search, filtering, and cleanup respect ignored articles and per-feed retention policies.

#### Improved

- Article list, overview, and status polling cancel stale requests and only accept the latest response; read/star toggles use optimistic updates and roll back on failure.
- Settings forms strictly validate retention days, fetch concurrency, and fetch interval, and locally stored preferences fall back to defaults when validation fails.
- Article cards show the server-generated summary and restrict clickable link protocols, the grouped-by-feed view supports "Load more", and the status panel shows in-progress fetches, final URLs, and backoff times.
- Feed editing now uses a single PUT request to change the custom title, URL, and folder at once; manual cleanup supports `vacuum=true` to reclaim disk space, and scheduled cleanup no longer runs VACUUM automatically.
- Timestamps are stored consistently in UTC and migrated on startup (with an automatic backup beforehand); article filtering and sorting use the same time zone, with additional query indexes.
- Article batch writes, read/unread actions, and unread count updates now run in transactions; unread counts are only incremented after the first sync and are recalibrated by the scheduled task.
- Mobile pages can now be zoomed (the `maximum-scale` and `user-scalable` restrictions were removed), and the dark theme now adapts icons and dropdowns.
- Manual cleanup now follows per-feed retention policies by default while explicit parameters still override them; deleting feeds or folders also cleans up fetch history and bound rules.
- The Settings dialog consolidates appearance, full backup, and API token management; the Status panel shows async job progress, per-feed diagnostics, and fetch history.

#### Fixed

- Fixed article links that could use protocols other than http/https: only valid links are stored, and the frontend renders links only from an allowlist of protocols.
- Fixed duplicate fetches of failing feeds and overwriting results: full fetches are mutually exclusive, and concurrent fetches of the same feed are coalesced.
- Fixed insufficient JWT validation: authentication now requires HS256 and a valid expiration.
- Fixed duplicate dropdown IDs when multiple modals are open, and confirmation modals now focus Cancel by default and close with Escape.

#### Other changes

- Builds now inject the version and commit, and the Docker health check uses the unauthenticated `/api/health` endpoint.
- Added frontend and backend unit tests (including modal focus, dropdowns, toasts, link allowlists, request races, preference and settings validation, optimistic-update rollback, async jobs and SSE, rules, FTS and search syntax, backup restore, API token permissions, appearance, and undo toasts) and updated E2E selectors.
- Added an `.env.example` template and the MIT license, synced the README and API/backend/design docs, and ignored local `.env` files.
- Synced the API, design, and backend docs along with the Chinese and English READMEs.

## [0.2.0] - 2026-12-27

#### 新增功能

- 新增简体中文 / English 界面切换，覆盖登录页、设置与顶栏，并记住语言偏好。
- 抓取前自动修复常见 RSS/Atom XML 语法错误（裸 `&`、HTML 命名实体、非法控制字符、未加引号属性和未闭合标签/CDATA），修复成功后记录日志，仍无法解析时保留原始错误信息。

#### 体验优化

- 后端接口返回稳定的 `message_key` 与参数，设置建议改为结构化数据，界面错误提示可随语言切换。

#### 问题修复

- 升级前后端依赖修复安全漏洞。

#### 其他变更

- 同步 0.2.0 功能文档与接口约定，补充语言切换与偏好持久化的 E2E 断言。
- 前端版本号升至 0.2.0，并显式允许 esbuild 构建脚本以保证 CI 冻结安装可复现。

### English

#### Added

- Added Simplified Chinese / English UI switching across the login page, settings, and header, with the language preference remembered.
- Automatically repair common RSS/Atom XML syntax errors before parsing (bare `&`, HTML named entities, illegal control characters, unquoted attributes, and unclosed tags/CDATA); successful repairs are logged, and the original error is preserved when parsing still fails.

#### Improved

- Backend responses now expose stable `message_key` values with parameters, settings recommendations are structured, and error messages in the UI follow the selected language.

#### Fixed

- Upgraded frontend and backend dependencies to fix security vulnerabilities.

#### Other changes

- Synced 0.2.0 feature documentation and API conventions, and added E2E assertions for language switching and preference persistence.
- Bumped the frontend version to 0.2.0 and explicitly allowed esbuild build scripts for reproducible frozen installs in CI.

## [0.1.16] - 2026-12-21

#### 体验优化

- 暗色主题改用中性色系，设置输入框与滚动条同步适配。

#### 其他变更

- 发布流程支持推送 Docker Hub 与 GHCR 双仓库多架构镜像，并在镜像与二进制都完成后创建 GitHub Release；新增 Dockerfile、docker-compose 与 .dockerignore，容器以非 root 运行并持久化 `/data`。
- 重写中英文 README，README.md 作为英文主文档并新增中文版本 README.zh-CN.md。
- 补充移动端订阅操作按钮的 E2E 回归断言。

### English

#### Improved

- Switched the dark theme to neutral colors and adapted settings inputs and scrollbars to match.

#### Other changes

- Releases now publish multi-architecture Docker images to both Docker Hub and GHCR, and create the GitHub Release only after both images and binaries are ready; added Dockerfile, docker-compose, and .dockerignore, with containers running as non-root and persisting data in `/data`.
- Rewrote the README in English as the main document and added a Chinese version (README.zh-CN.md).
- Added E2E regression assertions for mobile feed action buttons.

## [0.1.15] - 2026-11-04

#### 体验优化

- 文章列表改用游标分页并显示当前页码，翻页位置随偏好持久化，筛选条件变化或页码失效时自动回到第一页；接口保留 `page` 参数作为兼容兜底。

#### 问题修复

- 修复「仅未读」下边读边翻页会跳过文章、后台新增文章会导致重复的问题。
- 修复时间范围筛选因时区处理导致整体偏移 8 小时的问题。
- 修复相同发布时间文章排序不稳定，以及总数正好为页大小整数倍时多出空白页的问题。

#### 其他变更

- 补充游标分页 E2E 断言，同步更新 API 与设计文档。

### English

#### Improved

- Switched the article list to cursor pagination with a visible page number; the current page persists with preferences and falls back to the first page when filters change or the page becomes invalid, while the `page` parameter remains supported for compatibility.

#### Fixed

- Fixed articles being skipped while reading and paging under the unread-only filter, and duplicates caused by newly fetched articles arriving in the background.
- Fixed time-range filtering being offset by 8 hours because of time zone handling.
- Fixed unstable ordering for articles with the same publish time and an extra blank page when the total is an exact multiple of the page size.

#### Other changes

- Added E2E assertions for cursor pagination and updated the API and design docs.

## [0.1.14] - 2026-10-31

#### 新增功能

- 侧边栏支持按昵称、原标题或网址实时搜索订阅源，搜索时自动展开命中分组，多选/全选只作用于过滤结果。
- 新增统一的自绘下拉菜单，替换排序、时间范围、批量移动分组和编辑订阅中的原生下拉框。

#### 问题修复

- 修复设置面板输入框在深色模式下样式失效的问题。

#### 其他变更

- 补充 E2E 断言与截图，同步更新文档。

### English

#### Added

- Added real-time feed search in the sidebar by custom title, original title, or URL; matching folders expand automatically and select-all only applies to filtered results.
- Replaced native selects for sorting, time range, batch move, and feed editing with a unified custom dropdown.

#### Fixed

- Fixed settings inputs losing their styles in dark mode.

#### Other changes

- Added E2E assertions and screenshots and synced the documentation.

## [0.1.13] - 2026-10-23

#### 体验优化

- 侧边栏每 30 秒自动同步未读计数（页面隐藏时暂停），分组未读数由订阅未读求和并在阅读或标记已读后立即更新。

#### 问题修复

- 修复侧边栏订阅行鼠标悬停时行高与标题宽度跳动的问题。

#### 其他变更

- 同步更新 README 与设计文档。

### English

#### Improved

- The sidebar now syncs unread counts every 30 seconds (paused while the page is hidden), and folder unread counts are summed from their feeds and update immediately after reading or marking articles.

#### Fixed

- Fixed sidebar feed rows jumping in height and title width on hover.

#### Other changes

- Synced the README and design documentation.

## [0.1.12] - 2026-09-27

#### 新增功能

- 新增运行时设置与设置面板，可调整文章保留天数与范围、抓取并发数（提供服务器检测与建议值）和抓取间隔，修改后立即生效并持久化。
- 清理文章时记录删除墓碑，被清理的文章不会在后续抓取中重新出现并变为未读。

#### 体验优化

- 抓取并发上限从 10 提升到 32，HTTP 连接池随并发数调整；修改抓取间隔后立即重排定时任务。
- 状态面板展示保留范围并提供「修改设置」入口。

#### 问题修复

- 修复重建文章表时旧索引名冲突导致迁移失败的问题。
- 修复文章被清空后误判为首次同步，导致新文章被标记为已读的问题。
- 修复移动端侧边栏底部内容被浏览器地址栏遮挡的问题，使用 `100dvh` 并适配安全区。

#### 其他变更

- 发布包补齐 `favicon.svg`，并在构建与归档阶段校验归档内容。
- 扩充 E2E 断言，同步更新文档。

### English

#### Added

- Added runtime settings and a settings panel for article retention days and scope, fetch concurrency (with server detection and recommendations), and fetch interval; changes take effect immediately and persist across restarts.
- Cleaned-up articles now leave tombstones, so they do not reappear as unread on later fetches.

#### Improved

- Raised the fetch concurrency limit from 10 to 32, scale the HTTP connection pool with concurrency, and reschedule the fetch cron immediately when the interval changes.
- The status panel now shows the retention scope and links to settings.

#### Fixed

- Fixed a migration failure caused by an old index-name conflict when rebuilding the articles table.
- Fixed newly fetched articles being marked read after all articles were cleaned up because the feed was misidentified as syncing for the first time.
- Fixed the bottom of the mobile sidebar being covered by the browser address bar by using `100dvh` and safe-area insets.

#### Other changes

- Included `favicon.svg` in release packages and validated archive contents during build and packaging.
- Expanded E2E assertions and synced the documentation.

## [0.1.11] - 2026-09-26

#### 新增功能

- 新增订阅分组（文件夹）管理与拖拽排序，OPML 导入导出会保留分组层级。
- 添加订阅时自动发现真实 RSS/Atom 地址（解析页面 `link` 标签并探测常见路径）。
- 新增批量操作（删除、标记已读、刷新、移动分组）与抓取状态诊断面板。
- 新增历史文章自动清理（按保留天数清理已读文章，未读与收藏保留）以及登录失败限流。
- 前端新增关键词搜索、收藏、排序与时间范围筛选、按订阅源分组视图与三种列表视图。
- 新增暗色模式（亮色/暗色/跟随系统）、键盘快捷键、筛选偏好与滚动位置本地记忆，以及加载骨架屏。

#### 体验优化

- 抓取改为并发执行并加入失败重试退避，失效订阅会记录最近错误与抓取耗时。
- 自定义标题支持重命名并在展示时优先使用。
- 统一使用 Toast 与确认弹窗替代浏览器原生弹窗，文章跳转改为不泄露 Referer 的真实链接。
- SQLite 启用 WAL 与 `busy_timeout`，降低并发读写冲突。

#### 问题修复

- 修复不同订阅源中相同 GUID 的文章互相覆盖的问题，改为（订阅源, GUID）复合唯一索引，并在迁移前自动备份数据库。
- 修复分页总页数多算一页导致出现空白页的问题。
- 修复移动端侧边栏未脱离文档流，导致主内容被挤出屏幕的问题。

#### 其他变更

- 重写 README 与设计文档，新增完整的 API 文档。
- 归档 E2E 回归脚本并新增开发指南 AGENTS.md，同时新增 favicon。

### English

#### Added

- Added feed folders with folder management and drag-and-drop sorting; OPML import and export preserve folder membership.
- Adding a feed now auto-discovers the real RSS/Atom URL by reading page `link` tags and probing common paths.
- Added batch operations (delete, mark read, refresh, move to folder) and a fetch status diagnostics panel.
- Added automatic cleanup of old read articles by retention days (unread and starred articles are kept) and login rate limiting.
- Added keyword search, starring, sorting and time-range filters, a grouped-by-feed view, and three list views.
- Added dark mode (light/dark/system), keyboard shortcuts, locally remembered filter preferences and scroll positions, and loading skeletons.

#### Improved

- Fetching now runs concurrently with retry backoff, and failing feeds record their latest error and fetch duration.
- Custom feed titles can be renamed and take precedence when displayed.
- Replaced browser `alert`/`confirm` dialogs with toasts and confirmation modals; article cards now open external links without leaking a Referer.
- Enabled SQLite WAL mode and `busy_timeout` to reduce concurrent read/write conflicts.

#### Fixed

- Fixed articles with the same GUID in different feeds overwriting each other by switching to a composite `(feed_id, guid)` unique index and backing up the database before migration.
- Fixed pagination showing an extra blank page because the total page count was off by one.
- Fixed the mobile sidebar not being removed from the document flow, which pushed the main content off screen.

#### Other changes

- Rewrote the README and design docs and added complete API documentation.
- Archived E2E regression scripts, added the AGENTS development guide, and added a favicon.

## [0.1.10] - 2026-07-05

#### 新增功能

- 支持一键将全部未读文章标记为已读。

### English

#### Added

- Added one-click marking of all unread articles as read.

## [0.1.9] - 2026-06-04

#### 问题修复

- 修复订阅源失败计数与自动扫描的并发问题，并调整请求头以提升部分订阅源的抓取成功率。

### English

#### Fixed

- Fixed concurrency issues between feed failure counting and automatic fallback scanning, and tuned request headers to improve fetch success for some feeds.

## [0.1.8] - 2026-06-03

#### 体验优化

- 更新 RSS 请求头（更接近浏览器的 User-Agent、Accept-Language 等），提升与订阅源服务器的兼容性。

### English

#### Improved

- Updated RSS request headers (a more browser-like User-Agent, Accept-Language, and related headers) for better compatibility with feed servers.

## [0.1.7] - 2026-05-31

#### 新增功能

- 订阅源失效时自动探测常见 RSS 路径寻找替代链接并在界面提示，支持一键替换（同时重置失败状态）或忽略提示。

### English

#### Added

- When a feed fails, common RSS paths are scanned for a replacement URL and a suggestion is shown in the UI; you can apply it with one click (resetting the failure state) or dismiss it.

## [0.1.6] - 2026-05-31

#### 新增功能

- 支持在界面编辑订阅源链接。

#### 体验优化

- 记录连续抓取失败次数，连续失败 5 次后标记订阅源失效并在列表中展示状态。

### English

#### Added

- Added feed URL editing in the UI.

#### Improved

- Consecutive fetch failures are tracked, and a feed is marked as failed after 5 failures with its status shown in the feed list.

## [0.1.5] - 2026-05-18

#### 新增功能

- 新增 OPML 导入与导出，支持批量迁移订阅源。

#### 体验优化

- 前端改用 Vue 3 + Vite + Tailwind CSS 工程并集成到后端发布包。
- RSS 抓取改用 HTTP 客户端，支持 `If-Modified-Since` 条件请求、连接池与超时，减少不必要的下载。
- 定时抓取间隔从每 30 分钟调整为每 8 小时，并改为串行抓取、每个订阅间隔 3 秒，降低对目标站点的压力。

#### 问题修复

- 修复 GUID 生成逻辑，提高文章去重准确性。

#### 其他变更

- 完善 README 与项目文档，更新 `.gitignore` 并清理临时设计文档。
- 发布流程增加前端构建步骤，发布包集成前端产物。

### English

#### Added

- Added OPML import and export for migrating feeds in bulk.

#### Improved

- Rebuilt the frontend as a Vue 3 + Vite + Tailwind CSS app and included its build output in the backend release package.
- RSS fetching now uses an HTTP client with `If-Modified-Since` conditional requests, connection pooling, and timeouts to avoid unnecessary downloads.
- Changed scheduled fetching from every 30 minutes to every 8 hours and made it serial with a 3-second gap between feeds to reduce load on target sites.

#### Fixed

- Fixed GUID generation to improve article deduplication accuracy.

#### Other changes

- Expanded the README and project docs, updated `.gitignore`, and removed temporary design docs.
- Added a frontend build step to the release workflow and bundled frontend assets with the release package.

## [0.1.4] - 2026-04-13

#### 其他变更

- 发布构建加入 `-ldflags="-s -w"` 以精简二进制体积，并默认使用 Gin Release 模式。

### English

#### Other changes

- Release builds now use `-ldflags="-s -w"` to reduce binary size and default to Gin release mode.

## [0.1.3] - 2026-01-05

#### 其他变更

- 修复发布工作流中的路径配置，构建产物与发布文件统一使用后端输出目录。

### English

#### Other changes

- Fixed path configuration in the release workflow so build artifacts and release files use the backend output directory.

## [0.1.2] - 2026-01-05

#### 其他变更

- 修复发布工作流，使后端构建在 `backend` 目录下执行。

### English

#### Other changes

- Fixed the release workflow to run the backend build from the `backend` directory.

## [0.1.1] - 2026-01-05

#### 其他变更

- 补充 README 的项目标题与标签发布命令说明。

### English

#### Other changes

- Added the project title and tag publishing instructions to the README.

## [0.1.0] - 2026-01-05

#### 新增功能

- 首个版本：提供登录认证、RSS 订阅管理、文章列表与已读/未读状态、手动抓取、单页 Web 界面与 SQLite 存储，并附带 GitHub Actions 自动构建发布流程。

### English

#### Added

- Initial release with login authentication, RSS feed management, an article list with read/unread state, manual fetching, a single-page web UI, SQLite storage, and an automated GitHub Actions build and release workflow.
