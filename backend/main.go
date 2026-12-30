package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"rss-tracker-backend/api/handler"
	"rss-tracker-backend/api/middleware"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/account"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/internal/settings"
	"rss-tracker-backend/internal/timer"
	"rss-tracker-backend/utils"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

// 构建时通过 -ldflags "-X main.version=... -X main.commit=..." 注入。
var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	gin.SetMode(gin.ReleaseMode)

	cfg := config.LoadConfig() // 获取环境变量

	// 日志初始化：始终 stdout，可选 LOG_FILE 轮转；目录不可写时降级而不是退出
	if err := utils.InitLogger(utils.LogOptions{
		Level:      cfg.LogLevel,
		File:       cfg.LogFile,
		MaxSizeMB:  cfg.LogMaxSizeMB,
		MaxBackups: cfg.LogMaxBackups,
		MaxAgeDays: cfg.LogMaxAgeDays,
	}); err != nil {
		// Logger 会降级为仅 stdout，这里把失败原因记录下来
		utils.Warnf("%v", err)
	}
	defer utils.CloseLogger()
	if cfg.LogFile == "" {
		utils.Infof("[Logger] 未配置 LOG_FILE，日志仅输出到 stdout")
	} else {
		utils.Infof("[Logger] 日志同时输出到 stdout 与 %s", cfg.LogFile)
	}
	gin.DefaultWriter = utils.NewWriter()

	database.InitDB(cfg) // 初始化数据库

	// 网络策略：默认允许私有网络；ALLOW_PRIVATE_NETWORKS=false 时启用 SSRF 防护
	service.ConfigureNetworkPolicy(cfg.AllowPrivateNetworks)
	if !cfg.AllowPrivateNetworks {
		utils.Infof("[Security] 已启用 SSRF 防护：拒绝访问私有/本地网络地址")
	}

	// 运行时设置：环境变量作为默认值，数据库里保存的优先
	settingStore := settings.NewStore(database.DB, cfg)

	// 管理员账号：环境变量作为初始默认值，界面修改后落库并优先于环境变量
	accountStore, err := account.NewStore(database.DB, cfg)
	if err != nil {
		utils.Fatalf("Failed to initialize account store: %v", err)
	}

	// 启动安全告警
	if cfg.JWTSecret == "default-secret-key" {
		utils.Warnf("[Security] JWT_SECRET 仍为默认值 default-secret-key，暴露到公网前必须修改为随机密钥")
	}
	if accountStore.UsingDefaultCredentials() {
		utils.Warnf("[Security] 仍在使用默认账号密码 %s/%s，请登录后在设置中修改（或设置 RSS_USER/RSS_PASS）", config.DefaultUsername, config.DefaultPassword)
	}

	// 抓取连接池按并发数初始化
	service.ConfigureConcurrency(settingStore.Get().FetchConcurrency)

	// 异步抓取任务管理器（手动刷新与定时抓取共用全局锁与进度）
	jobManager := service.NewJobManager(database.DB, func() service.FetchOptions {
		current := settingStore.Get()
		return service.FetchOptions{
			Concurrency:     current.FetchConcurrency,
			RetentionDays:   current.RetentionDays,
			DefaultInterval: current.FetchInterval,
		}
	})

	// 定时任务：定期抓取 + 定期清理（抓取间隔可在运行时修改）
	scheduler := timer.NewScheduler(database.DB, settingStore, cfg.CleanupIntervalMinutes)
	scheduler.SetJobManager(jobManager)
	if err := scheduler.Start(); err != nil {
		utils.Fatalf("Failed to start scheduler: %v", err)
	}
	defer scheduler.Stop()

	// 4. 设置路由与处理器
	h := &handler.Handler{
		DB:        database.DB,
		Config:    cfg,
		Account:   accountStore,
		Settings:  settingStore,
		Scheduler: scheduler,
		Jobs:      jobManager,
		Limiter:   middleware.NewLoginLimiter(cfg.LoginMaxAttempts, cfg.LoginLockMinutes),
		Version:   version,
		Commit:    commit,
		StartedAt: time.Now(),
	}

	r := gin.New()
	r.Use(middleware.AccessLog(), gin.Recovery())

	// 只在反向代理位于本机时才信任 X-Forwarded-For，避免外部伪造真实 IP
	_ = r.SetTrustedProxies([]string{"127.0.0.1", "::1"})

	// 1. 跨域配置 (如果是同域部署，生产环境其实可以关闭)
	r.Use(middleware.CORSMiddleware())

	// 2. API 路由分组
	api := r.Group("/api")
	{
		api.GET("/health", h.Health)
		api.POST("/login", h.Limiter.Middleware(), h.Login)

		auth := api.Group("/")
		auth.Use(middleware.AuthMiddlewareWithAPITokens(cfg.JWTSecret, accountStore.TokenVersion, database.DB))
		{
			jwtOnly := middleware.RequireJWT()
			refreshOrJWT := middleware.RequireRefreshOrJWT()

			// 订阅源
			auth.GET("/feeds", h.GetFeeds)
			auth.GET("/overview", h.Overview)
			auth.POST("/feeds", jwtOnly, h.AddFeed)
			auth.PUT("/feeds/:id", jwtOnly, h.UpdateFeed)
			auth.DELETE("/feeds/:id", jwtOnly, h.DeleteFeed)
			auth.POST("/feeds/batch", refreshOrJWT, h.BatchFeeds)
			auth.POST("/feeds/reorder", jwtOnly, h.ReorderFeeds)
			auth.GET("/feeds/status", h.GetFeedStatus)
			auth.GET("/feeds/export", h.ExportFeeds)
			auth.POST("/feeds/import/preview", h.PreviewImportFeeds)
			auth.POST("/feeds/import", jwtOnly, h.ImportFeeds)
			auth.GET("/feeds/:id/suggest", h.GetFeedSuggest)
			auth.POST("/feeds/:id/apply-suggest", jwtOnly, h.ApplyFeedSuggest)
			auth.GET("/feeds/:id/diagnostics", h.GetFeedDiagnostics)
			auth.POST("/feeds/:id/test", h.TestFeed)
			auth.POST("/feeds/:id/reprobe", jwtOnly, h.ReprobeFeed)
			auth.POST("/feeds/:id/reset-failures", jwtOnly, h.ResetFeedFailures)

			// 分组
			auth.GET("/folders", h.GetFolders)
			auth.POST("/folders", jwtOnly, h.CreateFolder)
			auth.PUT("/folders/:id", jwtOnly, h.UpdateFolder)
			auth.DELETE("/folders/:id", jwtOnly, h.DeleteFolder)
			auth.POST("/folders/reorder", jwtOnly, h.ReorderFolders)

			// 文章
			auth.GET("/articles", h.GetArticles)
			auth.POST("/articles/mark-all-read", jwtOnly, h.MarkAllRead)
			auth.POST("/articles/batch", jwtOnly, h.BatchArticles)
			auth.POST("/articles/mark-above-read", jwtOnly, h.MarkAboveRead)
			auth.POST("/articles/undo", jwtOnly, h.UndoArticles)
			auth.PATCH("/articles/:id/read", jwtOnly, h.MarkRead)
			auth.PATCH("/articles/:id/unread", jwtOnly, h.MarkUnread)
			auth.PATCH("/articles/:id/star", jwtOnly, h.StarArticle)
			auth.PATCH("/articles/:id/unstar", jwtOnly, h.UnstarArticle)

			// 抓取与维护
			auth.GET("/fetch", refreshOrJWT, h.ManualFetch)
			auth.POST("/fetch", refreshOrJWT, h.StartFetchJob)
			auth.GET("/fetch/current", h.GetCurrentFetchJob)
			auth.GET("/fetch/jobs", h.ListFetchJobs)
			auth.GET("/fetch/jobs/:id", h.GetFetchJob)
			auth.GET("/fetch/jobs/:id/events", h.StreamFetchJobEvents)
			auth.POST("/fetch/jobs/:id/retry", refreshOrJWT, h.RetryFetchJob)
			auth.POST("/maintenance/cleanup", jwtOnly, h.ManualCleanup)

			// 运行时设置
			auth.GET("/settings", h.GetSettings)
			auth.PUT("/settings", jwtOnly, h.UpdateSettings)

			// 管理员账号
			auth.GET("/account", jwtOnly, h.GetAccount)
			auth.PUT("/account", jwtOnly, h.UpdateAccount)
			auth.POST("/account/logout-all", jwtOnly, h.LogoutAll)

			// 规则引擎
			auth.GET("/rules", h.GetRules)
			auth.POST("/rules", jwtOnly, h.CreateRule)
			auth.PUT("/rules/:id", jwtOnly, h.UpdateRule)
			auth.DELETE("/rules/:id", jwtOnly, h.DeleteRule)
			auth.POST("/rules/:id/apply", jwtOnly, h.ApplyRule)

			// 保存筛选
			auth.GET("/saved-filters", h.GetSavedFilters)
			auth.POST("/saved-filters", jwtOnly, h.CreateSavedFilter)
			auth.PUT("/saved-filters/:id", jwtOnly, h.UpdateSavedFilter)
			auth.DELETE("/saved-filters/:id", jwtOnly, h.DeleteSavedFilter)

			// 数据备份与恢复
			auth.GET("/backup/export", jwtOnly, h.ExportBackup)
			auth.POST("/backup/import", jwtOnly, h.ImportBackup)

			// 自动化 API 令牌
			auth.GET("/tokens", jwtOnly, h.GetAPITokens)
			auth.POST("/tokens", jwtOnly, h.CreateAPIToken)
			auth.DELETE("/tokens/:id", jwtOnly, h.DeleteAPIToken)
		}
	}

	// 3. 托管前端静态文件
	// 注意：r.Static 会优先匹配文件，如果文件存在则返回
	r.Static("/assets", filepath.Join(cfg.StaticPath, "assets")) // Vite 默认打包后的资源目录
	r.StaticFile("/favicon.svg", filepath.Join(cfg.StaticPath, "favicon.svg"))

	// 4. 处理 SPA 路由兼容性 (History 模式)
	// 如果请求的路径不是以 /api 开头，且没有匹配到静态文件，则统一返回 index.html
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api") {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "API route not found", "message_key": "api.errors.routeNotFound"})
			return
		}
		// 返回前端入口文件
		c.File(filepath.Join(cfg.StaticPath, "index.html"))
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		utils.Infof("[Server] 监听 %s（version=%s commit=%s）", cfg.ListenAddr, version, commit)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-serverErr:
		if err != nil {
			utils.Errorf("[Server] 启动失败: %v", err)
			utils.CloseLogger()
			os.Exit(1)
		}
	case sig := <-sigCh:
		utils.Infof("[Server] 收到信号 %s，开始优雅退出...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			utils.Warnf("[Server] 关闭 HTTP 服务超时: %v", err)
		}
		scheduler.Stop()
		if err := database.Close(); err != nil {
			utils.Warnf("[Server] 关闭数据库失败: %v", err)
		}
		utils.Infof("[Server] 已退出")
	}
}
