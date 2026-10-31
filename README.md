# RSS Tracker

自托管的 RSS 订阅跟踪器：订阅管理（分组 / 自动发现）、文章搜索与筛选、收藏、暗色模式、批量操作、抓取状态诊断、历史文章自动清理。

## 技术栈

| 层 | 技术 |
|---|---|
| **后端** | Go + Gin |
| **前端** | Vue 3 + Vue Router + Tailwind CSS |
| **数据库** | SQLite（纯 Go 驱动，无需 CGO，WAL 模式） |
| **认证** | JWT Token（含登录失败限流） |
| **RSS 解析** | gofeed |
| **包管理** | pnpm（前端） |

## 功能

### 订阅源
- 添加 / 删除 / 编辑订阅，支持**粘贴网站首页自动发现 RSS 地址**（页面声明的 feed、同目录常见路径、站点根常见路径）
- **订阅分组（文件夹）**：新建 / 重命名 / 删除 / 排序，侧边栏拖拽可跨分组移动与排序
- **自定义显示名称**：不会被后续抓取覆盖
- **侧边栏订阅搜索**：按显示昵称 / 原标题 / 订阅网址实时过滤，命中的分组自动展开，搜索时「全选」只作用于过滤结果
- **批量操作**：多选后批量标记已读 / 立即刷新 / 移动分组 / 删除
- OPML 导出与导入，**保留分组层级**
- 失效订阅自动探测替代链接，并给出「一键替换」

### 文章
- 分页列表，支持按订阅源 / 分组 / 已读状态 / 收藏 / 关键词 / 时间范围筛选与排序
- 关键词搜索（标题 + 摘要）
- **收藏（稍后读）**、标记已读 / 未读、全部已读（按当前筛选范围生效）
- 三种视图：卡片 / 紧凑 / 标题，可**按订阅源分组展示**
- 键盘快捷键：`j` `k` 上下移动、`Enter` / `o` 打开、`m` 切换已读、`s` 收藏、`g` / `G` 跳到首尾、`r` 刷新、`/` 聚焦搜索、`Esc` 关闭弹窗
- 跳转外站不带 Referer（不暴露本站地址）

### 运行与维护
- 定时抓取：并发抓取 + 失败重试退避（默认 4 并发、3 次尝试），失败的订阅会记录错误原因
- **抓取状态与诊断面板**：每个订阅的上次抓取时间、耗时、连续失败次数、错误详情、文章与未读统计
- **设置面板**（顶栏齿轮）：保留天数与范围、抓取并发数、抓取间隔都能在界面上改，改完立即生效、重启后保留
  - 保留期预设 7 天 / 30 天 / 3 个月 / 半年 / 1 年 / 不自动清理，也可自己填
  - 清理范围可选「仅已读」（未读与收藏保留）或「全部」（收藏仍保留）
  - 并发数按服务器 CPU 核心数与可用内存给出建议值（上限 32），可自己填
  - 抓取间隔支持 `30m` / `8h` / `@every 8h` / 标准 cron，改完无需重启
- **历史文章自动清理**：默认删除「已读且超过 30 天」的文章，未读与收藏永不删除。
  被清理的文章会记入删除记录，**下次更新不会被重新写回**（也不会重新变成未读）
- 暗色模式（亮色 / 暗色 / 跟随系统，支持 `prefers-color-scheme`），设置面板的输入框与自绘下拉菜单同样适配
- 排序 / 时间范围 / 移动分组 / 编辑订阅的下拉菜单为自绘样式，不使用浏览器默认 `select`，亮暗色表现一致
- 移动端适配：侧边栏抽屉按**动态视口高度**（`100dvh`）布局并避开刘海屏安全区，底部内容不会被地址栏遮住
- 侧边栏未读数**自动同步**：每 30 秒轮询一次（页面隐藏时暂停），后台定时抓取或其它窗口的已读操作无需手动刷新即可反映，阅读文章后分组未读也会立即更新
- 界面偏好（视图、排序、筛选、页码、滚动位置）本地记忆
- 刷新后回到原浏览位置

## 快速开始

### 环境要求

- Go 1.25+（项目 `go.mod` 声明 `go 1.25.5`）
- Node.js 18+（前端开发）
- pnpm（前端包管理）

### 启动后端

```bash
cd backend
go run main.go
```

服务启动在 `http://localhost:14080`。

### 前端开发

```bash
cd frontend
pnpm install
pnpm dev          # 开发服务器，API 代理到后端 14080 端口
pnpm build        # 构建产物输出到 ../backend/dist/
```

生产环境下，后端自动托管构建后的前端静态文件。

## 配置

通过环境变量或 `.env` 文件配置（`backend/.env`）：

| 变量 | 说明 | 默认值 |
|---|---|---|
| `RSS_USER` | 管理员用户名 | `admin` |
| `RSS_PASS` | 管理员密码 | `password` |
| `DB_PATH` | SQLite 数据库路径 | `./data/rss.db` |
| `JWT_SECRET` | JWT 签名密钥 | `default-secret-key` |
| `STATIC_PATH` | 前端静态文件目录 | `./dist` |
| `FETCH_INTERVAL` | 定时抓取间隔，支持 `8h`、`30m`、`@every 8h` | `8h` |
| `FETCH_CONCURRENCY` | 并发抓取的订阅源数量（1-32） | `4` |
| `ARTICLE_RETENTION_DAYS` | 历史文章保留天数，`0` 表示不自动清理 | `30` |
| `CLEANUP_INTERVAL_MINUTES` | 清理任务执行间隔（分钟） | `720` |
| `LOGIN_MAX_ATTEMPTS` | 同一 IP 连续登录失败次数上限，`0` 表示不限制 | `5` |
| `LOGIN_LOCK_MINUTES` | 触发上限后的锁定时长（分钟） | `15` |

