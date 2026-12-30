package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"rss-tracker-backend/internal/database"

	"gorm.io/gorm"
)

type redirectTrackerCtxKey struct{}

type redirectTracker struct {
	mu   sync.Mutex
	urls []string
}

func (t *redirectTracker) add(raw string) {
	if t == nil || strings.TrimSpace(raw) == "" {
		return
	}
	t.mu.Lock()
	t.urls = append(t.urls, raw)
	t.mu.Unlock()
}

func (t *redirectTracker) list() []string {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]string, len(t.urls))
	copy(out, t.urls)
	return out
}

func withRedirectTracker(ctx context.Context) (context.Context, *redirectTracker) {
	tracker := &redirectTracker{}
	return context.WithValue(ctx, redirectTrackerCtxKey{}, tracker), tracker
}

func redirectTrackerFromContext(ctx context.Context) *redirectTracker {
	if ctx == nil {
		return nil
	}
	tracker, _ := ctx.Value(redirectTrackerCtxKey{}).(*redirectTracker)
	return tracker
}

// TestFeedResult 测试当前订阅 URL 的结果（不写入数据库）
type TestFeedResult struct {
	OK            bool     `json:"ok"`
	StatusCode    int      `json:"status_code"`
	FinalURL      string   `json:"final_url"`
	RedirectChain []string `json:"redirect_chain"`
	DurationMs    int64    `json:"duration_ms"`
	ContentType   string   `json:"content_type"`
	Title         string   `json:"title"`
	ItemCount     int      `json:"item_count"`
	Error         string   `json:"error"`
}

// TestFeedURL 对指定 URL 执行一次探测性请求并解析订阅内容，不修改数据库。
func TestFeedURL(ctx context.Context, rawURL string) TestFeedResult {
	result := TestFeedResult{FinalURL: rawURL}
	start := time.Now()
	target, err := NormalizeFeedURL(rawURL)
	if err != nil {
		result.DurationMs = time.Since(start).Milliseconds()
		result.Error = err.Error()
		return result
	}
	result.FinalURL = target

	reqCtx, tracker := withRedirectTracker(ctx)
	req, err := http.NewRequestWithContext(reqCtx, "GET", target, nil)
	if err != nil {
		result.DurationMs = time.Since(start).Milliseconds()
		result.Error = "请求构造失败: " + err.Error()
		return result
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/feed+json, application/xml;q=0.9, text/xml;q=0.8, text/html;q=0.7, */*;q=0.5")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := currentHTTPClient().Do(req)
	result.RedirectChain = tracker.list()
	result.DurationMs = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = err.Error()
		if len(result.RedirectChain) > 0 {
			result.FinalURL = result.RedirectChain[len(result.RedirectChain)-1]
		}
		return result
	}
	defer resp.Body.Close()

	result.StatusCode = resp.StatusCode
	if resp.Request != nil && resp.Request.URL != nil {
		result.FinalURL = resp.Request.URL.String()
	}
	result.ContentType = resp.Header.Get("Content-Type")
	if resp.StatusCode != http.StatusOK {
		result.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return result
	}

	body, err := readLimited(resp.Body, maxFeedBytes, "订阅响应")
	result.DurationMs = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	parsed, _, err := parseFeedXML(body)
	if err != nil {
		result.Error = "解析失败: " + err.Error()
		return result
	}
	result.OK = true
	result.Title = parsed.Title
	result.ItemCount = len(parsed.Items)
	return result
}

// RecordFetchHistory 记录一次订阅抓取历史，并为每个订阅保留最近 20 条。
func RecordFetchHistory(db *gorm.DB, feedID uint, attemptedAt time.Time, statusCode int, finalURL string, redirects []string, durationMs int64, notModified, success bool, errText string) {
	if db == nil || feedID == 0 {
		return
	}
	redirectJSON, _ := json.Marshal(redirects)
	if len(redirects) == 0 {
		redirectJSON = []byte("[]")
	}
	if errText != "" && len(errText) > 1000 {
		errText = errText[:1000]
	}
	entry := database.FeedFetchHistory{
		FeedID:        feedID,
		AttemptedAt:   attemptedAt.UTC(),
		StatusCode:    statusCode,
		FinalURL:      finalURL,
		RedirectChain: string(redirectJSON),
		DurationMs:    durationMs,
		NotModified:   notModified,
		Success:       success,
		Error:         errText,
	}
	if err := db.Create(&entry).Error; err != nil {
		return
	}
	_ = db.Exec("DELETE FROM feed_fetch_histories WHERE feed_id = ? AND id NOT IN (SELECT id FROM feed_fetch_histories WHERE feed_id = ? ORDER BY attempted_at DESC, id DESC LIMIT 20)", feedID, feedID).Error
}

// LoadFetchHistory 读取某个订阅最近的历史记录（新的在前）。
func LoadFetchHistory(db *gorm.DB, feedID uint) ([]database.FeedFetchHistory, error) {
	var items []database.FeedFetchHistory
	err := db.Where("feed_id = ?", feedID).Order("attempted_at desc").Order("id desc").Limit(20).Find(&items).Error
	return items, err
}

// LatestFetchHistoryMap 返回每个订阅最新一条抓取历史。
func LatestFetchHistoryMap(db *gorm.DB) (map[uint]database.FeedFetchHistory, error) {
	var items []database.FeedFetchHistory
	err := db.Where("id IN (?)", db.Model(&database.FeedFetchHistory{}).Select("MAX(id)").Group("feed_id")).Find(&items).Error
	if err != nil {
		return nil, err
	}
	result := make(map[uint]database.FeedFetchHistory, len(items))
	for _, item := range items {
		result[item.FeedID] = item
	}
	return result, nil
}

// DecodeRedirectChain 将数据库里的 JSON 重定向链解码为切片。
func DecodeRedirectChain(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var chain []string
	if err := json.Unmarshal([]byte(raw), &chain); err != nil || chain == nil {
		return []string{}
	}
	return chain
}

// IsErrContextCanceled 辅助判断 ctx 取消
func IsErrContextCanceled(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
