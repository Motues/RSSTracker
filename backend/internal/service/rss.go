package service

import (
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/settings"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"
)

// defaultConcurrency 未显式配置时的并发数
const defaultConcurrency = 4

var (
	httpClientMu       sync.RWMutex
	httpClient         = buildHTTPClient(defaultConcurrency)
	httpClientCapacity = defaultConcurrency
)

// buildHTTPClient 按并发数构建带超时与连接复用的客户端。
// DialContext 与 CheckRedirect 均带 SSRF 防护策略。
func buildHTTPClient(concurrency int) *http.Client {
	if concurrency < 1 {
		concurrency = 1
	}
	maxIdle := concurrency * 2
	if maxIdle < 20 {
		maxIdle = 20
	}
	return &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: guardRedirects,
		Transport: &http.Transport{
			MaxIdleConns:        maxIdle,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     60 * time.Second,
			DialContext:         guardedDialContext,
			TLSHandshakeTimeout: 10 * time.Second,
		},
	}
}

// ConfigureConcurrency 按抓取并发数调整连接池容量，避免并发提高后连接反复建立
func ConfigureConcurrency(concurrency int) {
	concurrency = NormalizeConcurrency(concurrency)

	httpClientMu.Lock()
	if httpClientCapacity == concurrency {
		httpClientMu.Unlock()
		return
	}
	previous := httpClient
	httpClient = buildHTTPClient(concurrency)
	httpClientCapacity = concurrency
	httpClientMu.Unlock()

	if previous != nil {
		if transport, ok := previous.Transport.(*http.Transport); ok {
			transport.CloseIdleConnections()
		}
	}
}

func currentHTTPClient() *http.Client {
	httpClientMu.RLock()
	defer httpClientMu.RUnlock()
	return httpClient
}

// UserAgent 抓取订阅源时使用的 UA
const UserAgent = "Mozilla/5.0 (compatible; RSSTracker/1.0; +http://github.com/Motues; Chrome/140.0.0.0)"

// maxFeedBytes 单个订阅源响应的最大读取量，防止异常源撑爆内存
const maxFeedBytes = 8 << 20 // 8MB

// tombstoneChunkSize 查询墓碑时每次 IN 的 guid 数量
const tombstoneChunkSize = 500

// readLimited 读取响应体，超过上限时返回明确错误而不是静默截断。
func readLimited(body io.Reader, limit int64, what string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s超过 %d MB 上限", what, limit>>20)
	}
	return data, nil
}

// FetchOptions 一次抓取使用的运行时参数
type FetchOptions struct {
	// Concurrency 并发抓取的订阅源数量（会被夹到 [1, settings.MaxConcurrency]）
	Concurrency int
	// RetentionDays 保留天数：发布时间早于它的条目在抓取阶段直接跳过（<= 0 表示不过滤）
	RetentionDays int
}

// NormalizeConcurrency 把并发数夹到合法区间
func NormalizeConcurrency(concurrency int) int {
	if concurrency < 1 {
		return 1
	}
	if concurrency > settings.MaxConcurrency {
		return settings.MaxConcurrency
	}
	return concurrency
}

// FetchResult 单次抓取的结果
type FetchResult struct {
	FeedID      uint
	NewArticles int
	// Skipped 被跳过的条目数（超期或已删除）
	Skipped     int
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
	SkippedOld  int  `json:"skipped_old"`
	TimedOut    bool `json:"timed_out"`
}

// fetchAttempt 单次尝试的结果
type fetchAttempt struct {
	Added       int
	Skipped     int
	NotModified bool
	Retryable   bool
	Err         error
}

// fetchCandidate 订阅条目 + 计算出的 GUID
type fetchCandidate struct {
	item *gofeed.Item
	guid string
}

// FetchAndSync 抓取并同步单个订阅源（失败时按需重试，最终只记一次失败）
func FetchAndSync(db *gorm.DB, feed *database.Feed, opts FetchOptions) *FetchResult {
	return FetchAndSyncContext(context.Background(), db, feed, opts)
}

