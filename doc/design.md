# RSS Tracker

## 系统架构

* 前端：Vue
* 后端：Go + Gin
* 数据库：SQLite

## API

| 方法 | 路由 | 功能 |
| --- | --- | --- |
| POST | `/api/login` | 登录 |
| POST | `/api/feeds` | 添加新的 RSS 订阅源 |
| GET | `/api/feeds` | 获取订阅列表，以及未读数统计 |
| DELETE | `/api/feeds/:id` | 删除订阅 |
| GET | `/api/articles` | 获取文章流（支持分页，筛选未读） |
| PATCH | `/api/articles/:id/read` | 标记已读 |
| PATCH | `/api/articles/:id/unread` | 标记未读 |
| GET | `/api/fetch` | 手动触发更新 |

**接口说明**

* 每次登录的时候会返回一个 token，用于后续的 API 请求
* 请求头格式：`Authorization: Bearer <token>`
* 错误处理：如果key无效，则返回状态码 `401 Unauthorized`
    ```json
    {
        "code": 401,
        "message": "Invalid token"
    }
    ```

### 用户登录 `/api/login`

* 方法：`POST`
* 请求体（JSON）
    ```json
    {
        "username": "admin",
        "password": "password"
    }
    ```
* 响应（JSON）  
    如果登录成功，返回状态码200，并返回 token；失败时返回状态码400，并返回错误信息
    ```json
    {
        "code": 200,
        "message": "Login successfully",
        "token": "<token>"
    }
    ```
    ```json
    {
        "code": 400,
        "message": "Invalid username or password"
    }
    ```

### 添加订阅源 `/api/feeds`

* 方法：`POST`
* 请求体（JSON）
    ```json
    {
        "url": "https://example.com/rss.xml"
    }
    ```
* 响应
    如果添加成功，返回状态码200；失败时返回状态码400，并返回错误信息；token失效时返回状态码401
    ```json
    {
        "code": 200,
        "message": "Feed added successfully",
    }
    ```
    ```json
    {
        "code": 400,
        "message": "Invalid URL"
    }
    ```

### 获取订阅列表 `/api/feeds`

* 方法：`GET`
* 响应（JSON）
    如果获取成功，返回状态码200，并返回订阅列表；失败时返回状态码400，并返回错误信息；token失效时返回状态码401
    ```json
    {
        "code": 200,
        "message": "Feed list",
        "data": [
            {
                "id": 1,
                "url": "https://example.com/rss.xml",
                "title": "Example Feed",
                "description": "This is an example RSS feed.",
                "unread_count": 5, // 未读文章数
            }
        ]
    }
    ```

### 删除订阅源 `/api/feeds/:id`

* 方法：`DELETE`
* 路径参数：`:id`
* 响应
    如果删除成功，返回状态码200；失败时返回状态码400，并返回错误信息；token失效时返回状态码401
    ```json
    {
        "code": 200,
        "message": "Feed deleted successfully",
    }
    ```

### 获取文章流 `/api/articles`

* 方法：`GET`
* 查询参数
    * `feed_id`：可选，筛选特定订阅源
    * `read_status`： 可选，`all` / `unread`，筛选已读文章或未读文章，默认为`unread`
    * `page`：可选，页码，默认为1
    * `size`：可选，每页数量，默认为10
* 响应
    如果获取成功，返回状态码200，并返回文章流；失败时返回状态码400，并返回错误信息；token失效时返回状态码401
    ```json
    {
        "code": 200,
        "message": "Article list",
        "data": {
            "total_articles": 10,
            "total_pages": 1,
            "current_page": 1,
            "articles": [
                {
                    "id": 101,
                    "feed_id": 1,
                    "title": "Example Article",
                    "link": "https://example.com/article.html",
                    "pub_date": "2023-01-01 00:00:00",
                    "description": "This is an example article.",
                    "is_read": false
                }
            ]
        }
    }
    ```

### 标记已读 `/api/articles/:id/read`

* 方法：`PATCH`
* 路径参数：`:id`
* 响应
    如果标记成功，返回状态码200；失败时返回状态码400，并返回错误信息；token失效时返回状态码401
    ```json
    {
        "code": 200,
        "message": "Article marked as read",
    }
    ```

