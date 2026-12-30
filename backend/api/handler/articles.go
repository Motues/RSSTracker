package handler

import (
	"encoding/base64"
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"gorm.io/gorm"
)

// articleDTO 返回给前端的文章，附带订阅源信息，省去前端二次查找
type articleDTO struct {
	database.Article
	FeedTitle  string `json:"feed_title"`
	FolderID   *uint  `json:"folder_id"`
	FolderName string `json:"folder_name"`
	// Summary 服务端生成的纯文本摘要（列表默认不再传完整 description）
	Summary string `json:"summary"`
}

// articleSummaryMaxRunes 列表摘要的最大字符数。
const articleSummaryMaxRunes = 300

// articleScope 把 /api/articles 的过滤条件封装成可复用的 scopes，
// 这样列表查询与“全部标记已读”可以共享同一套筛选逻辑。
func (h *Handler) articleScope(c *gin.Context) (func(*gorm.DB) *gorm.DB, error) {
	feedID := strings.TrimSpace(c.Query("feed_id"))
	folderID := strings.TrimSpace(c.Query("folder_id"))
	readStatus := strings.ToLower(strings.TrimSpace(c.DefaultQuery("read_status", "unread")))
	keyword := strings.TrimSpace(c.Query("q"))
	timeRange := strings.ToLower(strings.TrimSpace(c.DefaultQuery("range", "all")))
	starred, hasStarred := wantsStarred(c)
	search, err := parseArticleSearch(keyword)
	if err != nil {
		return nil, err
	}

	return func(db *gorm.DB) *gorm.DB {
		// 规则忽略隐藏的文章默认不出现在列表/搜索/批量操作中
		db = db.Where("articles.is_ignored = ?", false)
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
		db = search.apply(db)
		if since, ok := rangeStart(timeRange); ok {
			// pub_date 已统一按 UTC 文本存储，直接比较即可（不再混用 julianday）。
			db = db.Where("pub_date >= ?", since.UTC())
		}
		return db
	}, nil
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

// 文章列表使用 keyset（游标）分页而不是 offset 分页。
//
// offset 分页在「仅未读」这类会随操作变化的集合上必然漂移：读完第一页的 10 篇后，
// 这 10 篇会从结果集里消失，第二页的 offset=10 就跳过了原本的第 11~20 篇，
// 后台抓取新增文章时又会造成重复。
//
// 游标记录上一页最后一条的 (pub_date, id)：翻页只取"排在它之后"的记录，
// 新文章和刚被标记已读的文章都排在游标之前，因此既不会漏也不会重。
// 游标对客户端不透明，直接回传即可。

// encodeArticleCursor 把 (pub_date 原始文本, id) 编码成不透明游标。
// 这里用数据库里实际存储的 pub_date 文本，避免 Go 的时间格式与 SQLite 文本格式不一致。
func encodeArticleCursor(pubDate string, id uint) string {
	raw := pubDate + "|" + strconv.FormatUint(uint64(id), 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// parseArticleCursor 解析游标；空游标返回 (has=false, ok=true) 表示第一页。
func parseArticleCursor(raw string) (pubDate string, id uint, has bool, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0, false, true
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return "", 0, false, false
	}
	text := string(decoded)
	sep := strings.LastIndex(text, "|")
	if sep <= 0 || sep == len(text)-1 {
		return "", 0, false, false
	}
	parsed, err := strconv.ParseUint(text[sep+1:], 10, 64)
	if err != nil || parsed == 0 {
		return "", 0, false, false
	}
	return text[:sep], uint(parsed), true, true
}

// articleRow 在主查询里直接带出数据库中的 pub_date 文本，省去每页额外的 CAST 查询。
type articleRow struct {
	database.Article
	PubDateText string `gorm:"column:pub_date_text"`
}

func (r articleRow) cursorText() string {
	if r.PubDateText != "" {
		return r.PubDateText
	}
	return r.PubDate.UTC().Format("2006-01-02 15:04:05.999999999-07:00")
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

	cursorPubDate, cursorID, hasCursor, ok := parseArticleCursor(c.Query("cursor"))
	if !ok {
		fail(c, http.StatusBadRequest, "分页游标不合法", "api.errors.invalidCursor", nil)
		return
	}
	// 分组视图一次取完（前端固定 page=1、size=300），不做游标分页
	if groupByFeed {
		hasCursor = false
	}

	scope, scopeErr := h.articleScope(c)
	if scopeErr != nil {
		failErr(c, http.StatusBadRequest, scopeErr.Error(), "api.errors.invalidSearchQuery", scopeErr)
		return
	}

	var total int64
	if err := h.DB.Model(&database.Article{}).Scopes(scope).Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询文章失败", "api.errors.queryArticlesFailed", nil)
		return
	}

	query := h.DB.Model(&database.Article{}).Scopes(scope)
	if hasCursor {
		op := "<"
		if sortOrder == "asc" {
			op = ">"
		}
		// 行值比较：先比 pub_date，相同再比 id，和 ORDER BY 的排序键完全一致
		query = query.Where("(pub_date, id) "+op+" (?, ?)", cursorPubDate, cursorID)
	}
	// id 作为兜底排序键：pub_date 相同的文章在多次查询里顺序必须稳定，否则仍会重复/漏条
	if groupByFeed {
		query = query.Order("feed_id asc").Order("pub_date " + sortOrder).Order("id " + sortOrder)
	} else {
		query = query.Order("pub_date " + sortOrder).Order("id " + sortOrder)
	}
	// 多取一条，用来判断"后面还有没有"，避免总数正好是 size 整数倍时多出一页空白
	fetchSize := size
	if !groupByFeed {
		fetchSize = size + 1
	}
	if hasCursor {
		query = query.Limit(fetchSize)
	} else {
		// 兼容老的 offset 分页调用方（游标缺省时才走这里）
		query = query.Offset((page - 1) * size).Limit(fetchSize)
	}

	var rows []articleRow
	if err := query.Select("articles.*, CAST(articles.pub_date AS TEXT) AS pub_date_text").Find(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "查询文章失败", "api.errors.queryArticlesFailed", nil)
		return
	}

	nextCursor := ""
	if !groupByFeed && len(rows) > size {
		rows = rows[:size]
		nextCursor = encodeArticleCursor(rows[len(rows)-1].cursorText(), rows[len(rows)-1].ID)
	}

	articles := make([]database.Article, len(rows))
	for i := range rows {
		articles[i] = rows[i].Article
	}
	includeDescription := c.Query("include_description") == "1" || strings.EqualFold(c.Query("include_description"), "true")
	items := h.decorateArticles(articles, includeDescription)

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
			"next_cursor":    nextCursor,
		},
	})
}

