package handler

import (
	"net/http"
	"rss-tracker-backend/internal/database"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// articleDTO 返回给前端的文章，附带订阅源信息，省去前端二次查找
type articleDTO struct {
	database.Article
	FeedTitle  string `json:"feed_title"`
	FolderID   *uint  `json:"folder_id"`
	FolderName string `json:"folder_name"`
}

// articleScope 把 /api/articles 的过滤条件封装成可复用的 scopes，
// 这样列表查询与“全部标记已读”可以共享同一套筛选逻辑。
func (h *Handler) articleScope(c *gin.Context) func(*gorm.DB) *gorm.DB {
	feedID := strings.TrimSpace(c.Query("feed_id"))
	folderID := strings.TrimSpace(c.Query("folder_id"))
	readStatus := strings.ToLower(strings.TrimSpace(c.DefaultQuery("read_status", "unread")))
	keyword := strings.TrimSpace(c.Query("q"))
	timeRange := strings.ToLower(strings.TrimSpace(c.DefaultQuery("range", "all")))
	starred, hasStarred := wantsStarred(c)

	return func(db *gorm.DB) *gorm.DB {
		if feedID != "" {
			db = db.Where("feed_id = ?", feedID)
		}
		if folderID != "" {
			if folderID == "none" {
				db = db.Where("feed_id IN (SELECT id FROM feeds WHERE folder_id IS NULL)")
			} else {
				db = db.Where("feed_id IN (SELECT id FROM feeds WHERE folder_id = ?)", folderID)
			}
		}
		switch readStatus {
		case "unread":
			db = db.Where("is_read = ?", false)
		case "read":
			db = db.Where("is_read = ?", true)
		}
		if hasStarred {
			db = db.Where("is_starred = ?", starred)
		}
		if keyword != "" {
			like := "%" + escapeLike(keyword) + "%"
			db = db.Where(`(title LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\')`, like, like)
		}
		if since, ok := rangeStart(timeRange); ok {
			db = db.Where("pub_date >= ?", since)
		}
		return db
	}
}

// rangeStart 把时间范围参数换算成起始时间
func rangeStart(value string) (time.Time, bool) {
	now := time.Now()
	switch value {
	case "today":
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), true
	case "3d":
		return now.AddDate(0, 0, -3), true
	case "7d":
		return now.AddDate(0, 0, -7), true
	case "30d":
		return now.AddDate(0, 0, -30), true
	default:
		return time.Time{}, false
	}
}

func (h *Handler) GetArticles(c *gin.Context) {
	page := queryInt(c, "page", 1)
	if page < 1 {
		page = 1
	}
	size := queryInt(c, "size", 10)
	if size < 1 {
		size = 10
	}
	if size > 500 {
		size = 500
	}
	sortOrder := "desc"
	if strings.EqualFold(c.Query("sort"), "asc") {
		sortOrder = "asc"
	}
	groupByFeed := strings.EqualFold(c.Query("group"), "feed")

	scope := h.articleScope(c)

	var total int64
	if err := h.DB.Model(&database.Article{}).Scopes(scope).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "查询文章失败"})
		return
	}

	query := h.DB.Model(&database.Article{}).Scopes(scope)
	if groupByFeed {
		query = query.Order("feed_id asc").Order("pub_date " + sortOrder)
	} else {
		query = query.Order("pub_date " + sortOrder)
	}

	var articles []database.Article
	if err := query.Offset((page - 1) * size).Limit(size).Find(&articles).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "查询文章失败"})
		return
	}

	items := h.decorateArticles(articles)

	// 向上取整，避免总数正好是 size 整数倍时多出一页空白
	totalPages := int((total + int64(size) - 1) / int64(size))
	if totalPages < 1 {
		totalPages = 1
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"total_articles": total,
			"articles":       items,
			"current_page":   page,
			"page_size":      size,
			"total_pages":    totalPages,
		},
	})
}