### 标记未读 `/api/articles/:id/unread`

* 方法：`PATCH`
* 路径参数：`:id`
* 响应
    如果标记成功，返回状态码200；失败时返回状态码400，并返回错误信息；token失效时返回状态码401
    ```json
    {
        "code": 200,
        "message": "Article marked as unread",
    }
    ```

### 手动触发更新 `/api/fetch`

* 方法：`GET`
* 响应
    如果触发成功，返回状态码200；失败时返回状态码400，并返回错误信息；token失效时返回状态码401
    ```json
    {
        "code": 200,
        "message": "Fetch completed",
    }
    ```


## 表结构设计

**订阅源表**

表名称：`feeds`

| 字段名 | 数据类型 | 约束 | 描述 |
| --- | --- | --- | --- |
| id | INTEGER | NOT NULL | 自增主键 |
| url | TEXT | NOT NULL | 订阅源 URL |
| title | TEXT | | 订阅源标题 |
| description | TEXT | | 订阅源描述 |
| last_fetch | TIMESTAMP | 初始为创建时间 | 最后一次更新时间 |
| unread_count | INTEGER | 初始为0 | 未读文章数 |


**文章表**

表名称：`articles`

| 字段名 | 数据类型 | 约束 | 描述 |
| --- | --- | --- | --- |
| id | INTEGER | NOT NULL | 自增主键 |
| feed_id | INTEGER | NOT NULL | 外键，订阅源 ID，和 `feeds` 表的 `id` 字段关联 |
| guid | TEXT | | 文章 GUID，根据link生成，唯一 |
| title | TEXT |  | 文章标题 |
| link | TEXT | | 文章链接 |
| pub_date | TIMESTAMP | | 发布时间 |
| description | TEXT | | 文章描述 |
| is_read | BOOLEAN | 默认为false |是否已读 |


## 项目目录结构

**前端**

```bash
frontend/
├── src/
│   ├── api/           # Axios 请求封装
│   ├── components/    # 侧边栏、文章列表组件
│   ├── store/         # Pinia 状态管理 (存储文章状态)
│   └── views/         # 首页布局
├── App.vue
└── main.js
```

**后端**

```bash
backend/
├── api/                # API 路由与控制器
│   ├── handler/        # 具体业务逻辑函数 (Login, FeedHandler, etc.)
│   └── middleware/     # 中间件 (JWT 验证, 日志, CORS)
├── internal/           # 内部逻辑 (不对外暴露)
│   ├── database/       # GORM 初始化与 SQLite 连接
│   ├── model/          # 数据库实体定义
│   ├── service/        # 核心业务逻辑 (RSS抓取逻辑, 密码验证)
│   └── timer/          # 定时任务调度
├── pkg/                # 工具类 (JWT封装, 响应格式封装)
├── config/             # 配置管理 (读取 config.yaml 或环境变量)
├── main.go             # 程序入口，初始化各个模块
└── go.mod              # 依赖管理
```

**项目整体**

```bash
RSSTracker/
├── doc                # 文档
├── frontend/          # 前端
└── backend/           # 后端
```

## 时序图

```mermaid
sequenceDiagram
    participant U as 前端 (Vue)
    participant A as 后端 (Gin)
    participant D as 数据库 (SQLite)
    participant R as 外部 (RSS Feed)

    rect rgb(240, 240, 240)
    Note over U, A: 身份验证
    U->>A: POST /api/login (credentials)
    A->>A: 校验密码并签名 Token
    A-->>U: 返回 200 (Token)
    end

    rect rgb(220, 240, 255)
    Note over U, R: 订阅与抓取
    U->>A: POST /api/feeds (URL + Token)
    A->>R: 抓取 XML 数据
    R-->>A: 返回 XML 内容
    A->>D: 存储 Feed 信息与文章
    A-->>U: 返回 200 (Success)
    end

    rect rgb(230, 255, 230)
    Note over U, D: 阅读逻辑
    U->>A: PATCH /api/articles/:id/read
    A->>D: 状态改为 is_read=true
    A->>D: feed.unread_count 减 1
    D-->>A: OK
    A-->>U: 返回 200
    U->>U: window.open(article_link)
    end
```