package handler

import (
	"context"
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"time"

	"github.com/gin-gonic/gin"
)

type feedHistoryDTO struct {
	ID            uint      `json:"id"`
	AttemptedAt   time.Time `json:"attempted_at"`
	StatusCode    int       `json:"status_code"`
	FinalURL      string    `json:"final_url"`
	RedirectChain []string  `json:"redirect_chain"`
	DurationMs    int64     `json:"duration_ms"`
	NotModified   bool      `json:"not_modified"`
	Success       bool      `json:"success"`
	Error         string    `json:"error"`
}

// GetFeedDiagnostics 返回单个订阅的诊断信息：当前状态、最近抓取历史与重定向链路。
func (h *Handler) GetFeedDiagnostics(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "订阅 ID 不合法", "api.errors.feedIdInvalid", nil)
		return
	}
	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		fail(c, http.StatusNotFound, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}
	feed.DisplayTitle = feed.ResolveDisplayTitle()
	history, err := service.LoadFetchHistory(h.DB, feed.ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取诊断历史失败", "api.errors.readHistoryFailed", nil)
		return
	}
	items := make([]feedHistoryDTO, 0, len(history))
	for _, item := range history {
		items = append(items, feedHistoryDTO{
			ID:            item.ID,
			AttemptedAt:   item.AttemptedAt,
			StatusCode:    item.StatusCode,
			FinalURL:      item.FinalURL,
			RedirectChain: service.DecodeRedirectChain(item.RedirectChain),
			DurationMs:    item.DurationMs,
			NotModified:   item.NotModified,
			Success:       item.Success,
			Error:         item.Error,
		})
	}
	latestChain := []string{}
	if len(items) > 0 {
		latestChain = items[0].RedirectChain
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"feed":                  feed,
			"history":               items,
			"latest_redirect_chain": latestChain,
		},
	})
}

// TestFeed 测试当前订阅 URL 是否可访问、可解析（不写入数据库）。
func (h *Handler) TestFeed(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "订阅 ID 不合法", "api.errors.feedIdInvalid", nil)
		return
	}
	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		fail(c, http.StatusNotFound, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	result := service.TestFeedURL(ctx, feed.URL)
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}

// ReprobeFeed 立即重新探测替代订阅链接并保存建议。
func (h *Handler) ReprobeFeed(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "订阅 ID 不合法", "api.errors.feedIdInvalid", nil)
		return
	}
	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		fail(c, http.StatusNotFound, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	found, err := service.RescanFeedAlternatives(ctx, h.DB, feed.ID, feed.URL)
	if err != nil {
		fail(c, http.StatusInternalServerError, "探测替代链接失败: "+err.Error(), "api.errors.reprobeFailed", map[string]any{"detail": err.Error()})
		return
	}
	if found == "" {
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "未找到可用的替代链接", "data": gin.H{"suggested_url": ""}}, "api.feed.noAlternativeFound", nil))
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已找到替代链接", "data": gin.H{"suggested_url": found}}, "api.feed.reprobed", nil))
}

// ResetFeedFailures 手动重置订阅失败计数并恢复自动暂停的订阅。
func (h *Handler) ResetFeedFailures(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "订阅 ID 不合法", "api.errors.feedIdInvalid", nil)
		return
	}
	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		fail(c, http.StatusNotFound, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}
	updates := map[string]interface{}{
		"fail_count":    0,
		"is_failed":     false,
		"last_error":    "",
		"next_fetch_at": time.Time{},
		"auto_disabled": false,
	}
	if feed.AutoDisabled {
		updates["fetch_paused"] = false
	}
	if err := h.DB.Model(&feed).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "重置失败状态失败", "api.errors.operationFailed", nil)
		return
	}
	var fresh database.Feed
	if err := h.DB.First(&fresh, id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}
	fresh.DisplayTitle = fresh.ResolveDisplayTitle()
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已重置失败状态并恢复订阅", "data": fresh}, "api.feed.failuresReset", nil))
}