> `FETCH_INTERVAL` / `FETCH_CONCURRENCY` / `ARTICLE_RETENTION_DAYS` 同时可以在界面「设置」里修改，
> 环境变量只作为**默认值**：改动会写进数据库，重启后依然生效。

## API 文档

完整接口说明（含请求 / 响应示例）见 [doc/api.md](doc/api.md)。

所有 API（除登录外）需要在请求头中带 Token：

```
Authorization: Bearer <token>
```

| 方法 | 路径 | 说明 |
|---|---|---|
| `POST` | `/api/login` | 登录，返回 JWT Token |
| `GET` | `/api/feeds` | 订阅列表（含分组、未读数、失败状态） |
| `POST` | `/api/feeds` | 添加订阅（自动发现真实 feed 地址） |
| `PUT` | `/api/feeds/:id` | 修改订阅链接 / 自定义标题 |
| `DELETE` | `/api/feeds/:id` | 删除订阅及其文章 |
| `POST` | `/api/feeds/batch` | 批量删除 / 已读 / 刷新 / 移动分组 |
| `POST` | `/api/feeds/reorder` | 保存拖拽后的顺序与分组 |
| `GET` | `/api/feeds/status` | 抓取状态与诊断数据 |
| `GET` | `/api/feeds/export` | 导出 OPML（保留分组） |
| `POST` | `/api/feeds/import` | 导入 OPML（multipart 上传） |
| `GET` | `/api/feeds/:id/suggest` | 获取自动探测到的替代链接 |
| `POST` | `/api/feeds/:id/apply-suggest` | 应用替代链接 |
| `GET` | `/api/folders` | 分组列表（含订阅数与未读数） |
| `POST` | `/api/folders` | 新建分组 |
| `PUT` | `/api/folders/:id` | 重命名 / 调整分组 |
| `DELETE` | `/api/folders/:id` | 删除分组（`?with_feeds=true` 连同订阅） |
| `POST` | `/api/folders/reorder` | 保存分组顺序 |
| `GET` | `/api/articles` | 文章列表（筛选 / 搜索 / 排序 / 分组） |
| `PATCH` | `/api/articles/:id/read` | 标记已读 |
| `PATCH` | `/api/articles/:id/unread` | 标记未读 |
| `PATCH` | `/api/articles/:id/star` | 收藏 |
| `PATCH` | `/api/articles/:id/unstar` | 取消收藏 |
| `POST` | `/api/articles/mark-all-read` | 按筛选范围全部标记已读 |
| `GET` | `/api/fetch` | 手动触发全部订阅更新（同步返回统计） |
| `POST` | `/api/maintenance/cleanup` | 手动清理历史文章（`?days=30&scope=read`） |
| `GET` | `/api/settings` | 读取运行时设置、取值范围与服务器检测信息 |
| `PUT` | `/api/settings` | 修改保留策略 / 并发数 / 抓取间隔 |

## 项目结构

```
RSSTracker/
├── backend/
│   ├── api/
│   │   ├── handler/       # 业务处理函数（handlers/articles/feeds/folders/opml）
│   │   └── middleware/    # 认证、CORS、登录限流
│   ├── config/            # 配置管理
│   ├── internal/
│   │   ├── database/      # 数据库模型、初始化与结构迁移
│   │   ├── service/       # 抓取、自动发现、清理
│   │   └── timer/         # 定时任务（抓取 + 清理）
│   ├── utils/             # JWT、日志工具
│   ├── dist/              # 前端构建产物（自动生成）
│   └── main.go
├── frontend/
│   ├── src/
│   │   ├── components/    # 侧边栏、文章列表、卡片、弹窗、Toast 等
│   │   ├── composables/   # Toast、主题、界面偏好、快捷键
│   │   ├── utils/         # 格式化与工具函数
│   │   ├── views/         # 页面组件
│   │   ├── router/        # 路由配置
│   │   └── api/           # Axios 实例与接口封装
│   ├── public/            # favicon 等静态资源
│   ├── index.html
│   └── vite.config.js
└── doc/
    ├── api.md             # 完整 API 文档
    ├── backend.md         # 后端架构说明
    └── design.md          # 设计文档
```

## 部署

### 构建并部署

```bash
# 构建前端
cd frontend && pnpm build

# 构建后端
cd ../backend && go build -o rss-tracker .

# 运行（确保 .env 文件在同目录）
./rss-tracker
```

### 使用 GitHub Actions

推送 tag 时会自动触发 CI 构建：

```bash
git tag v1.0.0
git push origin v1.0.0
```

## 注意事项

- 首次运行会自动创建数据库文件
- 建议修改默认的 `JWT_SECRET` 和管理员密码
- 前端静态文件默认从 `backend/dist/` 目录加载
- 从旧版本升级时会自动修复 `articles.guid` 全局唯一索引（改为 `(feed_id, guid)` 复合唯一索引），
  迁移前会在数据库同目录生成 `rss.db.bak-<时间戳>` 备份
- 首次添加订阅时，该订阅的历史文章会被标记为已读（避免一次性刷出大量未读）
- 站点没有订阅链接时会直接报错，不会保存无效订阅
