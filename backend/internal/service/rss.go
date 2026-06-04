package service

import (
	"crypto/md5"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"rss-tracker-backend/internal/database"
	"time"

	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"
)

// 共享 HTTP 客户端，带超时和连接复用
var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:    20,
		IdleConnTimeout: 60 * time.Second,
	},
}

func FetchAndSync(db *gorm.DB, feed *database.Feed) error {
	req, err := http.NewRequest("GET", feed.URL, nil)
	if err != nil {
		recordFailure(db, feed)
		return err
	}

	// 条件请求：如果之前抓取过，添加 If-Modified-Since 头
	// 服务端返回 304 时表示内容未变更，无需下载完整 XML
	if !feed.LastFetch.IsZero() {
		req.Header.Set("If-Modified-Since", feed.LastFetch.UTC().Format(http.TimeFormat))
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; RSSTracker/1.0; +http://github.com/Motues; Chrome/140.0.0.0)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8, text/html;q=0.7, */*;q=0.5")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := httpClient.Do(req)
	if err != nil {
		recordFailure(db, feed)
		return err
	}
	defer resp.Body.Close()

	// 304 Not Modified：内容未变更，跳过本次同步
	if resp.StatusCode == http.StatusNotModified {
		// 304 不算失败，重置失败计数
		resetFailure(db, feed)
		return nil
	}

	// 非 200 响应视为错误
	if resp.StatusCode != http.StatusOK {
		recordFailure(db, feed)
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		recordFailure(db, feed)
		return err
	}

	fp := gofeed.NewParser()
	parsedFeed, err := fp.ParseString(string(body))
	if err != nil {
		recordFailure(db, feed)
		return err
	}

	now := time.Now()

	// 更新 Feed 信息及最后抓取时间，并重置失败计数
	// 注意：必须用 map 传零值，struct 的 Updates 会跳过零值字段
	db.Model(feed).Updates(map[string]interface{}{
		"Title":       parsedFeed.Title,
		"Description": parsedFeed.Description,
		"LastFetch":   now,
		"fail_count":  0,
		"is_failed":   false,
	})

	// 判断是否是首次同步
	var existingArticleCount int64
	db.Model(&database.Article{}).Where("feed_id = ?", feed.ID).Count(&existingArticleCount)
	isFirstSync := existingArticleCount == 0

	for _, item := range parsedFeed.Items {
		guid := item.GUID
		if guid == "" {
			identifier := item.Title + item.Link
			if item.Published != "" {
				identifier += item.Published
			}
			guid = fmt.Sprintf("%x", md5.Sum([]byte(identifier)))
		}

		var article database.Article
		db.Where("guid = ?", guid).Limit(1).Find(&article)
		if article.ID == 0 {
			pubDate := item.PublishedParsed
			if pubDate == nil {
				pubDate = &now
			}

			isRead := isFirstSync

			newArticle := database.Article{
				FeedID:      feed.ID,
				GUID:        guid,
				Title:       item.Title,
				Link:        item.Link,
				Description: item.Description,
				PubDate:     *pubDate,
				IsRead:      isRead,
			}
			db.Create(&newArticle)

			if !isFirstSync {
				db.Model(feed).Update("unread_count", gorm.Expr("unread_count + ?", 1))
			}
		}
	}
	return nil
}

// recordFailure 增加订阅源的连续失败计数，达到阈值时标记为失效
func recordFailure(db *gorm.DB, feed *database.Feed) {
	var currentFailCount int
	err := db.Model(&database.Feed{}).Where("id = ?", feed.ID).
		UpdateColumn("fail_count", gorm.Expr("fail_count + 1")).
		Select("fail_count").Scan(&currentFailCount).Error

	if err != nil {
		log.Printf("[Error] 累加失败计数异常: %v", err)
		return
	}

	if currentFailCount >= 5 {
		db.Model(&database.Feed{}).Where("id = ?", feed.ID).UpdateColumn("is_failed", true)

		var hasSuggestion bool
		db.Model(&database.Feed{}).Where("id = ?", feed.ID).Select("COALESCE(suggested_url, '') != ''").Scan(&hasSuggestion)
		if !hasSuggestion {
			// 局部变量解绑，确保 goroutine 安全
			fid := feed.ID
			furl := feed.URL
			go ScanFeedAlternatives(db, fid, furl)
		}
	}
}

// 扫描专用的 HTTP 客户端，短超时避免阻塞过久
var scanClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:    5,
		IdleConnTimeout: 15 * time.Second,
	},
}

// ScanFeedAlternatives 在 feed 失效时自动探测常见 RSS 路径，找到替代链接后存入数据库
func ScanFeedAlternatives(db *gorm.DB, feedID uint, originalURL string) {
	log.Printf("[Scan] 开始为 feed#%d 扫描替代链接: %s", feedID, originalURL)

	parsed, err := url.Parse(originalURL)
	if err != nil {
		log.Printf("[Scan] URL 解析失败: %v", err)
		return
	}

	scheme := parsed.Scheme
	host := parsed.Host
	if scheme == "" {
		scheme = "https"
	}

	baseURL := scheme + "://" + host

	// 常见 RSS 路径（按常见度排序）
	commonPaths := []string{
		"/feed.xml",
		"/feed",
		"/rss.xml",
		"/rss",
		"/atom.xml",
		"/index.xml",
		"/feeds/posts/default",
		"/?feed=rss2",
	}

	// 如果原始 URL 有目录层级，也在同一目录下尝试常见文件名
	dir := path.Dir(parsed.Path)
	if dir != "" && dir != "." && dir != "/" {
		dirPaths := []string{
			dir + "/feed.xml",
			dir + "/feed",
			dir + "/rss.xml",
			dir + "/rss",
			dir + "/atom.xml",
			dir + "/index.xml",
		}
		// 去重后合并
		seen := make(map[string]bool)
		var deduped []string
		for _, p := range append(dirPaths, commonPaths...) {
			if !seen[p] {
				seen[p] = true
				deduped = append(deduped, p)
			}
		}
		commonPaths = deduped
	}

	fp := gofeed.NewParser()
	seenURL := make(map[string]bool)
	seenURL[originalURL] = true

	for _, p := range commonPaths {
		testURL := baseURL + p
		if seenURL[testURL] {
			continue
		}
		seenURL[testURL] = true

		log.Printf("[Scan] 尝试: %s", testURL)

		req, err := http.NewRequest("GET", testURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; RSSTracker/1.0; +http://github.com/Motues)")
		req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml, */*")
		resp, err := scanClient.Do(req)
		if err != nil {
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			continue
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			continue
		}

		// 尝试验证是否为有效 RSS/Atom
		_, err = fp.ParseString(string(body))
		if err != nil {
			continue
		}

		// 找到了！写入数据库
		log.Printf("[Scan] feed#%d 找到替代链接: %s", feedID, testURL)
		db.Model(&database.Feed{}).Where("id = ?", feedID).Update("suggested_url", testURL)
		return
	}

	log.Printf("[Scan] feed#%d 未找到替代链接", feedID)
}

// resetFailure 重置订阅源的失败计数
func resetFailure(db *gorm.DB, feed *database.Feed) {
	db.Model(feed).Updates(map[string]interface{}{
		"fail_count": 0,
		"is_failed":  false,
	})
}