// decorateArticles 为文章补上订阅源标题与分组信息
func (h *Handler) decorateArticles(articles []database.Article) []articleDTO {
	items := make([]articleDTO, 0, len(articles))
	if len(articles) == 0 {
		return items
	}

	feedIDs := make([]uint, 0, len(articles))
	seen := map[uint]bool{}
	for _, a := range articles {
		if !seen[a.FeedID] {
			seen[a.FeedID] = true
			feedIDs = append(feedIDs, a.FeedID)
		}
	}

	var feeds []database.Feed
	h.DB.Where("id IN ?", feedIDs).Find(&feeds)
	feedMap := make(map[uint]database.Feed, len(feeds))
	for _, f := range feeds {
		feedMap[f.ID] = f
	}

	folderNames := h.folderNameMap()

	for _, a := range articles {
		dto := articleDTO{Article: a}
		if f, ok := feedMap[a.FeedID]; ok {
			dto.FeedTitle = f.ResolveDisplayTitle()
			dto.FolderID = f.FolderID
			if f.FolderID != nil {
				dto.FolderName = folderNames[*f.FolderID]
			}
		} else {
			dto.FeedTitle = "未知订阅源"
		}
		items = append(items, dto)
	}
	return items
}

// folderNameMap 返回 分组ID → 分组名 的映射
func (h *Handler) folderNameMap() map[uint]string {
	var folders []database.Folder
	h.DB.Find(&folders)
	names := make(map[uint]string, len(folders))
	for _, f := range folders {
		names[f.ID] = f.Name
	}
	return names
}

func (h *Handler) MarkRead(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "文章 ID 不合法"})
		return
	}

	var article database.Article
	if err := h.DB.First(&article, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "Article not found"})
		return
	}
	if !article.IsRead {
		h.DB.Model(&article).Update("is_read", true)
		h.DB.Model(&database.Feed{}).Where("id = ?", article.FeedID).
			UpdateColumn("unread_count", gorm.Expr("MAX(unread_count - 1, 0)"))
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "message": "Article marked as read"})
}

func (h *Handler) MarkUnread(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "文章 ID 不合法"})
		return
	}

	var article database.Article
	if err := h.DB.First(&article, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "Article not found"})
		return
	}
	if article.IsRead {
		h.DB.Model(&article).Update("is_read", false)
		h.DB.Model(&database.Feed{}).Where("id = ?", article.FeedID).
			UpdateColumn("unread_count", gorm.Expr("unread_count + 1"))
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "message": "Article marked as unread"})
}

// setStarred 收藏 / 取消收藏
func (h *Handler) setStarred(c *gin.Context, starred bool) {
	id, ok := pathUint(c, "id")
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "文章 ID 不合法"})
		return
	}

	var article database.Article
	if err := h.DB.First(&article, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "Article not found"})
		return
	}
	if err := h.DB.Model(&article).Update("is_starred", starred).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "操作失败"})
		return
	}

	message := "已取消收藏"
	if starred {
		message = "已收藏"
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "message": message, "data": gin.H{"is_starred": starred}})
}

func (h *Handler) StarArticle(c *gin.Context)   { h.setStarred(c, true) }
func (h *Handler) UnstarArticle(c *gin.Context) { h.setStarred(c, false) }

// MarkAllRead 把当前筛选范围内的未读文章标记为已读，并同步各订阅源的未读数
func (h *Handler) MarkAllRead(c *gin.Context) {
	scope := h.articleScope(c)

	var rows []struct {
		FeedID uint
		Cnt    int64
	}
	if err := h.DB.Model(&database.Article{}).Scopes(scope).
		Select("feed_id, COUNT(*) as cnt").
		Where("is_read = ?", false).
		Group("feed_id").Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "操作失败"})
		return
	}

	if len(rows) == 0 {
		c.JSON(http.StatusOK, gin.H{"code": 200, "message": "没有需要标记的文章", "data": gin.H{"affected": 0}})
		return
	}

	if err := h.DB.Model(&database.Article{}).Scopes(scope).
		Where("is_read = ?", false).Update("is_read", true).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "操作失败"})
		return
	}

	var affected int64
	for _, row := range rows {
		affected += row.Cnt
		h.DB.Model(&database.Feed{}).Where("id = ?", row.FeedID).
			UpdateColumn("unread_count", gorm.Expr("MAX(unread_count - ?, 0)", row.Cnt))
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"message": "已标记为已读",
		"data":    gin.H{"affected": affected},
	})
}
