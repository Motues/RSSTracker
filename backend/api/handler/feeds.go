package handler

import (
	"context"
	"errors"
	"net/http"
	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *Handler) GetFeeds(c *gin.Context) {
	var feeds []database.Feed
	if err := h.DB.Order("folder_id is null desc").Order("folder_id asc").
		Order("sort_order asc").Order("id asc").Find(&feeds).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}
	for i := range feeds {
		feeds[i].DisplayTitle = feeds[i].ResolveDisplayTitle()
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": feeds})
}

func (h *Handler) AddFeed(c *gin.Context) {
	var json struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		fail(c, http.StatusBadRequest, "请填写订阅链接", "api.errors.feedUrlRequired", nil)
		return
	}

	original := strings.TrimSpace(json.URL)
	feedURL, discovered, err := service.DiscoverFeedURL(original)
	if err != nil {
		failDiscover(c, "未找到有效的 RSS 订阅链接，请确认地址是否正确", err)
		return
	}

	var existing database.Feed
	if err := h.DB.Where("url = ?", feedURL).First(&existing).Error; err == nil {
		message := "该订阅已存在"
		key := "api.errors.feedAlreadyExists"
		var params map[string]any
		if discovered {
			message = "已自动找到订阅链接，但它已经在订阅列表里了：" + feedURL
			key = "api.errors.feedAlreadyExistsDiscovered"
			params = map[string]any{"url": feedURL}
		}
		body := gin.H{"code": 400, "message": message, "data": gin.H{"url": feedURL, "existing_id": existing.ID}}
		c.JSON(http.StatusBadRequest, withMessage(body, key, params))
		return
	}

	feed := database.Feed{URL: feedURL, SortOrder: h.nextSortOrder(nil)}
	if err := h.DB.Create(&feed).Error; err != nil {
		fail(c, http.StatusBadRequest, "该订阅已存在", "api.errors.feedAlreadyExists", nil)
		return
	}

	// 首次抓取同步执行，让用户立刻看到标题与文章数
	res := service.FetchAndSync(h.DB, &feed, h.fetchOptions())

	message := "订阅添加成功"
	key := "api.feed.added"
	var params map[string]any
	if discovered {
		message = "已自动识别订阅链接并添加"
		key = "api.feed.addedDiscovered"
	}
	if res.Err != nil {
		message = "订阅已添加，但首次抓取失败：" + res.Err.Error()
		key = "api.feed.addedFetchFailed"
		params = map[string]any{"error": res.Err.Error()}
	}

	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": message,
		"data": gin.H{
			"id":           feed.ID,
			"url":          feed.URL,
			"original_url": original,
			"discovered":   discovered,
			"title":        feed.ResolveDisplayTitle(),
			"new_articles": res.NewArticles,
			"skipped_old":  res.Skipped,
		},
	}, key, params))
}