// summarizeHTML 把 HTML 摘要转成压缩空白的纯文本，并按字符数截断。
func summarizeHTML(raw string, limit int) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var b strings.Builder
	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	skipDepth := 0
	for {
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			break
		}
		token := tokenizer.Token()
		switch token.Type {
		case html.TextToken:
			if skipDepth == 0 {
				b.WriteString(token.Data)
				b.WriteByte(' ')
			}
		case html.StartTagToken:
			name := strings.ToLower(token.Data)
			if name == "script" || name == "style" {
				skipDepth++
			}
		case html.EndTagToken:
			name := strings.ToLower(token.Data)
			if (name == "script" || name == "style") && skipDepth > 0 {
				skipDepth--
			}
		}
	}
	text := strings.Join(strings.Fields(b.String()), " ")
	runes := []rune(text)
	if limit > 0 && len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}

// decorateArticles 为文章补上订阅源标题、分组信息与纯文本摘要
func (h *Handler) decorateArticles(articles []database.Article, includeDescription bool) []articleDTO {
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
		dto.Summary = summarizeHTML(a.Description, articleSummaryMaxRunes)
		if !includeDescription {
			dto.Description = ""
		}
		if f, ok := feedMap[a.FeedID]; ok {
			dto.FeedTitle = f.ResolveDisplayTitle()
			dto.FolderID = f.FolderID
			if f.FolderID != nil {
				dto.FolderName = folderNames[*f.FolderID]
			}
		} else {
			// 订阅源缺失时由前端按当前语言显示兜底标题
			dto.FeedTitle = ""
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
		fail(c, http.StatusBadRequest, "文章 ID 不合法", "api.errors.articleIdInvalid", nil)
		return
	}

	var article database.Article
	if err := h.DB.First(&article, id).Error; err != nil {
		fail(c, http.StatusNotFound, "Article not found", "api.errors.articleNotFound", nil)
		return
	}
	if !article.IsRead {
		err := h.DB.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&database.Article{}).Where("id = ? AND is_read = ?", article.ID, false).Update("is_read", true)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return nil
			}
			return tx.Model(&database.Feed{}).Where("id = ?", article.FeedID).
				UpdateColumn("unread_count", gorm.Expr("MAX(unread_count - 1, 0)")).Error
		})
		if err != nil {
			fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
			return
		}
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "Article marked as read"}, "api.article.markedRead", map[string]any{"count": 1}))
}

