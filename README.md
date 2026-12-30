# RSSTracker

[![Release](https://img.shields.io/github/v/release/Motues/RSSTracker)](https://github.com/Motues/RSSTracker/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/motues/rsstracker)](https://hub.docker.com/r/motues/rsstracker)
[![GHCR](https://img.shields.io/badge/GHCR-ghcr.io%2Fmotues%2Frsstracker-2496ED)](https://github.com/Motues/RSSTracker/pkgs/container/rsstracker)

**一个单二进制的个人自托管 RSS 订阅跟踪器。** 把订阅按分组整理好，用筛选和搜索快速浏览与处理文章，剩下的清理工作交给 RSSTracker 自动完成。所有数据都在一个 SQLite 文件里——不需要外部数据库、缓存服务，也不需要 Node.js 运行时。

**简体中文** · [English](README.md)

## 为什么选择 RSSTracker

- **粘贴网址就能订阅。** 添加网站地址后会自动发现真正的 feed 地址，不用自己翻网页找 RSS 链接。
- **分组与灵活管理。** 支持分组、拖拽排序与跨分组移动、侧边栏订阅搜索、自定义显示名称（不会被抓取覆盖），以及批量标记已读 / 刷新 / 移动分组 / 删除。OPML 导入导出保留分组，导入前支持预览并选择要导入的项。
- **顺畅的文章处理。** 可按订阅源、分组、已读状态、收藏、关键词或时间范围筛选；收藏稍后读、标记已读 / 未读；支持文章多选批量已读 / 未读 / 收藏并一键撤销、标记此篇以上已读、把当前筛选保存为智能列表，以及卡片 / 紧凑 / 标题三种视图、按订阅源分组展示和键盘快捷键（按 `?` 查看列表）。
- **强大的搜索。** 基于 SQLite FTS5 对标题与摘要做全文检索，支持搜索语法：`is:unread`、`is:read`、`is:starred`、`is:unstarred`、`feed:`、`folder:`、`after:`、`before:` 与引号短语。
- **规则自动整理。** 按订阅源、关键词、作者自动把新文章标记已读、收藏、隐藏（仍入库但列表与计数中过滤）或加上彩色高亮标签；规则也可手动应用到已有文章。
- **实时刷新进度。** 异步触发刷新并通过 SSE 查看每个订阅的进度（断线自动轮询兜底），包括新增 / 忽略数量与跳过原因；可在任务面板重试失败订阅。
- **单订阅精细控制。** 可暂停自动抓取、设置独立抓取间隔与优先级、覆盖保留天数（或永不自动清理），以及连续失败后自动暂停。
- **抓取状态一目了然。** 诊断面板展示每个订阅的上次抓取时间、耗时、失败次数、错误详情、HTTP 状态、重定向链与抓取历史；支持测试当前 URL、重新探测替代链接、一键重置失败状态。
- **RSS 语法错误自动修复。** 遇到常见的 XML 语法问题（裸 `&`、HTML 命名实体、非法控制字符、未加引号的属性、未闭合的标签或 CDATA 等）时会先尝试自动修复再解析，确实无法修复才记入诊断错误。
- **自动清理不复活。** 定时清理旧文章（默认清理 30 天前已读的文章，未读与收藏默认保留），支持每个订阅覆盖保留天数。清理过的文章会被记住，下次抓取不会重新变成未读。
- **设置改完立即生效。** 保留策略、抓取并发数和抓取间隔都可以在设置面板中修改，存入数据库并在重启后保留；环境变量只是默认值。
- **账号密码与会话可控。** 管理员用户名和密码可以在设置面板中修改，密码以加盐哈希保存并优先于环境变量默认值；修改凭据或点击「退出所有设备」会立即让旧登录 Token 失效；使用默认账号密码（`admin` / `password`）登录时会自动提醒修改。
- **备份恢复与自动化。** 支持导出 / 恢复完整 JSON 备份（恢复前自动生成当前数据库快照），并可创建分区权限的 API 令牌供脚本调用——只读或允许触发刷新。
- **默认保护隐私。** 文章直接跳转到原网站阅读，外部链接不发送 Referer。
- **中英文界面。** 登录页、设置弹窗和顶栏都可切换简体中文 / English，界面与接口提示立即切换，语言偏好保存在浏览器中。
- **每一块屏幕都好用。** 支持亮色 / 暗色 / 跟随系统主题，并可选择强调色与列表密度；移动端抽屉侧边栏，界面偏好与滚动位置本地记忆，操作反馈统一使用 Toast（含撤销操作）。
- **部署简单。** 一个 Go 二进制、一个 SQLite 数据库、多架构 Docker 镜像，以及 Linux / Windows 原生压缩包。

## 快速开始

### Docker Compose（推荐）

```bash
git clone https://github.com/Motues/RSSTracker.git
cd RSSTracker
# 先在 docker-compose.yml 的 environment 中修改 RSS_USER、RSS_PASS 和 JWT_SECRET
docker compose up -d
```

打开 <http://localhost:14080>，用你设置的账号密码登录。

Docker Compose 部署直接使用 `docker-compose.yml` 中的 `environment`，无需额外创建 `.env` 文件；抓取、清理、限流、SSRF 与日志等配置都已列出，按需修改即可。容器内固定使用 `/data/rss.db` 与 `/app/dist`。默认将端口映射到所有网卡；仅在宿主机本机或反向代理后访问时，把 `ports` 改为 `127.0.0.1:14080:14080`。数据、恢复前自动快照与可选日志文件都保存在 `rsstracker-data` 卷的 `/data` 中；容器以只读根文件系统、非 root 用户运行，并限制日志文件大小。

### Docker

```bash
docker run -d --name rsstracker \
  --restart unless-stopped \
  -p 14080:14080 \
  -v rsstracker-data:/data \
  -e RSS_USER=admin \
  -e RSS_PASS='change-me-please' \
  -e JWT_SECRET='change-me-too' \
  motues/rsstracker:latest
```

镜像支持 `linux/amd64` 和 `linux/arm64`，同时发布在 Docker Hub 的 `motues/rsstracker` 和 GitHub Container Registry 的 `ghcr.io/motues/rsstracker`。数据保存在 `/data` 卷中，进程以 uid/gid `10001` 运行。

### 原生二进制（Linux 与 Windows）

每个版本都会在 [GitHub Releases](https://github.com/Motues/RSSTracker/releases) 附上自包含压缩包，前端产物已一并打包，运行时不需要 Node.js 或 Docker。

| 文件 | 平台 |
|---|---|
| `RSS-Tracker-linux-amd64.tar.gz` | Linux x86-64 |
| `RSS-Tracker-linux-arm64.tar.gz` | Linux ARM64 |
| `RSS-Tracker-windows-amd64.zip` | Windows x86-64 |
| `RSS-Tracker-windows-arm64.zip` | Windows ARM64 |

```bash
mkdir rsstracker && tar -xzf RSS-Tracker-linux-amd64.tar.gz -C rsstracker
cd rsstracker
RSS_USER=admin RSS_PASS='change-me-please' JWT_SECRET='change-me-too' ./rss-tracker
```

```powershell
Expand-Archive .\RSS-Tracker-windows-amd64.zip -DestinationPath rsstracker
cd rsstracker
$env:RSS_USER = "admin"
$env:RSS_PASS = "change-me-please"
$env:JWT_SECRET = "change-me-too"
.\rss-tracker.exe
```

可以用 `SHA256SUMS` 校验下载文件（`sha256sum --check SHA256SUMS`）。

### 从源码构建

环境要求：Go 1.26+、Node.js 18+、pnpm。

```bash
cd frontend
pnpm install
pnpm build

cd ../backend
go build -o rss-tracker .
./rss-tracker
```

前端构建产物会输出到 `backend/dist`，后端会自动托管。

## 配置

通过环境变量或 `backend/.env` 配置：

| 变量 | 说明 | 默认值 |
|---|---|---|
| `RSS_USER` | 管理员初始用户名（可在设置中修改） | `admin` |
| `RSS_PASS` | 管理员初始密码（可在设置中修改） | `password` |
| `JWT_SECRET` | 登录 Token 签名密钥 | `default-secret-key` |
| `DB_PATH` | SQLite 数据库路径 | `./data/rss.db` |
| `STATIC_PATH` | 前端静态文件目录 | `./dist` |
| `FETCH_INTERVAL` | 定时抓取间隔，例如 `8h`、`30m` | `8h` |
| `FETCH_CONCURRENCY` | 并发抓取的订阅数（1–32） | `4` |
| `ARTICLE_RETENTION_DAYS` | 历史文章保留天数，`0` 表示不自动清理 | `30` |
| `CLEANUP_INTERVAL_MINUTES` | 定时清理任务间隔（分钟） | `720` |
| `LISTEN_ADDR` / `PORT` | 监听地址（`LISTEN_ADDR` 优先，如 `127.0.0.1:14080`；否则使用 `PORT`） | `:14080` |
| `LOGIN_MAX_ATTEMPTS` / `LOGIN_LOCK_MINUTES` | 同 IP 连续登录失败上限（`0` 不限制）与锁定时长（分钟） | `5` / `15` |
| `ALLOW_PRIVATE_NETWORKS` | 是否允许抓取/探测私有网络与回环地址；设为 `false` 时拒绝私有地址及重定向到私有地址（SSRF 防护） | `true` |
| `LOG_FILE` | 可选日志文件路径；留空时只输出 stdout；配置后按大小轮转 | 空 |
| `LOG_LEVEL` | `debug` / `info` / `warn` / `error` | `info` |
| `LOG_MAX_SIZE_MB` / `LOG_MAX_BACKUPS` / `LOG_MAX_AGE_DAYS` | 配置 `LOG_FILE` 时的轮转限制 | `10` / `5` / `30` |

完整模板见 [`.env.example`](.env.example)。抓取间隔、并发数和保留策略也可以在设置面板中修改；界面里改过的值会存入数据库，并优先于环境变量默认值。管理员用户名和密码同样支持在设置面板中修改，保存后的凭据以加盐哈希入库，并在下次登录时优先于 `RSS_USER` / `RSS_PASS`；修改凭据或「退出所有设备」会立即令旧 Token 失效。

暴露到公网前请务必修改默认账号密码和 `JWT_SECRET`，需要时放在 HTTPS 反向代理之后。使用默认 `JWT_SECRET` 或默认账号密码启动时会在日志中输出安全告警。健康检查接口为 `GET /api/health`（无需鉴权），Docker `HEALTHCHECK` 已使用它。

`pub_date` 统一按 UTC 存储和比较；老数据库启动时会先备份再自动归一化。文章外链在后端与前端都只允许 `http` / `https`。

## 文档

- [API 文档](doc/api.md)
- [设计文档](doc/design.md)
- [后端说明](doc/backend.md)

## 发布

推送 `v*` 标签会触发发布工作流：前端只构建一次，打包各平台原生压缩包，把多架构 Docker 镜像同步推送到 Docker Hub 和 GHCR，确认二进制与镜像都完成后才创建 GitHub Release，并附上压缩包与 `SHA256SUMS`。

```bash
git tag v1.0.0
git push origin v1.0.0
```

维护者需要在仓库 Secrets 中配置 `DOCKERHUB_USERNAME` 和 `DOCKERHUB_TOKEN` 用于 Docker Hub；GHCR 使用内置的 `GITHUB_TOKEN`。工作流也可以在 Actions 页面手动触发。
