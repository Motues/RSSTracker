# RSS Tracker

自托管的 RSS 订阅跟踪器，支持用户认证、订阅管理、文章阅读状态跟踪、OPML 导入导出。

## 技术栈

| 层 | 技术 |
|---|---|
| **后端** | Go + Gin |
| **前端** | Vue 3 + Vue Router + Tailwind CSS |
| **数据库** | SQLite（纯 Go 驱动，无需 CGO） |
| **认证** | JWT Token |
| **RSS 解析** | gofeed |
| **包管理** | pnpm（前端） |

## 功能

- 添加 / 删除 RSS 订阅源
- 文章列表查看（分页、按订阅源筛选、已读/未读切换）
- 标记已读 / 未读
- 手动触发更新
- 定时自动抓取（默认 8 小时）
- OPML 批量导出 / 导入
- JWT 用户认证

## 快速开始

### 环境要求

- Go 1.19+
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

## API 文档

所有 API（除登录外）需要在请求头中带 Token：

```
Authorization: Bearer <token>
```

### 认证

| 方法 | 路径 | 说明 |
|---|---|---|
| `POST` | `/api/login` | 登录，返回 JWT Token |

### 订阅源管理

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/feeds` | 获取订阅列表 |
| `POST` | `/api/feeds` | 添加订阅源 |
| `DELETE` | `/api/feeds/:id` | 删除订阅源 |
| `GET` | `/api/feeds/export` | 导出 OPML |
| `POST` | `/api/feeds/import` | 导入 OPML（multipart 上传） |

### 文章管理

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/articles` | 获取文章列表（支持 `feed_id`、`read_status`、`page`、`size`） |
| `PATCH` | `/api/articles/:id/read` | 标记已读 |
| `PATCH` | `/api/articles/:id/unread` | 标记未读 |
| `GET` | `/api/fetch` | 手动触发全部订阅更新 |

## 项目结构

```
RSSTracker/
├── backend/
│   ├── api/
│   │   ├── handler/       # 业务处理函数
│   │   └── middleware/    # 认证、CORS 中间件
│   ├── config/            # 配置管理
│   ├── internal/
│   │   ├── database/      # 数据库模型和初始化
│   │   ├── service/       # RSS 抓取核心逻辑
│   │   └── timer/         # 定时任务
│   ├── utils/             # JWT、日志工具
│   ├── dist/              # 前端构建产物（自动生成）
│   ├── main.go
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── views/         # 页面组件
│   │   ├── router/        # 路由配置
│   │   ├── api/           # Axios 实例
│   │   ├── App.vue
│   │   └── main.js
│   ├── index.html
│   ├── vite.config.js
│   └── package.json
└── doc/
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
