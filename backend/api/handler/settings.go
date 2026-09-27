package handler

import (
	"net/http"
	"runtime"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/internal/settings"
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

	recommended, reason := settings.RecommendConcurrency(system, int(feedCount))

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
			},
			"recommended_concurrency": recommended,
			"recommend_reason":        reason,
		},
	})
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
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "请求格式不正确"})
		return
	}

	if h.Settings == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "设置存储不可用"})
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
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": err.Error()})
		return
	}

	saved, err := h.Settings.Update(next)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "保存设置失败: " + err.Error()})
		return
	}

	// 并发数立即作用于 HTTP 连接池
	service.ConfigureConcurrency(saved.FetchConcurrency)

	// 抓取间隔变了就重排定时任务，不用重启
	rescheduled := false
	message := "设置已保存"
	if saved.FetchInterval != previous.FetchInterval && h.Scheduler != nil {
		if err := h.Scheduler.UpdateFetchInterval(saved.FetchInterval); err != nil {
			message = "设置已保存，但重排抓取任务失败：" + err.Error()
		} else {
			rescheduled = true
			message = "设置已保存，抓取间隔已生效"
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": message,
		"data": gin.H{
			"settings":    saved,
			"rescheduled": rescheduled,
		},
	})
}