// UpdateFeed 修改订阅链接或自定义标题
func (h *Handler) UpdateFeed(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "订阅 ID 不合法", "api.errors.feedIdInvalid", nil)
		return
	}

	var json struct {
		URL         *string `json:"url"`
		CustomTitle *string `json:"custom_title"`
		FolderID    *uint   `json:"folder_id"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}

	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		fail(c, http.StatusNotFound, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}

	updates := map[string]interface{}{}

	if json.CustomTitle != nil {
		updates["custom_title"] = strings.TrimSpace(*json.CustomTitle)
	}

	urlChanged := false
	if json.URL != nil {
		newURL := strings.TrimSpace(*json.URL)
		if newURL != "" && newURL != feed.URL {
			discoveredURL, _, err := service.DiscoverFeedURL(newURL)
			if err != nil {
				failDiscover(c, "未找到有效的 RSS 订阅链接", err)
				return
			}

			var count int64
			h.DB.Model(&database.Feed{}).Where("url = ? AND id != ?", discoveredURL, id).Count(&count)
			if count > 0 {
				fail(c, http.StatusBadRequest, "该链接已被其他订阅使用", "api.errors.feedUrlInUse", nil)
				return
			}

			updates["url"] = discoveredURL
			updates["fail_count"] = 0
			updates["is_failed"] = false
			updates["last_error"] = ""
			urlChanged = true
		}
	}

	if len(updates) > 0 {
		// 注意：必须用 map 传零值，struct 的 Updates 会跳过零值字段
		if err := h.DB.Model(&feed).Updates(updates).Error; err != nil {
			fail(c, http.StatusInternalServerError, "保存失败", "api.errors.saveFailed", nil)
			return
		}
	}

	// 链接变更后立即重新抓取，避免继续用旧内容
	if urlChanged {
		feed.URL = updates["url"].(string)
		go service.FetchAndSync(h.DB, &feed, h.fetchOptions())
	}

	var fresh database.Feed
	h.DB.First(&fresh, id)
	fresh.DisplayTitle = fresh.ResolveDisplayTitle()
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "保存成功", "data": fresh}, "api.feed.updated", nil))
}

// nextSortOrder 计算某个分组下的下一个排序值
func (h *Handler) nextSortOrder(folderID *uint) int {
	var maxOrder int
	query := h.DB.Model(&database.Feed{})
	if folderID == nil {
		query = query.Where("folder_id IS NULL")
	} else {
		query = query.Where("folder_id = ?", *folderID)
	}
	query.Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder)
	return maxOrder + 1
}

func (h *Handler) DeleteFeed(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "订阅 ID 不合法", "api.errors.feedIdInvalid", nil)
		return
	}
	if !h.feedExists(id) {
		fail(c, http.StatusNotFound, "订阅不存在", "api.errors.feedNotFound", nil)
		return
	}

	if err := h.deleteFeeds([]uint{id}); err != nil {
		fail(c, http.StatusInternalServerError, "删除失败", "api.errors.deleteFailed", nil)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "Feed deleted successfully"}, "api.feed.deleted", nil))
}

// deleteFeeds 删除订阅源及其文章与删除记录
func (h *Handler) deleteFeeds(ids []uint) error {
	return h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("feed_id IN ?", ids).Delete(&database.Article{}).Error; err != nil {
			return err
		}
		// 订阅都删了，它名下的删除记录也没有意义；留着反而会在重建同名订阅时挡住老文章
		if err := tx.Where("feed_id IN ?", ids).Delete(&database.ArticleTombstone{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&database.Feed{}).Error
	})
}

// GetFeedSuggest 获取订阅源的自动扫描替代链接
func (h *Handler) GetFeedSuggest(c *gin.Context) {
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
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": gin.H{
		"suggested_url": feed.SuggestedURL,
	}})
}

// ApplyFeedSuggest 一键替换为自动扫描到的替代链接
func (h *Handler) ApplyFeedSuggest(c *gin.Context) {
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
	if feed.SuggestedURL == "" {
		fail(c, http.StatusBadRequest, "暂未找到替代链接", "api.errors.noSuggestedUrl", nil)
		return
	}

	// 检查新 URL 是否与其他 feed 冲突
	var count int64
	h.DB.Model(&database.Feed{}).Where("url = ? AND id != ?", feed.SuggestedURL, id).Count(&count)
	if count > 0 {
		fail(c, http.StatusBadRequest, "该链接已被其他订阅使用", "api.errors.feedUrlInUse", nil)
		return
	}

	// 替换 URL 并重置状态
	h.DB.Model(&feed).Updates(map[string]interface{}{
		"url":           feed.SuggestedURL,
		"suggested_url": "",
		"fail_count":    0,
		"is_failed":     false,
		"last_error":    "",
	})

	go service.FetchAndSync(h.DB, &feed, h.fetchOptions())

	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已替换为新的订阅链接"}, "api.feed.suggestApplied", nil))
}

// BatchFeeds 订阅源批量操作：删除 / 标记已读 / 刷新 / 移动到分组
func (h *Handler) BatchFeeds(c *gin.Context) {
	var json struct {
		Action string  `json:"action"`
		IDs    []uint  `json:"ids"`
		MoveTo *string `json:"move_to"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}
	if len(json.IDs) == 0 {
		fail(c, http.StatusBadRequest, "请先选择订阅", "api.errors.feedsNotSelected", nil)
		return
	}

	// 只保留真实存在的订阅
	var ids []uint
	h.DB.Model(&database.Feed{}).Where("id IN ?", json.IDs).Pluck("id", &ids)
	if len(ids) == 0 {
		fail(c, http.StatusBadRequest, "所选订阅不存在", "api.errors.selectedFeedsNotFound", nil)
		return
	}

	switch json.Action {
	case "delete":
		if err := h.deleteFeeds(ids); err != nil {
			fail(c, http.StatusInternalServerError, "删除失败", "api.errors.deleteFailed", nil)
			return
		}
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已删除订阅", "data": gin.H{"affected": len(ids)}}, "api.feed.batchDeleted", map[string]any{"count": len(ids)}))

	case "mark_read":
		var total int64
		h.DB.Model(&database.Article{}).Where("feed_id IN ? AND is_read = ?", ids, false).Count(&total)
		if err := h.DB.Model(&database.Article{}).Where("feed_id IN ?", ids).Update("is_read", true).Error; err != nil {
			fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
			return
		}
		h.DB.Model(&database.Feed{}).Where("id IN ?", ids).UpdateColumn("unread_count", 0)
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已标记为已读", "data": gin.H{"affected": total}}, "api.article.markedRead", map[string]any{"count": total}))

	case "refresh":
		var feeds []database.Feed
		h.DB.Where("id IN ?", ids).Find(&feeds)
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		summary := service.FetchAll(ctx, h.DB, feeds, h.fetchOptions())
		c.JSON(http.StatusOK, withMessage(gin.H{
			"code":    200,
			"message": "刷新完成",
			"data":    gin.H{"affected": len(ids), "summary": summary},
		}, "api.feed.refreshed", map[string]any{"count": len(ids)}))

	case "move":
		var folderID *uint
		if json.MoveTo != nil && *json.MoveTo != "" && *json.MoveTo != "none" {
			parsed, err := parseUint(*json.MoveTo)
			if err != nil || !h.folderExists(parsed) {
				fail(c, http.StatusBadRequest, "分组不存在", "api.errors.folderNotFound", nil)
				return
			}
			folderID = &parsed
		}
		order := h.nextSortOrder(folderID)
		for _, id := range ids {
			h.DB.Model(&database.Feed{}).Where("id = ?", id).Updates(map[string]interface{}{
				"folder_id":  folderID,
				"sort_order": order,
			})
			order++
		}
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已移动分组", "data": gin.H{"affected": len(ids)}}, "api.feed.moved", map[string]any{"count": len(ids)}))

	default:
		fail(c, http.StatusBadRequest, "不支持的操作", "api.errors.unsupportedAction", nil)
	}
}

