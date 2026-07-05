package handler

import (
	"encoding/xml"
	"fmt"
	"log"
	"net/http"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/utils"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// OPML 解析结构
type opmlOutline struct {
	XMLName xml.Name `xml:"outline"`
	Type    string   `xml:"type,attr"`
	Text    string   `xml:"text,attr"`
	Title   string   `xml:"title,attr"`
	XMLURL  string   `xml:"xmlUrl,attr"`
	Outlines []opmlOutline `xml:"outline"`
}

type opmlBody struct {
	Outlines []opmlOutline `xml:"outline"`
}

type opmlDoc struct {
	Version string  `xml:"version,attr"`
	Head    struct {
		Title string `xml:"title"`
	} `xml:"head"`
	Body opmlBody `xml:"body"`
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

type Handler struct {
	DB     *gorm.DB
	Config *config.Config
}

func (h *Handler) Login(c *gin.Context) {
	var json struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	// 1. 检查 JSON 绑定
	if err := c.ShouldBindJSON(&json); err != nil {
		log.Printf("[Login Error] JSON binding failed: %v", err) // 记录详细报错
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "Invalid request format"})
		return
	}

	log.Printf("[Login Attempt] User: %s, Expected User: %s", json.Username, h.Config.AppUsername)

	// 2. 检查凭据
	if json.Username != h.Config.AppUsername || json.Password != h.Config.AppPassword {
		log.Printf("[Login Error] Credentials mismatch for user: %s", json.Username)
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "Invalid username or password"})
		return
	}

	token, err := utils.GenerateToken(json.Username, h.Config.JWTSecret)
	if err != nil {
		log.Printf("[Login Error] Token generation failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "Internal error"})
		return
	}

	log.Printf("[Login Success] User: %s", json.Username)
	c.JSON(http.StatusOK, gin.H{"code": 200, "message": "Login successfully", "token": token})
}

func (h *Handler) GetFeeds(c *gin.Context) {
	var feeds []database.Feed
	h.DB.Find(&feeds)
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": feeds})
}

func (h *Handler) AddFeed(c *gin.Context) {
	var json struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "Invalid URL"})
		return
	}
	feed := database.Feed{URL: json.URL}
	if err := h.DB.Create(&feed).Error; err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "Feed already exists"})
		return
	}
	go service.FetchAndSync(h.DB, &feed) // 异步首次抓取
	c.JSON(200, gin.H{"code": 200, "message": "Feed added successfully"})
}

func (h *Handler) GetArticles(c *gin.Context) {
	feedID := c.Query("feed_id")
	readStatus := c.DefaultQuery("read_status", "unread")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "10"))

	query := h.DB.Model(&database.Article{})
	if feedID != "" {
		query = query.Where("feed_id = ?", feedID)
	}
	if readStatus == "unread" {
		query = query.Where("is_read = ?", false)
	}

	var total int64
	query.Count(&total)

	var articles []database.Article
	query.Offset((page - 1) * size).Limit(size).Order("pub_date desc").Find(&articles)

	c.JSON(200, gin.H{
		"code": 200,
		"data": gin.H{
			"total_articles": total,
			"articles":       articles,
			"current_page":   page,
			"total_pages":    int(total/int64(size)) + 1,
		},
	})
}

func (h *Handler) MarkAllRead(c *gin.Context) {
	feedID := c.Query("feed_id")

	// Build query for unread articles
	articleQuery := h.DB.Model(&database.Article{}).Where("is_read = ?", false)
	feedUpdate := h.DB.Model(&database.Feed{})

	if feedID != "" {
		articleQuery = articleQuery.Where("feed_id = ?", feedID)
		feedUpdate = feedUpdate.Where("id = ?", feedID)
	}

	// Update feeds' unread_count to 0
	feedUpdate.Update("unread_count", 0)

	// Mark all matching articles as read
	articleQuery.Update("is_read", true)

	c.JSON(200, gin.H{"code": 200, "message": "All articles marked as read"})
}

func (h *Handler) MarkRead(c *gin.Context) {
	id := c.Param("id")
	var article database.Article
	if err := h.DB.First(&article, id).Error; err == nil && !article.IsRead {
		h.DB.Model(&article).Update("is_read", true)
		h.DB.Model(&database.Feed{}).Where("id = ?", article.FeedID).Update("unread_count", gorm.Expr("unread_count - ?", 1))
	}
	c.JSON(200, gin.H{"code": 200, "message": "Article marked as read"})
}

func (h *Handler) MarkUnread(c *gin.Context) {
	id := c.Param("id")
	var article database.Article
	if err := h.DB.First(&article, id).Error; err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "Article not found"})
		return
	}
	
	if !article.IsRead {
		// 如果文章已经是未读状态，无需更新
		c.JSON(200, gin.H{"code": 200, "message": "Article is already unread"})
		return
	}
	
	// 标记文章为未读
	h.DB.Model(&article).Update("is_read", false)
	// 更新订阅的未读数
	h.DB.Model(&database.Feed{}).Where("id = ?", article.FeedID).Update("unread_count", gorm.Expr("unread_count + ?", 1))
	c.JSON(200, gin.H{"code": 200, "message": "Article marked as unread"})
}

