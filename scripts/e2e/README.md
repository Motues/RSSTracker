# E2E 回归脚本

RSSTracker 的端到端回归套件。全部脚本运行在 **Windows + PowerShell 5.1 / Node 18+** 下，
使用**临时数据库与本地假 RSS 服务**，不会碰你的真实数据。

| 脚本 | 覆盖内容 | 断言数 |
| --- | --- | --- |
| `api-test.ps1` | 后端接口：自动发现、搜索/排序/时间范围、游标分页、收藏、分组 CRUD 与筛选、批量操作、OPML 嵌套导入导出、历史清理、墓碑防复活、运行时设置、状态面板、登录限流、鉴权 | 132 |
| `cdp-test.mjs` | 界面：真实登录、列表渲染、订阅源搜索、文章搜索、自绘下拉菜单、排序、时间范围、收藏、三种视图、分组视图、暗色模式、设置输入框深色适配、快捷键、状态面板、设置面板、多选批量、刷新、移动端侧边栏布局与操作按钮、中英文切换与偏好持久化、JS 运行时错误 | 78 |
| `migration-test.ps1` | 旧库结构迁移：备份生成、数据与已读状态保留、迁移后同 GUID 跨源可入库 | 10 |
| `screenshot.mjs` | 亮色 / 暗色 / 状态面板 / 设置 / 下拉菜单亮暗 / 移动端 / 移动端侧边栏 / 侧边栏搜索九张截图，供人工核对 | - |
| `feedserver.js` | 本地假 RSS 服务（含"有无 feed 声明"的页面，用于验证自动发现） | - |

## 前置条件

- 后端监听 `14080`，假 RSS 服务监听 `18081`，无头 Chrome 调试端口 `9222`
- 后端使用**临时数据库**启动（不要指向真实 `data/rss.db`）
- `STATIC_PATH` 指向已构建的前端产物（`cd frontend && pnpm build`，产物默认在 `backend/dist`）

所有测试产物默认放在 `%TEMP%\rss-e2e`，可用环境变量 `RSS_E2E_DIR` 覆盖。

## 一次性准备

```powershell
# 1. 准备目录（临时库放在 data 子目录）
$e2e = "$env:TEMP\rss-e2e"
New-Item -ItemType Directory -Force -Path "$e2e\data","$e2e\dist" | Out-Null

# 2. 构建前端与后端
cd C:\Data\Desktop\Github\Motues\RSSTracker\frontend
node node_modules/vite/bin/vite.js build          # 或用 pnpm build
cd ..\backend
go build -o "$env:TEMP\rss-goal-check.exe" .

# 3. 把前端产物放到测试用静态目录
Remove-Item -Recurse -Force "$e2e\dist" -ErrorAction SilentlyContinue
Copy-Item -Recurse .\dist "$e2e\dist"
```

## 运行

```powershell
$e2e = "$env:TEMP\rss-e2e"

# 1) 假 RSS 服务（18081）
node C:\Data\Desktop\Github\Motues\RSSTracker\scripts\e2e\feedserver.js

# 2) 后端（14080）
$env:DB_PATH="$e2e\data\rss.db"; $env:STATIC_PATH="$e2e\dist"
$env:RSS_USER="admin"; $env:RSS_PASS="testpass"; $env:JWT_SECRET="e2e-secret"
$env:LOGIN_MAX_ATTEMPTS="5"; $env:LOGIN_LOCK_MINUTES="1"
& "$env:TEMP\rss-goal-check.exe"

# 3) 后端接口套件（期望 132/132）
powershell -NoProfile -ExecutionPolicy Bypass -File C:\Data\Desktop\Github\Motues\RSSTracker\scripts\e2e\api-test.ps1

# 4) 无头 Chrome（9222）——界面套件依赖它
& "$env:LOCALAPPDATA\Google\Chrome\Application\chrome.exe" --headless=new --disable-gpu `
  --remote-debugging-port=9222 --user-data-dir="$e2e\chrome-profile" about:blank

# 5) 界面套件（期望 78/78）
node C:\Data\Desktop\Github\Motues\RSSTracker\scripts\e2e\cdp-test.mjs

# 6) 可选：截图
node C:\Data\Desktop\Github\Motues\RSSTracker\scripts\e2e\screenshot.mjs

# 7) 迁移套件（需要一个「旧结构」数据库，见下）
powershell -NoProfile -ExecutionPolicy Bypass -File C:\Data\Desktop\Github\Motues\RSSTracker\scripts\e2e\migration-test.ps1
```

## 注意事项

- **限流会锁 IP**：`api-test.ps1` 最后一项会触发登录锁定。跑界面套件前请**重启后端**（清空内存中的锁定），
  或把 `LOGIN_LOCK_MINUTES` 设为很小的值并等它过期。界面套件的 `prep` 只登录一次，因此两者兼容 `LOGIN_MAX_ATTEMPTS=5`。
- **限流断言要求 `LOGIN_MAX_ATTEMPTS=5`**：如果为了反复登录把这个值调大（例如 50），`api-test.ps1` 的最后两项会失败。
- **界面套件会重建数据**：它的 `prep` 阶段会清空该库里的全部订阅与分组，再新建两个订阅、两个分组。
- **静态目录**：前端每次重新构建后，都要把 `backend\dist\*` 重新复制到 `$e2e\dist`，否则界面套件跑的是旧前端。
- **假 RSS 源的「Ancient article gamma」**：它发布于 2020 年，默认保留 30 天下会被抓取阶段直接跳过，
  用来验证「超期条目不入库」；相关断言按这个前提写（`new_articles = 2`、最多 5 篇文章等）。
- **设置是库级持久化的**：`api-test.ps1` 会把设置改成 90 天 / 并发 8 / 4h 再改回默认，
  界面套件依赖默认值（30 天），所以两个套件之间不要手动改设置。
- **`api-test.ps1` 只能写 ASCII**：PowerShell 5.1 按 ANSI 读脚本，中文注释可能吞掉下一行代码。
- **迁移套件**：需要先造一个带「旧版全局 `guid` 唯一索引」的 SQLite 库。最省事的做法是在 `backend/` 下临时建一个
  `tmp-legacy-seed/main.go`（`go run ./tmp-legacy-seed <db-path>`，跑完删掉），里面用 GORM 定义旧模型并 `AutoMigrate`：

  ```go
  type LegacyFeed struct {
      ID uint `gorm:"primaryKey"`; URL string `gorm:"unique;not null"`
      Title string; Description string; LastFetch time.Time
      UnreadCount int `gorm:"default:0"`; FailCount int; IsFailed bool; LastError string
  }
  type LegacyArticle struct {
      ID uint `gorm:"primaryKey"`; FeedID uint `gorm:"index"`; GUID string `gorm:"uniqueIndex"`
      Title, Link string; PubDate time.Time; Description string; IsRead, IsStarred bool
  }
  func (LegacyFeed) TableName() string    { return "feeds" }
  func (LegacyArticle) TableName() string { return "articles" }
  ```

  注意两点：**别名方法必须把表名指回 `feeds` / `articles`**（否则 GORM 会写成 `legacy_articles`，迁移根本不触发）；
  给 `FeedID` 带上 `index` 更接近真实旧库，也能顺带验证「旧表残留索引不会让重建表失败」。
  库被迁移过一次后，再启动就不会触发迁移，需重新造库。
- **端口占用**：脚本依赖固定端口，跑之前确认 14080 / 18081 / 9222 没有被占用。
