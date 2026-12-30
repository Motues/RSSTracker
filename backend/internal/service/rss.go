package service

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/settings"
	"rss-tracker-backend/utils"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

// guidQueryChunkSize 批量查询已有 guid 时每次 IN 的数量
const guidQueryChunkSize = 500

// insertBatchSize 批量写入文章的分批大小
const insertBatchSize = 200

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
	// IgnoreBackoff 忽略失败退避（手动刷新时仍允许用户主动重试）
	IgnoreBackoff bool
	// RespectSchedule 是否按订阅独立抓取间隔/全局间隔只抓取到期订阅（定时任务使用）
	RespectSchedule bool
	// DefaultInterval 全局抓取间隔，供 RespectSchedule 计算未设置独立间隔的订阅
	DefaultInterval string
	// IncludePaused 是否抓取已暂停的订阅（显式单源刷新/重试时使用）
	IncludePaused bool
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
	Skipped int
	// Ignored 命中忽略规则的文章数
	Ignored     int
	NotModified bool
	Duration    time.Duration
	Err         error
	// StatusCode / FinalURL / Redirects 最近一次尝试的 HTTP 诊断信息
	StatusCode int
	FinalURL   string
	Redirects  []string
}

// FetchSummary 批量抓取的汇总
type FetchSummary struct {
	Total           int  `json:"total"`
	Succeeded       int  `json:"succeeded"`
	Failed          int  `json:"failed"`
	NewArticles     int  `json:"new_articles"`
	SkippedOld      int  `json:"skipped_old"`
	IgnoredArticles int  `json:"ignored_articles"`
	SkippedBackoff  int  `json:"skipped_backoff"`
	SkippedPaused   int  `json:"skipped_paused"`
	SkippedNotDue   int  `json:"skipped_not_due"`
	TimedOut        bool `json:"timed_out"`
	AlreadyRunning  bool `json:"already_running,omitempty"`
}

// fetchAttempt 单次尝试的结果
type fetchAttempt struct {
	Added       int
	Skipped     int
	Ignored     int
	NotModified bool
	Retryable   bool
	RetryAfter  time.Duration
	Err         error
	StatusCode  int
	FinalURL    string
	Redirects   []string
}

// fetchCandidate 订阅条目 + 计算出的 GUID
type fetchCandidate struct {
	item *gofeed.Item
	guid string
}

// ---------- 正在刷新状态（内存态，供诊断面板展示） ----------

var fetchingFeeds sync.Map // feedID uint -> struct{}

func markFetching(feedID uint, on bool) {
	if on {
		fetchingFeeds.Store(feedID, struct{}{})
	} else {
		fetchingFeeds.Delete(feedID)
	}
}

// IsFetching 返回某个订阅当前是否正在抓取。
func IsFetching(feedID uint) bool {
	_, ok := fetchingFeeds.Load(feedID)
	return ok
}

// FetchingFeedIDs 返回当前正在抓取的订阅 ID 集合。
func FetchingFeedIDs() map[uint]bool {
	out := map[uint]bool{}
	fetchingFeeds.Range(func(key, _ any) bool {
		if id, ok := key.(uint); ok {
			out[id] = true
		}
		return true
	})
	return out
}

// ---------- 单源 singleflight ----------

type feedFlight struct {
	done   chan struct{}
	result *FetchResult
}

var feedFlights sync.Map // feedID uint -> *feedFlight

// FetchAndSync 抓取并同步单个订阅源（失败时按需重试，最终只记一次失败）
func FetchAndSync(db *gorm.DB, feed *database.Feed, opts FetchOptions) *FetchResult {
	return FetchAndSyncContext(context.Background(), db, feed, opts)
}