func (h *Handler) MarkUnread(c *gin.Context) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "文章 ID 不合法", "api.errors.articleIdInvalid", nil)
		return
	}

	var article database.Article
	if err := h.DB.First(&article, id).Error; err != nil {
		fail(c, http.StatusNotFound, "Article not found", "api.errors.articleNotFound", nil)
		return
	}
	if article.IsRead {
		err := h.DB.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&database.Article{}).Where("id = ? AND is_read = ?", article.ID, true).Update("is_read", false)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return nil
			}
			return tx.Model(&database.Feed{}).Where("id = ?", article.FeedID).
				UpdateColumn("unread_count", gorm.Expr("unread_count + 1")).Error
		})
		if err != nil {
			fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
			return
		}
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "Article marked as unread"}, "api.article.markedUnread", nil))
}

// setStarred 收藏 / 取消收藏
func (h *Handler) setStarred(c *gin.Context, starred bool) {
	id, ok := pathUint(c, "id")
	if !ok {
		fail(c, http.StatusBadRequest, "文章 ID 不合法", "api.errors.articleIdInvalid", nil)
		return
	}

	var article database.Article
	if err := h.DB.First(&article, id).Error; err != nil {
		fail(c, http.StatusNotFound, "Article not found", "api.errors.articleNotFound", nil)
		return
	}
	if err := h.DB.Model(&article).Update("is_starred", starred).Error; err != nil {
		fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
		return
	}

	message := "已取消收藏"
	key := "api.article.unstarred"
	if starred {
		message = "已收藏"
		key = "api.article.starred"
	}
	c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": message, "data": gin.H{"is_starred": starred}}, key, nil))
}

func (h *Handler) StarArticle(c *gin.Context)   { h.setStarred(c, true) }
func (h *Handler) UnstarArticle(c *gin.Context) { h.setStarred(c, false) }

// MarkAllRead 把当前筛选范围内的未读文章标记为已读，并同步各订阅源的未读数
func (h *Handler) MarkAllRead(c *gin.Context) {
	scope, scopeErr := h.articleScope(c)
	if scopeErr != nil {
		failErr(c, http.StatusBadRequest, scopeErr.Error(), "api.errors.invalidSearchQuery", scopeErr)
		return
	}

	var affected int64
	var affectedIDs []uint
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			FeedID uint
			Cnt    int64
		}
		if err := tx.Model(&database.Article{}).Scopes(scope).
			Select("feed_id, COUNT(*) as cnt").
			Where("is_read = ?", false).
			Group("feed_id").Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if err := tx.Model(&database.Article{}).Scopes(scope).
			Where("is_read = ?", false).Pluck("id", &affectedIDs).Error; err != nil {
			return err
		}

		if err := tx.Model(&database.Article{}).Scopes(scope).
			Where("is_read = ?", false).Update("is_read", true).Error; err != nil {
			return err
		}

		for _, row := range rows {
			affected += row.Cnt
			if err := tx.Model(&database.Feed{}).Where("id = ?", row.FeedID).
				UpdateColumn("unread_count", gorm.Expr("MAX(unread_count - ?, 0)", row.Cnt)).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "操作失败", "api.errors.operationFailed", nil)
		return
	}
	if affected == 0 {
		c.JSON(http.StatusOK, withMessage(gin.H{"code": 200, "message": "没有需要标记的文章", "data": gin.H{"affected": 0}}, "api.article.noneToMark", nil))
		return
	}

	token := service.CreateArticleUndo("is_read", false, affectedIDs)
	c.JSON(http.StatusOK, withMessage(gin.H{
		"code":    200,
		"message": "已标记为已读",
		"data": gin.H{
			"affected":        affected,
			"undo_token":      token,
			"undo_expires_in": service.UndoTTLSeconds(),
		},
	}, "api.article.markedRead", map[string]any{"count": affected}))
}
