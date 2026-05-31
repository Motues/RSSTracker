package service

import (
	"crypto/md5"
	"fmt"
	"io"
	"net/http"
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

	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; RSSTracker/1.0)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml")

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
	db.Model(feed).UpdateColumn("fail_count", gorm.Expr("fail_count + 1"))
	// 从数据库重新读取最新的 fail_count（UpdateColumn 不更新内存中的 struct）
	var failCount int
	db.Model(feed).Select("fail_count").Scan(&failCount)
	if failCount >= 5 {
		db.Model(feed).UpdateColumn("is_failed", true)
	}
}

// resetFailure 重置订阅源的失败计数
func resetFailure(db *gorm.DB, feed *database.Feed) {
	db.Model(feed).Updates(map[string]interface{}{
		"fail_count": 0,
		"is_failed":  false,
	})
}