// reorderItem 拖拽排序时的单项
type reorderItem struct {
	ID        uint  `json:"id"`
	FolderID  *uint `json:"folder_id"`
	SortOrder int   `json:"sort_order"`
}

// ReorderFeeds 保存侧边栏拖拽后的顺序与分组归属
func (h *Handler) ReorderFeeds(c *gin.Context) {
	var json struct {
		Items []reorderItem `json:"items"`
	}
	if err := c.ShouldBindJSON(&json); err != nil || len(json.Items) == 0 {
		fail(c, http.StatusBadRequest, "请求格式不正确", "api.errors.invalidRequest", nil)
		return
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		for _, item := range json.Items {
			if item.FolderID != nil {
				var count int64
				tx.Model(&database.Folder{}).Where("id = ?", *item.FolderID).Count(&count)
				if count == 0 {
					return apperr.New("api.errors.folderNotFound", "分组不存在", nil)
				}
			}
			if err := tx.Model(&database.Feed{}).Where("id = ?", item.ID).Updates(map[string]interface{}{
				"folder_id":  item.FolderID,
				"sort_order": item.SortOrder,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		failErr(c, http.StatusBadRequest, err.Error(), "api.errors.saveOrderFailed", err)
		return
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "顺序已保存"}, "api.feed.orderSaved", nil))
}

// feedStatus 状态面板里的单个订阅源信息
type feedStatus struct {
	ID             uint       `json:"id"`
	DisplayTitle   string     `json:"display_title"`
	URL            string     `json:"url"`
	FolderID       *uint      `json:"folder_id"`
	FolderName     string     `json:"folder_name"`
	LastFetch      *time.Time `json:"last_fetch"`
	LastDurationMs int64      `json:"last_duration_ms"`
	FailCount      int        `json:"fail_count"`
	IsFailed       bool       `json:"is_failed"`
	LastError      string     `json:"last_error"`
	SuggestedURL   string     `json:"suggested_url"`
	UnreadCount    int        `json:"unread_count"`
	ArticleCount   int        `json:"article_count"`
	StarredCount   int        `json:"starred_count"`
}

// GetFeedStatus 抓取状态 / 诊断面板数据
func (h *Handler) GetFeedStatus(c *gin.Context) {
	var feeds []database.Feed
	if err := h.DB.Order("is_failed desc").Order("fail_count desc").Order("id asc").Find(&feeds).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}

	var stats []struct {
		FeedID       uint
		ArticleCount int
		UnreadCount  int
		StarredCount int
	}
	h.DB.Model(&database.Article{}).
		Select(`feed_id,
			COUNT(*) as article_count,
			SUM(CASE WHEN is_read = 0 THEN 1 ELSE 0 END) as unread_count,
			SUM(CASE WHEN is_starred = 1 THEN 1 ELSE 0 END) as starred_count`).
		Group("feed_id").Scan(&stats)

	statMap := make(map[uint]int, len(stats))
	for i, s := range stats {
		statMap[s.FeedID] = i
	}
	folderNames := h.folderNameMap()

	statuses := make([]feedStatus, 0, len(feeds))
	var totalUnread, totalArticles, totalStarred, failedFeeds int
	for _, f := range feeds {
		item := feedStatus{
			ID:             f.ID,
			DisplayTitle:   f.ResolveDisplayTitle(),
			URL:            f.URL,
			FolderID:       f.FolderID,
			LastDurationMs: f.LastDurationMs,
			FailCount:      f.FailCount,
			IsFailed:       f.IsFailed,
			LastError:      f.LastError,
			SuggestedURL:   f.SuggestedURL,
		}
		if f.FolderID != nil {
			item.FolderName = folderNames[*f.FolderID]
		}
		if !f.LastFetch.IsZero() {
			lastFetch := f.LastFetch
			item.LastFetch = &lastFetch
		}
		if idx, ok := statMap[f.ID]; ok {
			item.ArticleCount = stats[idx].ArticleCount
			item.UnreadCount = stats[idx].UnreadCount
			item.StarredCount = stats[idx].StarredCount
		}

		// 顺带纠正可能漂移的未读计数
		if item.UnreadCount != f.UnreadCount {
			h.DB.Model(&database.Feed{}).Where("id = ?", f.ID).UpdateColumn("unread_count", item.UnreadCount)
		}

		totalUnread += item.UnreadCount
		totalArticles += item.ArticleCount
		totalStarred += item.StarredCount
		if f.IsFailed {
			failedFeeds++
		}
		statuses = append(statuses, item)
	}

	var folderCount int64
	h.DB.Model(&database.Folder{}).Count(&folderCount)

	current := h.currentSettings()

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"feeds": statuses,
			"summary": gin.H{
				"feeds":           len(feeds),
				"folders":         folderCount,
				"articles":        totalArticles,
				"unread":          totalUnread,
				"starred":         totalStarred,
				"failed_feeds":    failedFeeds,
				"retention_days":  current.RetentionDays,
				"retention_scope": current.RetentionScope,
				"fetch_interval":  current.FetchInterval,
				"concurrency":     current.FetchConcurrency,
			},
		},
	})
}

