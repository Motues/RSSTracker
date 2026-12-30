package handler

import (
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/internal/settings"
	"runtime"
	"strings"

	"github.com/gin-gonic/gin"
)

// retentionPresets 前端下拉里的保留期预设
type retentionPreset struct {
	Days  int    `json:"days"`
	Label string `json:"label"`
}

var retentionPresets = []retentionPreset{
	{Days: 7, Label: "7 天"},
	{Days: 30, Label: "30 天"},
	{Days: 90, Label: "3 个月"},
	{Days: 180, Label: "半年"},
	{Days: 365, Label: "1 年"},
	{Days: 0, Label: "不自动清理"},
}

// intervalPresets 抓取间隔预设
var intervalPresets = []string{"30m", "1h", "4h", "8h", "12h", "24h"}

// GetSettings 读取当前设置、默认值、取值范围与服务器检测信息
func (h *Handler) GetSettings(c *gin.Context) {
	current := h.currentSettings()

	defaults := current
	if h.Settings != nil {
		defaults = settings.Normalize(h.Settings.Defaults())
	}

	system := settings.DetectSystem()

	var feedCount, articleCount, removedCount int64
	h.DB.Model(&database.Feed{}).Count(&feedCount)
	h.DB.Model(&database.Article{}).Count(&articleCount)
	h.DB.Model(&database.ArticleTombstone{}).Count(&removedCount)

	recommended, reasonItems := settings.RecommendConcurrencyDetails(system, int(feedCount))
	_, reason := settings.RecommendConcurrency(system, int(feedCount))

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"settings": current,
			"defaults": defaults,
			"limits": gin.H{
				"min_concurrency":      settings.MinConcurrency,
				"max_concurrency":      settings.MaxConcurrency,
				"max_retention_days":   settings.MaxRetentionDays,
				"min_interval_minutes": settings.MinIntervalMinutes,
			},
			"presets": gin.H{
				"retention": retentionPresets,
				"interval":  intervalPresets,
				"scope": []gin.H{
					{"value": settings.ScopeRead, "label": "仅已读（未读与收藏保留）"},
					{"value": settings.ScopeAll, "label": "全部（收藏保留）"},
				},
			},
			"server": gin.H{
				"cpu_cores":           system.CPUCores,
				"memory_total_mb":     system.MemoryTotalMB,
				"memory_available_mb": system.MemoryAvailableMB,
				"feeds":               feedCount,
				"articles":            articleCount,
				"removed_records":     removedCount,
				"go_version":          runtime.Version(),
				"os":                  runtime.GOOS,
				"arch":                runtime.GOARCH,
				"version":             versionOrDev(h.Version),
				"commit":              commitOrUnknown(h.Commit),
			},
			"recommended_concurrency": recommended,
			"recommend_reason":        reason,
			"recommend_reason_items":  reasonItems,
		},
	})
}

func versionOrDev(version string) string {
	if version == "" {
		return "dev"
	}
	return version
}

func commitOrUnknown(commit string) string {
	if commit == "" {
		return "unknown"
	}
	return commit
}

// UpdateSettings 保存设置（支持部分字段），返回保存后的完整设置
func (h *Handler) UpdateSettings(c *gin.Context) {
	var json struct {
		RetentionDays    *int    `json:"retention_days"`
		RetentionScope   *string `json:"retention_scope"`
		FetchConcurrency *int    `json:"fetch_concurrency"`
		FetchInterval    *string `json:"fetch_interval"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}

	if h.Settings == nil {
		fail(c, http.StatusInternalServerError, "设置存储不可用", "api.errors.settingsUnavailable", nil)
		return
	}

	previous := h.currentSettings()
	next := previous
	if json.RetentionDays != nil {
		next.RetentionDays = *json.RetentionDays
	}
	if json.RetentionScope != nil {
		next.RetentionScope = strings.TrimSpace(*json.RetentionScope)
	}
	if json.FetchConcurrency != nil {
		next.FetchConcurrency = *json.FetchConcurrency
	}
	if json.FetchInterval != nil {
		next.FetchInterval = strings.TrimSpace(*json.FetchInterval)
	}

	if err := settings.Validate(next); err != nil {
		failErr(c, http.StatusBadRequest, err.Error(), "api.errors.invalidRequest", err)
		return
	}

	saved, err := h.Settings.Update(next)
	if err != nil {
		fail(c, http.StatusInternalServerError, "保存设置失败: "+err.Error(), "api.errors.saveSettingsFailed", map[string]any{"detail": err.Error()})
		return
	}

	// 并发数立即作用于 HTTP 连接池
	service.ConfigureConcurrency(saved.FetchConcurrency)

	// 抓取间隔变了就重排定时任务，不用重启
	rescheduled := false
	message := "设置已保存"
	key := "api.settings.saved"
	var params map[string]any
	if saved.FetchInterval != previous.FetchInterval && h.Scheduler != nil {
		if err := h.Scheduler.UpdateFetchInterval(saved.FetchInterval); err != nil {
			message = "设置已保存，但重排抓取任务失败：" + err.Error()
			key = "api.settings.savedRescheduleFailed"
			params = map[string]any{"error": err.Error()}
		} else {
			rescheduled = true
			message = "设置已保存，抓取间隔已生效"
			key = "api.settings.savedRescheduled"
		}
	}

	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": message,
		"data": gin.H{
			"settings":    saved,
			"rescheduled": rescheduled,
		},
	}, key, params))
}