func (h *Handler) DeleteFeed(c *gin.Context) {
	id := c.Param("id")
	if err := h.DB.Delete(&database.Feed{}, id).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "Failed to delete feed"})
		return
	}
	if err := h.DB.Delete(&database.Article{}, "feed_id = ?", id).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "Failed to delete articles"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "message": "Feed deleted successfully"})
}

func (h *Handler) UpdateFeed(c *gin.Context) {
	id := c.Param("id")
	var json struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&json); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "Invalid URL"})
		return
	}

	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "Feed not found"})
		return
	}

	// 检查新 URL 是否与其他 feed 冲突
	var count int64
	h.DB.Model(&database.Feed{}).Where("url = ? AND id != ?", json.URL, id).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "URL already exists"})
		return
	}

	// 更新 URL 并重置失败状态，下次抓取时会用新 URL
	// 注意：必须用 map 传零值，struct 的 Updates 会跳过零值字段
	h.DB.Model(&feed).Updates(map[string]interface{}{
		"url":        json.URL,
		"fail_count": 0,
		"is_failed":  false,
	})

	c.JSON(200, gin.H{"code": 200, "message": "Feed updated successfully"})
}

// GetFeedSuggest 获取订阅源的自动扫描替代链接
func (h *Handler) GetFeedSuggest(c *gin.Context) {
	id := c.Param("id")
	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "Feed not found"})
		return
	}
	c.JSON(200, gin.H{"code": 200, "data": gin.H{
		"suggested_url": feed.SuggestedURL,
	}})
}

// ApplyFeedSuggest 一键替换为自动扫描到的替代链接
func (h *Handler) ApplyFeedSuggest(c *gin.Context) {
	id := c.Param("id")
	var feed database.Feed
	if err := h.DB.First(&feed, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "Feed not found"})
		return
	}
	if feed.SuggestedURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "暂未找到替代链接"})
		return
	}

	// 检查新 URL 是否与其他 feed 冲突
	var count int64
	h.DB.Model(&database.Feed{}).Where("url = ? AND id != ?", feed.SuggestedURL, id).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "该链接已被其他订阅使用"})
		return
	}

	// 替换 URL 并重置状态
	h.DB.Model(&feed).Updates(map[string]interface{}{
		"url":           feed.SuggestedURL,
		"suggested_url": "",
		"fail_count":    0,
		"is_failed":     false,
	})

	c.JSON(200, gin.H{"code": 200, "message": "已替换为新的订阅链接"})
}

func (h *Handler) ExportFeeds(c *gin.Context) {
	var feeds []database.Feed
	h.DB.Find(&feeds)

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=rss-subscriptions.opml")

	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <head>
    <title>RSS Subscriptions</title>
  </head>
  <body>`)
	for _, feed := range feeds {
		title := xmlEscape(feed.Title)
		url := xmlEscape(feed.URL)
		buf.WriteString(fmt.Sprintf(`
    <outline text="%s" title="%s" type="rss" xmlUrl="%s"/>`, title, title, url))
	}
	buf.WriteString(`
  </body>
</opml>`)

	c.String(http.StatusOK, buf.String())
}

// collectOpmlURLs 递归收集 OPML outline 中的 RSS 订阅链接
func collectOpmlURLs(outlines []opmlOutline) []string {
	var urls []string
	for _, o := range outlines {
		if o.Type == "rss" && o.XMLURL != "" {
			urls = append(urls, o.XMLURL)
		}
		urls = append(urls, collectOpmlURLs(o.Outlines)...)
	}
	return urls
}

func (h *Handler) ImportFeeds(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请上传 OPML 文件"})
		return
	}

	f, err := file.Open()
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "无法读取文件"})
		return
	}
	defer f.Close()

	var doc opmlDoc
	if err := xml.NewDecoder(f).Decode(&doc); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "OPML 格式解析失败"})
		return
	}

	urls := collectOpmlURLs(doc.Body.Outlines)
	if len(urls) == 0 {
		c.JSON(400, gin.H{"code": 400, "message": "未找到 RSS 订阅链接"})
		return
	}

	var imported, skipped int
	for _, url := range urls {
		feed := database.Feed{URL: url}
		if err := h.DB.Create(&feed).Error; err != nil {
			skipped++
			continue
		}
		go service.FetchAndSync(h.DB, &feed)
		imported++
	}

	c.JSON(200, gin.H{
		"code":    200,
		"message": fmt.Sprintf("导入完成: 成功 %d 个, 跳过 %d 个（已存在）", imported, skipped),
		"data": gin.H{
			"imported": imported,
			"skipped":  skipped,
		},
	})
}

func (h *Handler) ManualFetch(c *gin.Context) {
	var feeds []database.Feed
	if err := h.DB.Find(&feeds).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "Failed to fetch feeds"})
		return
	}

	for _, f := range feeds {
		// 开启协程异步抓取
		go service.FetchAndSync(h.DB, &f)
	}

	c.JSON(http.StatusOK, gin.H{"code": 200, "message": "Fetch completed"})
}
