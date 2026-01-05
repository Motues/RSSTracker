生成一个RSS Tracker页面，左侧导航 + 右侧内容区的经典双栏结构。左侧为左侧订阅源列表（垂直导航），顶部为添加按钮和订阅源数量显示，下方为各订阅源条目，先是最上面是全部，然后一个横线分割，下面是各个订阅源条目当前选中项以蓝色背景高亮显示，每个条目右侧有一个垃圾桶的图标，用于删除该订阅源。右侧内容展示区（文章列表），上方右侧有立即更新、删除按钮，未读和所有筛选，下面是文章列表，用卡片显示文章。读过的文章卡片颜色变成灰色，点击卡片后跳转到文章对应的网站，并标记为已读。

还需要设计一个登录页面，登录的时候如果成功会返回一个token，用于后续操作

输出为一个html文件，使用vue处理路由，tailwind css

下面是和后端通信的api，后端地址预留出来，可以设置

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