// FetchAndSyncContext 支持取消的抓取；同一订阅的并发请求会合并，等待正在进行的抓取结果。
func FetchAndSyncContext(ctx context.Context, db *gorm.DB, feed *database.Feed, opts FetchOptions) *FetchResult {
	flight := &feedFlight{done: make(chan struct{})}
	actual, loaded := feedFlights.LoadOrStore(feed.ID, flight)
	if loaded {
		existing := actual.(*feedFlight)
		select {
		case <-existing.done:
			return cloneFetchResult(existing.result, feed.ID)
		case <-ctx.Done():
			return &FetchResult{FeedID: feed.ID, Err: ctx.Err()}
		}
	}

	var result *FetchResult
	defer func() {
		flight.result = result
		feedFlights.Delete(feed.ID)
		close(flight.done)
	}()
	result = fetchAndSyncLeader(ctx, db, feed, opts)
	return result
}

func cloneFetchResult(r *FetchResult, feedID uint) *FetchResult {
	if r == nil {
		return &FetchResult{FeedID: feedID, Err: errors.New("抓取未返回结果")}
	}
	cp := *r
	cp.FeedID = feedID
	return &cp
}

func fetchAndSyncLeader(ctx context.Context, db *gorm.DB, feed *database.Feed, opts FetchOptions) *FetchResult {
	start := time.Now()

	const maxAttempts = 3

	// 记录最近一次尝试时间，并标记内存态「刷新中」
	attemptAt := time.Now().UTC()
	feed.LastFetchAttempt = attemptAt
	if err := db.Model(&database.Feed{}).Where("id = ?", feed.ID).
		UpdateColumn("last_fetch_attempt", attemptAt).Error; err != nil {
		utils.Warnf("[Fetch] feed#%d 记录抓取尝试时间失败: %v", feed.ID, err)
	}
	markFetching(feed.ID, true)
	defer markFetching(feed.ID, false)

	// 是否首次同步只看「有没有成功抓取过」。
	// 用文章数判断的话，文章被清理干净后会重新被当成首次同步，新文章会被误标为已读。
	isFirstSync := !feed.HasSynced

	// 超过保留期的条目在入库前就跳过，从源头避免「删掉的老文章又回来」
	retentionDays := opts.RetentionDays
	if feed.RetentionDays != nil {
		retentionDays = *feed.RetentionDays
	}
	skipBefore := time.Time{}
	if retentionDays > 0 {
		skipBefore = time.Now().UTC().AddDate(0, 0, -retentionDays)
	}

	// 规则引擎：每轮抓取读取启用规则，对新文章自动执行动作
	rules, err := loadEnabledRules(db)
	if err != nil {
		utils.Warnf("[Fetch] feed#%d 读取规则失败: %v", feed.ID, err)
		rules = nil
	}

	var (
		added         int
		skipped       int
		ignored       int
		notModified   bool
		lastErr       error
		retryAfter    time.Duration
		lastStatus    int
		lastFinalURL  = feed.URL
		lastRedirects []string
	)

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		result := attemptFetch(ctx, db, feed, isFirstSync, skipBefore, rules)
		added += result.Added
		skipped += result.Skipped
		ignored += result.Ignored
		notModified = result.NotModified
		lastErr = result.Err
		retryAfter = result.RetryAfter
		lastStatus = result.StatusCode
		if result.FinalURL != "" {
			lastFinalURL = result.FinalURL
		}
		lastRedirects = result.Redirects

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
		utils.Infof("[Fetch] feed#%d 第 %d 次尝试失败(%v)，%s 后重试", feed.ID, attempt, lastErr, backoff)
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		if ctx.Err() != nil {
			break
		}
	}

	duration := time.Since(start)
	result := &FetchResult{
		FeedID:      feed.ID,
		NewArticles: added,
		Skipped:     skipped,
		Ignored:     ignored,
		NotModified: notModified,
		Duration:    duration,
		Err:         lastErr,
		StatusCode:  lastStatus,
		FinalURL:    lastFinalURL,
		Redirects:   lastRedirects,
	}

	errText := ""
	if lastErr != nil {
		errText = lastErr.Error()
	}
	RecordFetchHistory(db, feed.ID, attemptAt, lastStatus, lastFinalURL, lastRedirects,
		duration.Milliseconds(), notModified, lastErr == nil, errText)

	if lastErr != nil {
		// 调用方主动取消/超时不算订阅本身失败，避免失败计数被误加
		if ctx.Err() == nil {
			recordFailure(db, feed, lastErr, retryAfter)
		}
		return result
	}

	// 成功：重置失败状态，记录耗时
	resetFailure(db, feed)
	if err := db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]interface{}{
		"last_duration_ms": duration.Milliseconds(),
	}).Error; err != nil {
		utils.Warnf("[Fetch] feed#%d 保存抓取耗时失败: %v", feed.ID, err)
	}
	feed.LastDurationMs = duration.Milliseconds()
	return result
}

