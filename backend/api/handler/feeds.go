package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"rss-tracker-backend/api/middleware"
	"rss-tracker-backend/internal/apperr"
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

func (h *Handler) GetFeeds(c *gin.Context) {
	feeds, err := h.feedList()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": feeds})
}

// feedList 读取订阅源并填充展示标题
func (h *Handler) feedList() ([]database.Feed, error) {
	var feeds []database.Feed
	if err := h.DB.Order("folder_id is null desc").Order("folder_id asc").
		Order("sort_order asc").Order("id asc").Find(&feeds).Error; err != nil {
		return nil, err
	}
	for i := range feeds {
		feeds[i].DisplayTitle = feeds[i].ResolveDisplayTitle()
	}
	return feeds, nil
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
		// FolderID 用 RawMessage 区分「未传」(nil) 与显式 null（移到未分组）
		FolderID                 json.RawMessage `json:"folder_id"`
		FetchPaused              *bool           `json:"fetch_paused"`
		FetchInterval            *string         `json:"fetch_interval"`
		FetchPriority            *int            `json:"fetch_priority"`
		RetentionDays            json.RawMessage `json:"retention_days"`
		AutoDisableAfterFailures *int            `json:"auto_disable_after_failures"`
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

	if json.FolderID != nil {
		folderID, err := parseFolderIDField(json.FolderID)
		if err != nil {
			fail(c, http.StatusBadRequest, "分组不合法", "api.errors.folderNotFound", nil)
			return
		}
		if folderID != nil && !h.folderExists(*folderID) {
			fail(c, http.StatusBadRequest, "分组不存在", "api.errors.folderNotFound", nil)
			return
		}
		currentSame := (feed.FolderID == nil && folderID == nil) ||
			(feed.FolderID != nil && folderID != nil && *feed.FolderID == *folderID)
		if !currentSame {
			if folderID == nil {
				updates["folder_id"] = nil
			} else {
				updates["folder_id"] = *folderID
			}
			updates["sort_order"] = h.nextSortOrder(folderID)
		}
	}

	if json.FetchPaused != nil {
		updates["fetch_paused"] = *json.FetchPaused
		updates["auto_disabled"] = false
		if !*json.FetchPaused && feed.AutoDisabled {
			updates["next_fetch_at"] = time.Time{}
		}
	}

	if json.FetchInterval != nil {
		value := strings.TrimSpace(*json.FetchInterval)
		if value == "" {
			updates["fetch_interval"] = ""
		} else {
			normalized, err := settings.NormalizeInterval(value)
			if err != nil {
				failErr(c, http.StatusBadRequest, err.Error(), "api.errors.invalidInterval", err)
				return
			}
			updates["fetch_interval"] = normalized
		}
	}

	if json.FetchPriority != nil {
		if *json.FetchPriority < -1 || *json.FetchPriority > 1 {
			fail(c, http.StatusBadRequest, "抓取优先级不合法", "api.errors.invalidFetchPriority", nil)
			return
		}
		updates["fetch_priority"] = *json.FetchPriority
	}

	if json.RetentionDays != nil {
		raw := strings.TrimSpace(string(json.RetentionDays))
		if raw == "" || raw == "null" {
			updates["retention_days"] = nil
		} else {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 0 || parsed > settings.MaxRetentionDays {
				fail(c, http.StatusBadRequest, "保留天数不合法", "api.errors.retentionDaysOutOfRange", map[string]any{"max": settings.MaxRetentionDays})
				return
			}
			updates["retention_days"] = parsed
		}
	}

	if json.AutoDisableAfterFailures != nil {
		if *json.AutoDisableAfterFailures < 0 || *json.AutoDisableAfterFailures > 100 {
			fail(c, http.StatusBadRequest, "自动暂停失败次数不合法", "api.errors.autoDisableOutOfRange", map[string]any{"max": 100})
			return
		}
		updates["auto_disable_after_failures"] = *json.AutoDisableAfterFailures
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
			if err := h.DB.Model(&database.Feed{}).Where("url = ? AND id != ?", discoveredURL, id).Count(&count).Error; err != nil {
				fail(c, http.StatusInternalServerError, "保存失败", "api.errors.saveFailed", nil)
				return
			}
			if count > 0 {
				fail(c, http.StatusBadRequest, "该链接已被其他订阅使用", "api.errors.feedUrlInUse", nil)
				return
			}

			updates["url"] = discoveredURL
			updates["fail_count"] = 0
			updates["is_failed"] = false
			updates["last_error"] = ""
			updates["suggested_url"] = ""
			updates["etag"] = ""
			updates["last_modified"] = ""
			updates["final_url"] = ""
			updates["next_fetch_at"] = time.Time{}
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
	if err := h.DB.First(&fresh, id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}
	fresh.DisplayTitle = fresh.ResolveDisplayTitle()
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "保存成功", "data": fresh}, "api.feed.updated", nil))
}

