
## 后端技术栈

* **核心框架**: [Gin](https://github.com/gin-gonic/gin) 
* **数据库 ORM**: [GORM](https://gorm.io/) 
* **RSS 解析**: [gofeed](https://github.com/mmcdole/gofeed) 
* **安全/认证**: [jwt-go](https://github.com/golang-jwt/jwt) 
* **定时任务**: [cron/v3](https://github.com/robfig/cron) 

## 目录结构说明

```bash
backend/
├── api/                # API 路由与控制器
│   ├── handler/        # 具体业务逻辑函数
│   └── middleware/     # 中间件
├── internal/           # 内部逻辑 (不对外暴露)
│   ├── database/       # 数据库
│   ├── service/        # 核心逻辑
│   └── timer/          # 定时任务调度
├── utils/              # 工具类 (JWT封装, 响应格式封装)
├── config/             # 配置管理 
├── main.go             # 程序入口
└── go.mod              # 依赖管理
```


## 架构实现细节

### 登录与权限控制 (JWT Middleware)

* **Token 生成**: 用户登录成功后，后端根据 `user_id` 和 `secret` 生成 JWT，有效期建议设为 1 小时。
* **中间件拦截**:
  1. 从 Header `Authorization` 提取字符串，校验 `Bearer ` 前缀及 Token 有效性
  2. 校验通过后，将 `user_id` 存入 Gin 的上下文 `c.Set("userId", id)`，方便后续接口获取。



### RSS 抓取逻辑 (Service 层)

* **触发机制**: 定时任务每 30 分钟触发一次，或用户点击“手动刷新”。
* **更新逻辑**:
   * 使用 `gofeed` 解析 URL，根据 `guid` 在数据库中查询。
   * 发现新文章时，开启数据库事务：插入 `articles` 表 -> 更新 `feeds` 表的 `unread_count`。


---

## 运行流程图

```mermaid
graph TD
    A[用户请求/定时触发] --> B{请求类型}
    
    %% 认证逻辑
    B -->|登录请求| L[验证用户名密码]
    L -->|成功| L1[生成 JWT Token 返回]
    L -->|失败| L2[返回 400 错误]
    
    %% 需鉴权请求
    B -->|API 操作| M[JWT 中间件校验]
    M -->|有效| C{具体功能}
    M -->|token 无效/过期| M1[返回 401 Unauthorized]
    
    %% 核心业务
    C -->|添加订阅| F1[gofeed 解析 URL]
    F1 -->|解析成功| F2[存入 feeds 表]
    F2 --> F3[立即触发首次抓取]

    C -->|获取订阅列表| G1[查询 feeds 表]
    G1 --> G2[返回结果]
    
    C -->|获取文章| A1[查询 articles 表]
    A1 --> A2[根据 Page/Size 过滤]
    
    C -->|标记已读| R1[更新 article 状态]
    R1 --> R2[更新 feed 表，unread_count - 1]

    C -->|删除订阅| D1[更新 feeds 表，删除对应的记录]
    
    %% 定时任务
    B -->|Cron Job| T1[遍历 feeds 表所有 URL]
    T1 --> T2[并发抓取并解析 XML]
    T2 --> T3{文章是否存在?}
    T3 -->|否| T4[插入新文章并增加未读计数]
    T3 -->|是| T5[跳过]
```