// ManualFetch 手动触发更新。同步等待抓取结束（最多 3 分钟），便于前端拿到准确结果。
func (h *Handler) ManualFetch(c *gin.Context) {
	var feeds []database.Feed
	if err := h.DB.Find(&feeds).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}
	if len(feeds) == 0 {
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "暂无订阅源", "data": service.FetchSummary{}}, "api.fetch.noFeeds", nil))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	summary := service.FetchAll(ctx, h.DB, feeds, h.fetchOptions())
	message := "更新完成"
	key := "api.fetch.completed"
	if summary.TimedOut {
		message = "更新超时，部分订阅可能未完成，可稍后刷新查看"
		key = "api.fetch.timedOut"
	}
	if summary.SkippedOld > 0 {
		message += "（跳过 " + strconv.Itoa(summary.SkippedOld) + " 篇超期或已删除的文章）"
	}

	params := map[string]any{
		"succeeded":    summary.Succeeded,
		"failed":       summary.Failed,
		"new_articles": summary.NewArticles,
		"skipped_old":  summary.SkippedOld,
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": message, "data": summary}, key, params))
}

// ManualCleanup 手动清理历史文章（默认使用设置里的保留天数与范围）
func (h *Handler) ManualCleanup(c *gin.Context) {
	current := h.currentSettings()
	days := queryInt(c, "days", current.RetentionDays)
	scope := strings.TrimSpace(c.DefaultQuery("scope", current.RetentionScope))

	deleted, err := service.CleanupOldArticles(h.DB, days, scope)
	if err != nil {
		fail(c, http.StatusInternalServerError, "清理失败: "+err.Error(), "api.errors.cleanupFailed", map[string]any{"detail": err.Error()})
		return
	}

	message := "没有需要清理的文章"
	key := "api.cleanup.none"
	var params map[string]any
	if deleted > 0 {
		message = "已清理 " + strconv.FormatInt(deleted, 10) + " 篇历史文章"
		key = "api.cleanup.done"
		params = map[string]any{"count": deleted}
	}
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": message,
		"data":    gin.H{"deleted": deleted, "retention_days": days, "scope": scope},
	}, key, params))
}

// failDiscover 把发现订阅链接时的错误映射为稳定 key。
func failDiscover(c *gin.Context, noFeedMessage string, err error) {
	if errors.Is(err, service.ErrNoFeedFound) {
		fail(c, http.StatusBadRequest, noFeedMessage, "api.errors.noFeedFound", nil)
		return
	}
	if key, params, ok := apperr.Details(err); ok {
		fail(c, http.StatusBadRequest, err.Error(), key, params)
		return
	}
	fail(c, http.StatusBadRequest, err.Error(), "api.errors.unreachableAddressDetail", map[string]any{"detail": err.Error()})
}