// FetchAndSyncContext 支持取消的抓取
func FetchAndSyncContext(ctx context.Context, db *gorm.DB, feed *database.Feed, opts FetchOptions) *FetchResult {
	start := time.Now()

	const maxAttempts = 3

	// 是否首次同步只看「有没有成功抓取过」。
	// 用文章数判断的话，文章被清理干净后会重新被当成首次同步，新文章会被误标为已读。
	isFirstSync := !feed.HasSynced

	// 超过保留期的条目在入库前就跳过，从源头避免「删掉的老文章又回来」
	skipBefore := time.Time{}
	if opts.RetentionDays > 0 {
		skipBefore = time.Now().AddDate(0, 0, -opts.RetentionDays)
	}

	var (
		added       int
		skipped     int
		notModified bool
		lastErr     error
	)

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		result := attemptFetch(ctx, db, feed, isFirstSync, skipBefore)
		added += result.Added
		skipped += result.Skipped
		notModified = result.NotModified
		lastErr = result.Err

		if lastErr == nil {
			break
		}
		if !result.Retryable || attempt == maxAttempts {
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
	result := &FetchResult{
		FeedID:      feed.ID,
		NewArticles: added,
		Skipped:     skipped,
		NotModified: notModified,
		Duration:    duration,
		Err:         lastErr,
	}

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

// attemptFetch 执行一次抓取与入库
func attemptFetch(ctx context.Context, db *gorm.DB, feed *database.Feed, isFirstSync bool, skipBefore time.Time) *fetchAttempt {
	out := &fetchAttempt{}

	req, err := http.NewRequestWithContext(ctx, "GET", feed.URL, nil)
	if err != nil {
		out.Err = fmt.Errorf("请求构造失败: %w", err)
		return out
	}

	// 条件请求：如果之前抓取过，添加 If-Modified-Since 头
	// 服务端返回 304 时表示内容未变更，无需下载完整 XML
	if !feed.LastFetch.IsZero() {
		req.Header.Set("If-Modified-Since", feed.LastFetch.UTC().Format(http.TimeFormat))
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8, text/html;q=0.7, */*;q=0.5")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := currentHTTPClient().Do(req)
	if err != nil {
		out.Err = err
		out.Retryable = true
		return out
	}
	defer resp.Body.Close()

	now := time.Now()

	// 304 Not Modified：内容未变更，跳过本次同步
	if resp.StatusCode == http.StatusNotModified {
		db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]interface{}{
			"last_fetch": now,
			"has_synced": true,
		})
		feed.LastFetch = now
		feed.HasSynced = true
		out.NotModified = true
		return out
	}

	if resp.StatusCode != http.StatusOK {
		// 5xx / 429 可能是暂时性的，允许重试
		out.Retryable = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		out.Err = fmt.Errorf("HTTP %d", resp.StatusCode)
		return out
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes))
	if err != nil {
		out.Err = err
		out.Retryable = true
		return out
	}

	parsedFeed, repaired, err := parseFeedXML(body)
	if err != nil {
		out.Err = fmt.Errorf("解析失败: %w", err)
		return out
	}
	if repaired {
		log.Printf("[Fetch] feed#%d 订阅源存在 XML 语法错误，已自动修复并解析成功", feed.ID)
	}

	// 更新 Feed 信息及最后抓取时间，并重置失败计数
	// 注意：必须用 map 传零值，struct 的 Updates 会跳过零值字段
	db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]interface{}{
		"title":       parsedFeed.Title,
		"description": parsedFeed.Description,
		"last_fetch":  now,
		"fail_count":  0,
		"is_failed":   false,
		"last_error":  "",
		"has_synced":  true,
	})
	// 同步内存中的结构体，供调用方使用最新值
	feed.Title = parsedFeed.Title
	feed.Description = parsedFeed.Description
	feed.LastFetch = now
	feed.FailCount = 0
	feed.IsFailed = false
	feed.LastError = ""
	feed.HasSynced = true

	// 预先算好 guid，再一次性查出被删除过的条目，避免逐条查库
	candidates := make([]fetchCandidate, 0, len(parsedFeed.Items))
	for _, item := range parsedFeed.Items {
		candidates = append(candidates, fetchCandidate{item: item, guid: articleGUID(item)})
	}
	removed, err := loadTombstones(db, feed.ID, candidates)
	if err != nil {
		log.Printf("[Fetch] feed#%d 读取删除记录失败: %v", feed.ID, err)
	}

	for _, candidate := range candidates {
		if removed[candidate.guid] {
			out.Skipped++
			continue
		}

		item := candidate.item
		pubDate := item.PublishedParsed
		if pubDate == nil {
			pubDate = &now
		}
		// 早于保留期的条目直接跳过，不再入库
		if !skipBefore.IsZero() && item.PublishedParsed != nil && pubDate.Before(skipBefore) {
			out.Skipped++
			continue
		}

		var article database.Article
		// 按 (feed_id, guid) 定位，不同订阅源的相同 GUID 互不影响
		db.Where("feed_id = ? AND guid = ?", feed.ID, candidate.guid).Limit(1).Find(&article)
		if article.ID != 0 {
			continue
		}

		newArticle := database.Article{
			FeedID:      feed.ID,
			GUID:        candidate.guid,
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

		out.Added++
		if !isFirstSync {
			db.Model(&database.Feed{}).Where("id = ?", feed.ID).Update("unread_count", gorm.Expr("unread_count + ?", 1))
			feed.UnreadCount++
		}
	}
	return out
}

// articleGUID 取条目 GUID，缺失时用标题+链接+时间生成稳定的 md5
func articleGUID(item *gofeed.Item) string {
	if item.GUID != "" {
		return item.GUID
	}
	identifier := item.Title + item.Link
	if item.Published != "" {
		identifier += item.Published
	}
	return fmt.Sprintf("%x", md5.Sum([]byte(identifier)))
}

// loadTombstones 查出本批条目里已被清理删除的 guid 集合
func loadTombstones(db *gorm.DB, feedID uint, candidates []fetchCandidate) (map[string]bool, error) {
	removed := make(map[string]bool)
	if len(candidates) == 0 {
		return removed, nil
	}

	guids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		guids = append(guids, candidate.guid)
	}

	for start := 0; start < len(guids); start += tombstoneChunkSize {
		end := min(start+tombstoneChunkSize, len(guids))
		var found []string
		if err := db.Model(&database.ArticleTombstone{}).
			Where("feed_id = ? AND guid IN ?", feedID, guids[start:end]).
			Pluck("guid", &found).Error; err != nil {
			return removed, err
		}
		for _, guid := range found {
			removed[guid] = true
		}
	}
	return removed, nil
}

// FetchAll 并发抓取多个订阅源，单个失败不影响其他源
func FetchAll(ctx context.Context, db *gorm.DB, feeds []database.Feed, opts FetchOptions) FetchSummary {
	summary := FetchSummary{Total: len(feeds)}
	if len(feeds) == 0 {
		return summary
	}

	concurrency := NormalizeConcurrency(opts.Concurrency)
	opts.Concurrency = concurrency
	ConfigureConcurrency(concurrency)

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

			res := FetchAndSyncContext(ctx, db, &feed, opts)
			mu.Lock()
			defer mu.Unlock()
			if res.Err != nil {
				summary.Failed++
			} else {
				summary.Succeeded++
				summary.NewArticles += res.NewArticles
				summary.SkippedOld += res.Skipped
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