// attemptFetch 执行一次抓取与入库
func attemptFetch(ctx context.Context, db *gorm.DB, feed *database.Feed, isFirstSync bool, skipBefore time.Time, rules []database.Rule) *fetchAttempt {
	out := &fetchAttempt{FinalURL: feed.URL}

	reqCtx, tracker := withRedirectTracker(ctx)
	req, err := http.NewRequestWithContext(reqCtx, "GET", feed.URL, nil)
	if err != nil {
		out.Err = fmt.Errorf("请求构造失败: %w", err)
		return out
	}

	// 条件请求：优先使用服务端上次返回的 ETag / Last-Modified
	if feed.ETag != "" {
		req.Header.Set("If-None-Match", feed.ETag)
	}
	if feed.LastModified != "" {
		req.Header.Set("If-Modified-Since", feed.LastModified)
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/feed+json, application/xml;q=0.9, text/xml;q=0.8, text/html;q=0.7, */*;q=0.5")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := currentHTTPClient().Do(req)
	out.Redirects = tracker.list()
	if err != nil {
		out.Err = err
		out.Retryable = ctx.Err() == nil
		if errors.Is(err, ErrPrivateNetworkBlocked) {
			out.Retryable = false
		}
		if len(out.Redirects) > 0 {
			out.FinalURL = out.Redirects[len(out.Redirects)-1]
		}
		return out
	}
	defer resp.Body.Close()

	now := time.Now().UTC()
	finalURL := feed.URL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	out.StatusCode = resp.StatusCode
	out.FinalURL = finalURL

	// 304 Not Modified：内容未变更，仅更新检查时间与验证信息
	if resp.StatusCode == http.StatusNotModified {
		updates := map[string]interface{}{
			"last_fetch":    now,
			"has_synced":    true,
			"fail_count":    0,
			"is_failed":     false,
			"last_error":    "",
			"final_url":     finalURL,
			"next_fetch_at": time.Time{},
		}
		if etag := resp.Header.Get("ETag"); etag != "" {
			updates["etag"] = etag
			feed.ETag = etag
		}
		if lastModified := resp.Header.Get("Last-Modified"); lastModified != "" {
			updates["last_modified"] = lastModified
			feed.LastModified = lastModified
		}
		if err := db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(updates).Error; err != nil {
			out.Err = fmt.Errorf("保存抓取状态失败: %w", err)
			out.Retryable = true
			return out
		}
		feed.LastFetch = now
		feed.HasSynced = true
		feed.FailCount = 0
		feed.IsFailed = false
		feed.LastError = ""
		feed.FinalURL = finalURL
		out.NotModified = true
		return out
	}

	if resp.StatusCode != http.StatusOK {
		// 5xx / 429 可能是暂时性的，允许重试
		out.Retryable = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		out.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
		out.Err = fmt.Errorf("HTTP %d", resp.StatusCode)
		return out
	}

	body, err := readLimited(resp.Body, maxFeedBytes, "订阅响应")
	if err != nil {
		out.Err = err
		out.Retryable = false
		return out
	}

	parsedFeed, repaired, err := parseFeedXML(body)
	if err != nil {
		out.Err = fmt.Errorf("解析失败: %w", err)
		return out
	}
	if repaired {
		utils.Infof("[Fetch] feed#%d 订阅源存在 XML 语法错误，已自动修复并解析成功", feed.ID)
	}

	// 预先算好 guid，去重后一次性查出已有文章与墓碑
	candidates := make([]fetchCandidate, 0, len(parsedFeed.Items))
	seenGUID := make(map[string]bool, len(parsedFeed.Items))
	for _, item := range parsedFeed.Items {
		guid := articleGUID(item)
		if seenGUID[guid] {
			continue
		}
		seenGUID[guid] = true
		candidates = append(candidates, fetchCandidate{item: item, guid: guid})
	}

	removed, err := loadTombstones(db, feed.ID, candidates)
	if err != nil {
		utils.Warnf("[Fetch] feed#%d 读取删除记录失败: %v", feed.ID, err)
	}

	existing, err := loadExistingGUIDs(db, feed.ID, candidates)
	if err != nil {
		out.Err = fmt.Errorf("查询已有文章失败: %w", err)
		out.Retryable = true
		return out
	}

	newArticles := make([]database.Article, 0, len(candidates))
	unreadAdded := 0
	for _, candidate := range candidates {
		if removed[candidate.guid] {
			out.Skipped++
			continue
		}
		if existing[candidate.guid] {
			continue
		}

		item := candidate.item
		pubDate := now
		if item.PublishedParsed != nil {
			pubDate = item.PublishedParsed.UTC()
		}
		// 早于保留期的条目直接跳过，不再入库
		if !skipBefore.IsZero() && item.PublishedParsed != nil && pubDate.Before(skipBefore) {
			out.Skipped++
			continue
		}

		author := articleAuthor(item)
		ruleOutcome := MatchRules(rules, feed.ID, item.Title, item.Description, author)
		isRead := isFirstSync || ruleOutcome.MarkRead
		isIgnored := ruleOutcome.Ignore
		if isIgnored {
			out.Ignored++
		}
		if !isRead && !isIgnored {
			unreadAdded++
		}
		newArticles = append(newArticles, database.Article{
			FeedID:          feed.ID,
			GUID:            candidate.guid,
			Title:           item.Title,
			Link:            sanitizeArticleLink(item.Link),
			Description:     item.Description,
			PubDate:         pubDate,
			IsRead:          isRead,
			IsStarred:       ruleOutcome.Star,
			Author:          author,
			IsIgnored:       isIgnored,
			HighlightLabel:  ruleOutcome.HighlightLabel,
			HighlightColor:  ruleOutcome.HighlightColor,
			IgnoredRuleID:   ruleOutcome.IgnoredRuleID,
			HighlightRuleID: ruleOutcome.HighlightRuleID,
		})
	}

	// 事务内批量写入文章并统一更新订阅状态与未读数
	var inserted int64
	err = db.Transaction(func(tx *gorm.DB) error {
		if len(newArticles) > 0 {
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(&newArticles, insertBatchSize)
			if res.Error != nil {
				return res.Error
			}
			inserted = res.RowsAffected
		}

		updates := map[string]interface{}{
			"title":         parsedFeed.Title,
			"description":   parsedFeed.Description,
			"last_fetch":    now,
			"fail_count":    0,
			"is_failed":     false,
			"last_error":    "",
			"has_synced":    true,
			"final_url":     finalURL,
			"etag":          resp.Header.Get("ETag"),
			"last_modified": resp.Header.Get("Last-Modified"),
			"next_fetch_at": time.Time{},
		}
		if !isFirstSync && unreadAdded > 0 && inserted > 0 {
			updates["unread_count"] = gorm.Expr("unread_count + ?", unreadAdded)
		}
		return tx.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(updates).Error
	})
	if err != nil {
		out.Err = fmt.Errorf("保存文章失败: %w", err)
		out.Retryable = true
		return out
	}

	// 同步内存中的结构体，供调用方使用最新值
	feed.Title = parsedFeed.Title
	feed.Description = parsedFeed.Description
	feed.LastFetch = now
	feed.FailCount = 0
	feed.IsFailed = false
	feed.LastError = ""
	feed.HasSynced = true
	feed.FinalURL = finalURL
	feed.ETag = resp.Header.Get("ETag")
	feed.LastModified = resp.Header.Get("Last-Modified")
	feed.NextFetchAt = time.Time{}
	if !isFirstSync && unreadAdded > 0 && inserted > 0 {
		feed.UnreadCount += unreadAdded
	}

	out.Added = int(inserted)
	return out
}

// sanitizeArticleLink 只接受 http/https 链接，其余置空（由前端渲染成不可点击卡片）
func sanitizeArticleLink(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return trimmed
}

// parseRetryAfter 解析 Retry-After（秒数或 HTTP 日期），无效时返回 0。
func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := time.ParseDuration(value + "s"); err == nil && seconds > 0 {
		return seconds
	}
	if when, err := http.ParseTime(value); err == nil {
		if d := time.Until(when); d > 0 {
			return d
		}
	}
	return 0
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

// loadExistingGUIDs 分块查询本批条目里已入库的 guid 集合，替代逐条 Find。
func loadExistingGUIDs(db *gorm.DB, feedID uint, candidates []fetchCandidate) (map[string]bool, error) {
	existing := make(map[string]bool)
	if len(candidates) == 0 {
		return existing, nil
	}

	guids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		guids = append(guids, candidate.guid)
	}

	for start := 0; start < len(guids); start += guidQueryChunkSize {
		end := min(start+guidQueryChunkSize, len(guids))
		var found []string
		if err := db.Model(&database.Article{}).
			Where("feed_id = ? AND guid IN ?", feedID, guids[start:end]).
			Pluck("guid", &found).Error; err != nil {
			return existing, err
		}
		for _, guid := range found {
			existing[guid] = true
		}
	}
	return existing, nil
}

// fetchAllMu 保证同一时间只有一轮全量抓取（定时任务/手动刷新/批量刷新互斥）。
var fetchAllMu sync.Mutex

// fetchRoundActive 标记当前是否有一轮抓取正在运行（只读查询用）
var fetchRoundActive atomic.Bool

// IsFetchRunning 返回当前是否有一轮抓取任务正在进行。
func IsFetchRunning() bool {
	return fetchRoundActive.Load()
}

// tryLockFetchRound / unlockFetchRound 供 JobManager 同步占用全局抓取锁。
func tryLockFetchRound() bool {
	if !fetchAllMu.TryLock() {
		return false
	}
	fetchRoundActive.Store(true)
	return true
}

func unlockFetchRound() {
	fetchRoundActive.Store(false)
	fetchAllMu.Unlock()
}

// FetchHooks 抓取过程中的事件回调（进度展示用）。
// 回调可能来自后台 goroutine，调用方需自行保证线程安全。
type FetchHooks struct {
	// OnSkip 订阅因暂停/退避/未到期被跳过，reason 为 paused / backoff / not_due
	OnSkip func(feed database.Feed, reason string)
	// OnStart 订阅开始抓取
	OnStart func(feed database.Feed)
	// OnFinish 订阅抓取结束（成功或失败）
	OnFinish func(feed database.Feed, result *FetchResult)
}

// feedScheduleDue 判断订阅按当前生效的抓取间隔是否到期。
func feedScheduleDue(feed database.Feed, defaultInterval string, now time.Time) bool {
	if feed.LastFetchAttempt.IsZero() {
		return true
	}
	interval := strings.TrimSpace(feed.FetchInterval)
	if interval == "" {
		interval = defaultInterval
	}
	if strings.TrimSpace(interval) == "" {
		return true
	}
	next, err := settings.NextRun(interval, feed.LastFetchAttempt)
	if err != nil {
		return true
	}
	return !next.After(now)
}

// SelectDueFeeds 按当前设置筛选出本轮定时任务应当抓取的订阅：
// 跳过暂停、失败退避未到期、以及未到自身/全局抓取间隔的订阅。
func SelectDueFeeds(feeds []database.Feed, defaultInterval string, now time.Time) []database.Feed {
	due := make([]database.Feed, 0, len(feeds))
	for _, f := range feeds {
		if f.FetchPaused {
			continue
		}
		if !f.NextFetchAt.IsZero() && f.NextFetchAt.After(now) {
			continue
		}
		if !feedScheduleDue(f, defaultInterval, now) {
			continue
		}
		due = append(due, f)
	}
	return due
}

// FetchAll 并发抓取多个订阅源，单个失败不影响其他源。
// 若已有一轮抓取在运行，立即返回 AlreadyRunning=true，不重复发起请求。
func FetchAll(ctx context.Context, db *gorm.DB, feeds []database.Feed, opts FetchOptions) FetchSummary {
	return FetchAllWithHooks(ctx, db, feeds, opts, FetchHooks{})
}

// FetchAllWithHooks 与 FetchAll 相同，但会把跳过/开始/结束事件通过 hooks 上报。
func FetchAllWithHooks(ctx context.Context, db *gorm.DB, feeds []database.Feed, opts FetchOptions, hooks FetchHooks) FetchSummary {
	summary := FetchSummary{Total: len(feeds)}
	if len(feeds) == 0 {
		return summary
	}
	if !tryLockFetchRound() {
		summary.AlreadyRunning = true
		return summary
	}
	defer unlockFetchRound()
	return fetchAllLocked(ctx, db, feeds, opts, hooks)
}

// fetchAllLocked 在已持有全局抓取锁的前提下执行一轮抓取。
func fetchAllLocked(ctx context.Context, db *gorm.DB, feeds []database.Feed, opts FetchOptions, hooks FetchHooks) FetchSummary {
	summary := FetchSummary{Total: len(feeds)}
	if len(feeds) == 0 {
		return summary
	}

	// 暂停 / 失败退避 / 抓取间隔：不满足条件的源在自动轮次中跳过
	now := time.Now().UTC()
	active := make([]database.Feed, 0, len(feeds))
	for _, f := range feeds {
		if !opts.IncludePaused && f.FetchPaused {
			summary.SkippedPaused++
			if hooks.OnSkip != nil {
				hooks.OnSkip(f, "paused")
			}
			continue
		}
		if !opts.IgnoreBackoff && !f.NextFetchAt.IsZero() && f.NextFetchAt.After(now) {
			summary.SkippedBackoff++
			if hooks.OnSkip != nil {
				hooks.OnSkip(f, "backoff")
			}
			continue
		}
		if opts.RespectSchedule && !feedScheduleDue(f, opts.DefaultInterval, now) {
			summary.SkippedNotDue++
			if hooks.OnSkip != nil {
				hooks.OnSkip(f, "not_due")
			}
			continue
		}
		active = append(active, f)
	}
	if len(active) == 0 {
		return summary
	}

	// 高优先级订阅先获得并发槽位
	sort.SliceStable(active, func(i, j int) bool {
		return active[i].FetchPriority > active[j].FetchPriority
	})

	concurrency := NormalizeConcurrency(opts.Concurrency)
	opts.Concurrency = concurrency
	ConfigureConcurrency(concurrency)

	type fetchEvent struct {
		feed  database.Feed
		start bool
		res   *FetchResult
	}

	sem := make(chan struct{}, concurrency)
	events := make(chan fetchEvent, len(active)*2)
	var wg sync.WaitGroup

	for i := range active {
		feed := active[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				events <- fetchEvent{feed: feed, res: &FetchResult{FeedID: feed.ID, Err: ctx.Err()}}
				return
			}
			defer func() { <-sem }()
			events <- fetchEvent{feed: feed, start: true}
			res := FetchAndSyncContext(ctx, db, &feed, opts)
			events <- fetchEvent{feed: feed, res: res}
		}()
	}

	go func() {
		wg.Wait()
		close(events)
	}()

	// 只由主 goroutine 汇总结果，worker 不直接改 summary，避免超时返回后的数据竞争
	for ev := range events {
		if ev.start {
			if hooks.OnStart != nil {
				hooks.OnStart(ev.feed)
			}
			continue
		}
		res := ev.res
		if res == nil {
			res = &FetchResult{FeedID: ev.feed.ID, Err: errors.New("抓取未返回结果")}
		}
		if res.Err != nil {
			summary.Failed++
		} else {
			summary.Succeeded++
			summary.NewArticles += res.NewArticles
			summary.SkippedOld += res.Skipped
			summary.IgnoredArticles += res.Ignored
		}
		if hooks.OnFinish != nil {
			hooks.OnFinish(ev.feed, res)
		}
	}
	if ctx.Err() != nil {
		summary.TimedOut = true
	}
	return summary
}

// failureBackoff 按连续失败次数计算指数退避时长（15 分钟起，最长 24 小时）
func failureBackoff(failCount int) time.Duration {
	if failCount <= 1 {
		return 15 * time.Minute
	}
	shift := failCount - 1
	if shift > 7 {
		shift = 7
	}
	backoff := 15 * time.Minute * time.Duration(1<<uint(shift))
	if backoff > 24*time.Hour {
		backoff = 24 * time.Hour
	}
	return backoff
}

// recordFailure 增加订阅源的连续失败计数并记录错误原因，计算退避时间，达到阈值时标记为失效
func recordFailure(db *gorm.DB, feed *database.Feed, cause error, retryAfter time.Duration) {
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
		utils.Errorf("[Fetch] feed#%d 累加失败计数异常: %v", feed.ID, err)
		return
	}

	var current database.Feed
	if err := db.Select("fail_count").First(&current, feed.ID).Error; err != nil {
		utils.Errorf("[Fetch] feed#%d 读取失败计数异常: %v", feed.ID, err)
		return
	}
	feed.FailCount = current.FailCount
	feed.LastError = reason

	backoff := failureBackoff(current.FailCount)
	if retryAfter > backoff {
		backoff = retryAfter
	}
	nextFetchAt := time.Now().UTC().Add(backoff)

	updates := map[string]interface{}{
		"is_failed":     current.FailCount >= 5,
		"next_fetch_at": nextFetchAt,
	}
	autoDisabled := false
	if feed.AutoDisableAfterFailures > 0 && current.FailCount >= feed.AutoDisableAfterFailures && !feed.FetchPaused {
		updates["fetch_paused"] = true
		updates["auto_disabled"] = true
		autoDisabled = true
	}
	if err := db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(updates).Error; err != nil {
		utils.Warnf("[Fetch] feed#%d 保存失败退避状态异常: %v", feed.ID, err)
	}
	feed.IsFailed = current.FailCount >= 5
	feed.NextFetchAt = nextFetchAt
	if autoDisabled {
		feed.FetchPaused = true
		feed.AutoDisabled = true
		utils.Warnf("[Fetch] feed#%d 连续失败 %d 次，已按订阅设置自动暂停抓取", feed.ID, current.FailCount)
	}

	if current.FailCount == 5 {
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

// resetFailure 重置订阅源的失败计数、错误信息与退避时间
func resetFailure(db *gorm.DB, feed *database.Feed) {
	if err := db.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]interface{}{
		"fail_count":    0,
		"is_failed":     false,
		"last_error":    "",
		"next_fetch_at": time.Time{},
	}).Error; err != nil {
		utils.Warnf("[Fetch] feed#%d 重置失败状态异常: %v", feed.ID, err)
	}
	feed.FailCount = 0
	feed.IsFailed = false
	feed.LastError = ""
	feed.NextFetchAt = time.Time{}
}
