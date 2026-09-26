package service

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"rss-tracker-backend/internal/database"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"
)

// 共享 HTTP 客户端，带超时和连接复用
var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        20,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     60 * time.Second,
	},
}

// UserAgent 抓取订阅源时使用的 UA
const UserAgent = "Mozilla/5.0 (compatible; RSSTracker/1.0; +http://github.com/Motues; Chrome/140.0.0.0)"

// maxFeedBytes 单个订阅源响应的最大读取量，防止异常源撑爆内存
const maxFeedBytes = 8 << 20 // 8MB

// FetchResult 单次抓取的结果
type FetchResult struct {
	FeedID      uint
	NewArticles int
	NotModified bool
	Duration    time.Duration
	Err         error
}

// FetchSummary 批量抓取的汇总
type FetchSummary struct {
	Total       int  `json:"total"`
	Succeeded   int  `json:"succeeded"`
	Failed      int  `json:"failed"`
	NewArticles int  `json:"new_articles"`
	TimedOut    bool `json:"timed_out"`
}

// FetchAndSync 抓取并同步单个订阅源（失败时按需重试，最终只记一次失败）
func FetchAndSync(db *gorm.DB, feed *database.Feed) *FetchResult {
	return FetchAndSyncContext(context.Background(), db, feed)
}

// FetchAndSyncContext 支持取消的抓取
func FetchAndSyncContext(ctx context.Context, db *gorm.DB, feed *database.Feed) *FetchResult {
	start := time.Now()

	const maxAttempts = 3
	var (
		newArticles int
		notModified bool
		lastErr     error
		retryable   bool
	)

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		newArticles, notModified, retryable, lastErr = attemptFetch(ctx, db, feed)
		if lastErr == nil {
			break
		}
		if !retryable || attempt == maxAttempts {
			break
		}
		if ctx.Err() != nil {
			break
		}
		// 指数退避 + 抖动：1s、3s 附近
		backoff := time.Duration(1<<uint(attempt-1)) * time.Second
		backoff += time.Duration(rand.Intn(400)) * time.Millisecond
		log.Printf("[Fetch] feed#%d 第 %d 次尝试失败(%v)，%s 后重试", feed.ID, attempt, lastErr, backoff)
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
	}

	duration := time.Since(start)
	result := &FetchResult{FeedID: feed.ID, NewArticles: newArticles, NotModified: notModified, Duration: duration, Err: lastErr}

	if lastErr != nil {
		recordFailure(db, feed, lastErr)
		return result
	}

	// 成功：重置失败状态，记录耗时
	resetFailure(db, feed)
	db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]interface{}{
		"last_duration_ms": duration.Milliseconds(),
	})
	feed.FailCount = 0
	feed.IsFailed = false
	feed.LastError = ""
	feed.LastDurationMs = duration.Milliseconds()
	return result
}

