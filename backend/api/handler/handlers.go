package handler

import (
	"net/http"
	"rss-tracker-backend/api/middleware"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/account"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/internal/settings"
	"rss-tracker-backend/utils"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// IntervalScheduler 能在运行时重排抓取间隔的调度器
type IntervalScheduler interface {
	UpdateFetchInterval(interval string) error
}

type Handler struct {
	DB      *gorm.DB
	Config  *config.Config
	Limiter *middleware.LoginLimiter
	// Account 管理员账号（用户名 / 密码哈希），未初始化时登录回退到环境变量配置
	Account *account.Store
	// Settings 运行时设置（保留天数 / 保留范围 / 并发数 / 抓取间隔）
	Settings *settings.Store
	// Scheduler 修改抓取间隔后立即重排定时任务，可为 nil
	Scheduler IntervalScheduler
	// Jobs 异步抓取任务管理器
	Jobs *service.JobManager
	// Version / Commit 构建时注入的版本信息，用于设置与健康检查展示
	Version string
	Commit  string
	// StartedAt 进程启动时间，用于健康检查返回运行时长
	StartedAt time.Time
}

// currentSettings 读取当前设置；Setting 未初始化时回退到环境变量配置
func (h *Handler) currentSettings() settings.Settings {
	if h.Settings != nil {
		return h.Settings.Get()
	}
	return settings.Normalize(settings.Settings{
		RetentionDays:    h.Config.ArticleRetentionDays,
		RetentionScope:   settings.ScopeRead,
		FetchConcurrency: h.Config.FetchConcurrency,
		FetchInterval:    h.Config.FetchInterval,
	})
}

// fetchOptions 组装一次抓取使用的运行时参数
func (h *Handler) fetchOptions() service.FetchOptions {
	current := h.currentSettings()
	return service.FetchOptions{
		Concurrency:   current.FetchConcurrency,
		RetentionDays: current.RetentionDays,
	}
}

func (h *Handler) Login(c *gin.Context) {
	var json struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	// 1. 检查 JSON 绑定
	if err := c.ShouldBindJSON(&json); err != nil {
		fail(c, http.StatusBadRequest, "Invalid request format", "api.errors.invalidRequest", nil)
		return
	}

	ip := c.ClientIP()

	// 2. 检查凭据
	if !h.validCredentials(json.Username, json.Password) {
		if h.Limiter != nil {
			h.Limiter.Fail(ip)
		}
		utils.Warnf("[Login Error] 登录失败 IP=%s 用户=%s", ip, json.Username)

		message := "Invalid username or password"
		key := "api.login.invalidCredentials"
		var params gin.H
		if h.Limiter != nil && h.Limiter.Enabled() {
			if locked, remaining := h.Limiter.Locked(ip); locked {
				minutes := int(remaining.Minutes()) + 1
				message = "用户名或密码错误，账号已被临时锁定，请 " + strconv.Itoa(minutes) + " 分钟后再试"
				key = "api.login.locked"
				params = gin.H{"minutes": minutes, "count": minutes}
			} else if remaining := h.Limiter.Remaining(ip); remaining > 0 {
				message = "用户名或密码错误，还可尝试 " + strconv.Itoa(remaining) + " 次"
				key = "api.login.invalidCredentialsRemaining"
				params = gin.H{"remaining": remaining}
			} else {
				message = "用户名或密码错误"
			}
		}
		fail(c, http.StatusBadRequest, message, key, params)
		return
	}

	tokenVersion := 0
	if h.Account != nil {
		tokenVersion = h.Account.TokenVersion()
	}
	token, err := utils.GenerateToken(json.Username, h.Config.JWTSecret, tokenVersion)
	if err != nil {
		utils.Errorf("[Login Error] Token generation failed: %v", err)
		fail(c, http.StatusInternalServerError, "Internal error", "api.errors.internal", nil)
		return
	}

	if h.Limiter != nil {
		h.Limiter.Reset(ip)
	}
	usingDefault := json.Username == config.DefaultUsername && json.Password == config.DefaultPassword
	utils.Infof("[Login Success] User: %s", json.Username)
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":                      200,
		"message":                   "Login successfully",
		"token":                     token,
		"using_default_credentials": usingDefault,
	}, "api.login.success", nil))
}

// validCredentials 优先使用持久化账号校验；没有账号存储时回退到环境变量配置。
func (h *Handler) validCredentials(username, password string) bool {
	if h.Account != nil {
		return h.Account.Verify(username, password)
	}
	if h.Config == nil {
		return false
	}
	return username == h.Config.AppUsername && password == h.Config.AppPassword
}

// ---------- 通用小工具 ----------

// queryInt 读取整数查询参数，非法或缺失时返回默认值
func queryInt(c *gin.Context, key string, fallback int) int {
	value := c.Query(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

// pathUint 读取路径中的无符号整数
func pathUint(c *gin.Context, key string) (uint, bool) {
	parsed, err := strconv.ParseUint(c.Param(key), 10, 64)
	if err != nil {
		return 0, false
	}
	return uint(parsed), true
}

// parseUint 解析字符串形式的无符号整数
func parseUint(value string) (uint, error) {
	parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, err
	}
	return uint(parsed), nil
}

// escapeLike 转义 LIKE 中的通配符，配合 ESCAPE '\' 使用
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

// wantsStarred 解析 starred 参数：true/false/空
func wantsStarred(c *gin.Context) (bool, bool) {
	value := strings.ToLower(strings.TrimSpace(c.Query("starred")))
	switch value {
	case "true", "1":
		return true, true
	case "false", "0":
		return false, true
	default:
		return false, false
	}
}

// feedExists 判断订阅源是否存在
func (h *Handler) feedExists(id uint) bool {
	var count int64
	h.DB.Model(&database.Feed{}).Where("id = ?", id).Count(&count)
	return count > 0
}