// parseFolderIDField 解析 folder_id 字段：null/空字符串/none/0 表示移到未分组，数字表示目标分组。
func parseFolderIDField(raw json.RawMessage) (*uint, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return nil, nil
	}
	if strings.HasPrefix(text, "\"") {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		value = strings.TrimSpace(value)
		if value == "" || strings.EqualFold(value, "none") || strings.EqualFold(value, "null") {
			return nil, nil
		}
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return nil, err
		}
		if parsed == 0 {
			return nil, nil
		}
		id := uint(parsed)
		return &id, nil
	}
	var id uint
	if err := json.Unmarshal(raw, &id); err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, nil
	}
	return &id, nil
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
		if err := tx.Where("feed_id IN ?", ids).Delete(&database.FeedFetchHistory{}).Error; err != nil {
			return err
		}
		if err := tx.Where("feed_id IN ?", ids).Delete(&database.Rule{}).Error; err != nil {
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
	if err := h.DB.Model(&database.Feed{}).Where("url = ? AND id != ?", feed.SuggestedURL, id).Count(&count).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存失败", "api.errors.saveFailed", nil)
		return
	}
	if count > 0 {
		fail(c, http.StatusBadRequest, "该链接已被其他订阅使用", "api.errors.feedUrlInUse", nil)
		return
	}
	newURL := feed.SuggestedURL

	// 替换 URL 并重置状态
	updates := map[string]interface{}{
		"url":           newURL,
		"suggested_url": "",
		"fail_count":    0,
		"is_failed":     false,
		"last_error":    "",
		"etag":          "",
		"last_modified": "",
		"final_url":     "",
		"next_fetch_at": time.Time{},
	}
	if err := h.DB.Model(&feed).Where("id = ?", feed.ID).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存失败", "api.errors.saveFailed", nil)
		return
	}
	// 同步内存中的 URL，避免异步抓取仍然使用旧地址
	feed.URL = newURL
	feed.SuggestedURL = ""
	feed.FailCount = 0
	feed.IsFailed = false
	feed.LastError = ""
	feed.ETag = ""
	feed.LastModified = ""
	feed.FinalURL = ""
	feed.NextFetchAt = time.Time{}
	// 用独立副本交给异步抓取，避免与 handler 返回后的共享状态相互影响
	targetFeed := feed
	go service.FetchAndSync(h.DB, &targetFeed, h.fetchOptions())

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
	if middleware.IsAPIToken(c) && json.Action != "refresh" {
		fail(c, http.StatusForbidden, "该接口需要登录会话或更高权限", "api.errors.apiTokenForbidden", nil)
		return
	}

	// 只保留真实存在的订阅
	var ids []uint
	if err := h.DB.Model(&database.Feed{}).Where("id IN ?", json.IDs).Pluck("id", &ids).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}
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
		err := h.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&database.Article{}).Where("feed_id IN ? AND is_read = ?", ids, false).Count(&total).Error; err != nil {
				return err
			}
			if err := tx.Model(&database.Article{}).Where("feed_id IN ?", ids).Update("is_read", true).Error; err != nil {
				return err
			}
			return tx.Model(&database.Feed{}).Where("id IN ?", ids).UpdateColumn("unread_count", 0).Error
		})
		if err != nil {
			fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
			return
		}
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "已标记为已读", "data": gin.H{"affected": total}}, "api.article.markedRead", map[string]any{"count": total}))

	case "refresh":
		var feeds []database.Feed
		if err := h.DB.Where("id IN ?", ids).Find(&feeds).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		opts := h.fetchOptions()
		opts.IgnoreBackoff = true
		opts.IncludePaused = true
		opts.RespectSchedule = false
		summary := service.FetchAll(ctx, h.DB, feeds, opts)
		if summary.AlreadyRunning {
			fail(c, http.StatusConflict, "已有刷新任务在进行中，请稍后再试", "api.fetch.alreadyRunning", nil)
			return
		}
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
		err := h.DB.Transaction(func(tx *gorm.DB) error {
			for _, id := range ids {
				updates := map[string]interface{}{"sort_order": order}
				if folderID == nil {
					updates["folder_id"] = nil
				} else {
					updates["folder_id"] = *folderID
				}
				if err := tx.Model(&database.Feed{}).Where("id = ?", id).Updates(updates).Error; err != nil {
					return err
				}
				order++
			}
			return nil
		})
		if err != nil {
			fail(c, http.StatusInternalServerError, "保存失败", "api.errors.saveFailed", nil)
			return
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
	ID               uint       `json:"id"`
	DisplayTitle     string     `json:"display_title"`
	URL              string     `json:"url"`
	FinalURL         string     `json:"final_url"`
	FolderID         *uint      `json:"folder_id"`
	FolderName       string     `json:"folder_name"`
	LastFetch        *time.Time `json:"last_fetch"`
	LastFetchAttempt *time.Time `json:"last_fetch_attempt"`
	NextFetchAt      *time.Time `json:"next_fetch_at"`
	Fetching         bool       `json:"fetching"`
	LastDurationMs   int64      `json:"last_duration_ms"`
	FailCount        int        `json:"fail_count"`
	IsFailed         bool       `json:"is_failed"`
	LastError        string     `json:"last_error"`
	SuggestedURL     string     `json:"suggested_url"`
	UnreadCount      int        `json:"unread_count"`
	ArticleCount     int        `json:"article_count"`
	StarredCount     int        `json:"starred_count"`
	FetchPaused      bool       `json:"fetch_paused"`
	AutoDisabled     bool       `json:"auto_disabled"`
	FetchInterval    string     `json:"fetch_interval"`
	FetchPriority    int        `json:"fetch_priority"`
	RetentionDays    *int       `json:"retention_days"`
	AutoDisableAfter int        `json:"auto_disable_after_failures"`
	LastHTTPStatus   int        `json:"last_http_status"`
	LastFinalURL     string     `json:"last_final_url"`
	LastRedirects    []string   `json:"last_redirect_chain"`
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
	h.DB.Model(&database.Article{}).Where("is_ignored = ?", false).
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
	latestHistory, _ := service.LatestFetchHistoryMap(h.DB)

	statuses := make([]feedStatus, 0, len(feeds))
	fetching := service.FetchingFeedIDs()
	var totalUnread, totalArticles, totalStarred, failedFeeds int
	for _, f := range feeds {
		item := feedStatus{
			ID:               f.ID,
			DisplayTitle:     f.ResolveDisplayTitle(),
			URL:              f.URL,
			FinalURL:         f.FinalURL,
			FolderID:         f.FolderID,
			LastDurationMs:   f.LastDurationMs,
			FailCount:        f.FailCount,
			IsFailed:         f.IsFailed,
			LastError:        f.LastError,
			SuggestedURL:     f.SuggestedURL,
			Fetching:         fetching[f.ID],
			FetchPaused:      f.FetchPaused,
			AutoDisabled:     f.AutoDisabled,
			FetchInterval:    f.FetchInterval,
			FetchPriority:    f.FetchPriority,
			RetentionDays:    f.RetentionDays,
			AutoDisableAfter: f.AutoDisableAfterFailures,
		}
		if f.FolderID != nil {
			item.FolderName = folderNames[*f.FolderID]
		}
		if !f.LastFetch.IsZero() {
			lastFetch := f.LastFetch
			item.LastFetch = &lastFetch
		}
		if !f.LastFetchAttempt.IsZero() {
			lastAttempt := f.LastFetchAttempt
			item.LastFetchAttempt = &lastAttempt
		}
		if !f.NextFetchAt.IsZero() {
			nextFetch := f.NextFetchAt
			item.NextFetchAt = &nextFetch
		}
		if idx, ok := statMap[f.ID]; ok {
			item.ArticleCount = stats[idx].ArticleCount
			item.UnreadCount = stats[idx].UnreadCount
			item.StarredCount = stats[idx].StarredCount
		}
		if latest, ok := latestHistory[f.ID]; ok {
			item.LastHTTPStatus = latest.StatusCode
			item.LastFinalURL = latest.FinalURL
			item.LastRedirects = service.DecodeRedirectChain(latest.RedirectChain)
		} else {
			item.LastRedirects = []string{}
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

	opts := h.fetchOptions()
	opts.IgnoreBackoff = true
	opts.IncludePaused = false
	summary := service.FetchAll(ctx, h.DB, feeds, opts)
	if summary.AlreadyRunning {
		fail(c, http.StatusConflict, "已有刷新任务在进行中，请稍后再试", "api.fetch.alreadyRunning", nil)
		return
	}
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
	days := current.RetentionDays
	daysProvided := false
	if raw, ok := c.GetQuery("days"); ok {
		parsed, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || parsed < 0 || parsed > settings.MaxRetentionDays {
			fail(c, http.StatusBadRequest, "保留天数不合法", "api.errors.retentionDaysOutOfRange", map[string]any{"max": settings.MaxRetentionDays})
			return
		}
		days = parsed
		daysProvided = true
	}
	scope := current.RetentionScope
	if raw, ok := c.GetQuery("scope"); ok {
		value := strings.ToLower(strings.TrimSpace(raw))
		if value != settings.ScopeRead && value != settings.ScopeAll {
			fail(c, http.StatusBadRequest, "保留范围不合法", "api.errors.invalidRetentionScope", map[string]any{"read": settings.ScopeRead, "all": settings.ScopeAll})
			return
		}
		scope = value
	}
	vacuum := false
	if raw, ok := c.GetQuery("vacuum"); ok {
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			fail(c, http.StatusBadRequest, "vacuum 参数不合法", "api.errors.invalidRequest", nil)
			return
		}
		vacuum = parsed
	}

	var deleted int64
	var err error
	if daysProvided {
		deleted, err = service.CleanupOldArticles(h.DB, days, scope)
	} else {
		deleted, err = service.CleanupWithPolicies(h.DB, current.RetentionDays, scope)
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "清理失败: "+err.Error(), "api.errors.cleanupFailed", map[string]any{"detail": err.Error()})
		return
	}

	vacuumed := false
	if vacuum && deleted > 0 {
		if err := service.VacuumDatabase(h.DB); err != nil {
			utils.Warnf("[Cleanup] VACUUM 失败（可忽略）: %v", err)
		} else {
			vacuumed = true
		}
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
		"data":    gin.H{"deleted": deleted, "retention_days": days, "scope": scope, "vacuumed": vacuumed},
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