// attemptFetch 执行一次抓取与入库。返回值：新增文章数、是否 304、是否可重试、错误
func attemptFetch(ctx context.Context, db *gorm.DB, feed *database.Feed) (int, bool, bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", feed.URL, nil)
	if err != nil {
		return 0, false, false, fmt.Errorf("请求构造失败: %w", err)
	}

	// 条件请求：如果之前抓取过，添加 If-Modified-Since 头
	// 服务端返回 304 时表示内容未变更，无需下载完整 XML
	if !feed.LastFetch.IsZero() {
		req.Header.Set("If-Modified-Since", feed.LastFetch.UTC().Format(http.TimeFormat))
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8, text/html;q=0.7, */*;q=0.5")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, false, true, err
	}
	defer resp.Body.Close()

	// 304 Not Modified：内容未变更，跳过本次同步
	if resp.StatusCode == http.StatusNotModified {
		now := time.Now()
		db.Model(&database.Feed{}).Where("id = ?", feed.ID).Update("last_fetch", now)
		feed.LastFetch = now
		return 0, true, false, nil
	}

	if resp.StatusCode != http.StatusOK {
		// 5xx / 429 可能是暂时性的，允许重试
		retryable := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		return 0, false, retryable, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes))
	if err != nil {
		return 0, false, true, err
	}

	fp := gofeed.NewParser()
	parsedFeed, err := fp.ParseString(string(body))
	if err != nil {
		return 0, false, false, fmt.Errorf("解析失败: %w", err)
	}

	now := time.Now()

	// 更新 Feed 信息及最后抓取时间，并重置失败计数
	// 注意：必须用 map 传零值，struct 的 Updates 会跳过零值字段
	db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]interface{}{
		"title":       parsedFeed.Title,
		"description": parsedFeed.Description,
		"last_fetch":  now,
		"fail_count":  0,
		"is_failed":   false,
		"last_error":  "",
	})
	// 同步内存中的结构体，供调用方使用最新值
	feed.Title = parsedFeed.Title
	feed.Description = parsedFeed.Description
	feed.LastFetch = now
	feed.FailCount = 0
	feed.IsFailed = false
	feed.LastError = ""

	// 判断是否是首次同步
	var existingArticleCount int64
	db.Model(&database.Article{}).Where("feed_id = ?", feed.ID).Count(&existingArticleCount)
	isFirstSync := existingArticleCount == 0

	added := 0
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
		// 按 (feed_id, guid) 定位，不同订阅源的相同 GUID 互不影响
		db.Where("feed_id = ? AND guid = ?", feed.ID, guid).Limit(1).Find(&article)
		if article.ID != 0 {
			continue
		}

		pubDate := item.PublishedParsed
		if pubDate == nil {
			pubDate = &now
		}

		newArticle := database.Article{
			FeedID:      feed.ID,
			GUID:        guid,
			Title:       item.Title,
			Link:        item.Link,
			Description: item.Description,
			PubDate:     *pubDate,
			IsRead:      isFirstSync,
		}
		if err := db.Create(&newArticle).Error; err != nil {
			log.Printf("[Fetch] feed#%d 写入文章失败: %v", feed.ID, err)
			continue
		}

		added++
		if !isFirstSync {
			db.Model(&database.Feed{}).Where("id = ?", feed.ID).Update("unread_count", gorm.Expr("unread_count + ?", 1))
			feed.UnreadCount++
		}
	}
	return added, false, false, nil
}

// FetchAll 并发抓取多个订阅源，单个失败不影响其他源
func FetchAll(ctx context.Context, db *gorm.DB, feeds []database.Feed, concurrency int) FetchSummary {
	summary := FetchSummary{Total: len(feeds)}
	if len(feeds) == 0 {
		return summary
	}
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 10 {
		concurrency = 10
	}

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	sem := make(chan struct{}, concurrency)

	for i := range feeds {
		feed := feeds[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			res := FetchAndSyncContext(ctx, db, &feed)
			mu.Lock()
			defer mu.Unlock()
			if res.Err != nil {
				summary.Failed++
			} else {
				summary.Succeeded++
				summary.NewArticles += res.NewArticles
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		summary.TimedOut = true
		// 给已启动的抓取一点收尾时间，避免数据写一半
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}

	return summary
}

// recordFailure 增加订阅源的连续失败计数并记录错误原因，达到阈值时标记为失效
func recordFailure(db *gorm.DB, feed *database.Feed, cause error) {
	reason := ""
	if cause != nil {
		reason = cause.Error()
		if len(reason) > 500 {
			reason = reason[:500]
		}
	}

	err := db.Model(&database.Feed{}).Where("id = ?", feed.ID).
		UpdateColumns(map[string]interface{}{
			"fail_count": gorm.Expr("fail_count + 1"),
			"last_error": reason,
		}).Error
	if err != nil {
		log.Printf("[Error] 累加失败计数异常: %v", err)
		return
	}

	var current database.Feed
	if err := db.Select("fail_count").First(&current, feed.ID).Error; err != nil {
		log.Printf("[Error] 读取失败计数异常: %v", err)
		return
	}
	feed.FailCount = current.FailCount
	feed.LastError = reason

	if current.FailCount >= 5 {
		db.Model(&database.Feed{}).Where("id = ?", feed.ID).UpdateColumn("is_failed", true)
		feed.IsFailed = true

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

// resetFailure 重置订阅源的失败计数与错误信息
func resetFailure(db *gorm.DB, feed *database.Feed) {
	db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]interface{}{
		"fail_count": 0,
		"is_failed":  false,
		"last_error": "",
	})
	feed.FailCount = 0
	feed.IsFailed = false
	feed.LastError = ""
}

// ErrNoFeedFound 未找到可用订阅链接
var ErrNoFeedFound = errors.New("未找到有效的 RSS 订阅链接")
