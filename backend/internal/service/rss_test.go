package service

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"rss-tracker-backend/internal/database"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "service.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&database.Folder{}, &database.Feed{}, &database.Article{}, &database.ArticleTombstone{}, &database.Setting{},
		&database.Rule{}, &database.FeedFetchHistory{}, &database.SavedFilter{}, &database.APIToken{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestFetchStoresUTCSanitizesLinksAndUsesConditionalRequests(t *testing.T) {
	ConfigureNetworkPolicy(true)
	var requests atomic.Int32
	var sawIfNoneMatch, sawIfModifiedSince atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		if n > 1 {
			sawIfNoneMatch.Store(r.Header.Get("If-None-Match"))
			sawIfModifiedSince.Store(r.Header.Get("If-Modified-Since"))
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Last-Modified", "Mon, 01 Jun 2026 00:00:00 GMT")
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0"?>
<rss version="2.0"><channel><title>UTC Feed</title><description>d</description>
<item><title>Old local</title><link>javascript:alert(1)</link><guid>g1</guid><pubDate>Mon, 02 Jun 2026 10:00:00 +0800</pubDate><description>one</description></item>
<item><title>Newer UTC</title><link>https://example.com/ok</link><guid>g2</guid><pubDate>Mon, 02 Jun 2026 05:00:00 +0000</pubDate><description>two</description></item>
</channel></rss>`)
	}))
	defer srv.Close()

	db := newServiceTestDB(t)
	feed := database.Feed{URL: srv.URL, Title: "old", HasSynced: true}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}

	res := FetchAndSync(db, &feed, FetchOptions{})
	if res.Err != nil {
		t.Fatalf("fetch failed: %v", res.Err)
	}
	if res.NewArticles != 2 {
		t.Fatalf("new articles = %d, want 2", res.NewArticles)
	}

	var articles []database.Article
	if err := db.Where("feed_id = ?", feed.ID).Order("pub_date asc, id asc").Find(&articles).Error; err != nil {
		t.Fatalf("find articles: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("articles = %d", len(articles))
	}
	// 10:00+08:00 是 02:00 UTC，应早于 05:00 UTC 的文章，且统一以 UTC 存储
	if articles[0].GUID != "g1" || articles[1].GUID != "g2" {
		t.Fatalf("cross-timezone order wrong: %s, %s", articles[0].GUID, articles[1].GUID)
	}
	for _, a := range articles {
		if a.PubDate.Location() != time.UTC {
			t.Fatalf("pub_date not UTC: %v (%s)", a.PubDate, a.PubDate.Location())
		}
	}
	if articles[0].Link != "" {
		t.Fatalf("javascript link should be cleared, got %q", articles[0].Link)
	}
	if articles[1].Link != "https://example.com/ok" {
		t.Fatalf("https link changed: %q", articles[1].Link)
	}

	var storedFeed database.Feed
	if err := db.First(&storedFeed, feed.ID).Error; err != nil {
		t.Fatalf("reload feed: %v", err)
	}
	if storedFeed.ETag != `"v1"` || storedFeed.LastModified == "" {
		t.Fatalf("validators not stored: etag=%q lm=%q", storedFeed.ETag, storedFeed.LastModified)
	}
	if storedFeed.UnreadCount != 2 {
		t.Fatalf("unread_count = %d, want 2", storedFeed.UnreadCount)
	}

	// 第二次抓取发送条件请求并处理 304
	before := time.Now().Add(-time.Second)
	res2 := FetchAndSync(db, &feed, FetchOptions{})
	if res2.Err != nil {
		t.Fatalf("conditional fetch failed: %v", res2.Err)
	}
	if !res2.NotModified {
		t.Fatal("expected 304 NotModified")
	}
	if sawIfNoneMatch.Load() != `"v1"` || sawIfModifiedSince.Load() != "Mon, 01 Jun 2026 00:00:00 GMT" {
		t.Fatalf("conditional headers = %v / %v", sawIfNoneMatch.Load(), sawIfModifiedSince.Load())
	}
	var count int64
	db.Model(&database.Article{}).Where("feed_id = ?", feed.ID).Count(&count)
	if count != 2 {
		t.Fatalf("article count after 304 = %d", count)
	}
	if !feed.LastFetch.After(before) {
		t.Fatalf("last_fetch not updated on 304: %v", feed.LastFetch)
	}
}

func TestFetchFirstSyncMarksReadAndDeduplicates(t *testing.T) {
	ConfigureNetworkPolicy(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?>
<rss version="2.0"><channel><title>First</title>
<item><title>A</title><guid>dup</guid><pubDate>Mon, 02 Jun 2026 05:00:00 +0000</pubDate></item>
<item><title>B</title><guid>dup</guid><pubDate>Mon, 02 Jun 2026 06:00:00 +0000</pubDate></item>
<item><title>C</title><guid>g3</guid><pubDate>Mon, 02 Jun 2026 07:00:00 +0000</pubDate></item>
</channel></rss>`)
	}))
	defer srv.Close()

	db := newServiceTestDB(t)
	feed := database.Feed{URL: srv.URL}
	db.Create(&feed)
	res := FetchAndSync(db, &feed, FetchOptions{})
	if res.Err != nil {
		t.Fatalf("fetch: %v", res.Err)
	}
	if res.NewArticles != 2 {
		t.Fatalf("new articles = %d, want 2 (duplicate guid deduped)", res.NewArticles)
	}
	var unread int64
	db.Model(&database.Article{}).Where("feed_id = ? AND is_read = ?", feed.ID, false).Count(&unread)
	if unread != 0 {
		t.Fatalf("first sync should mark articles read, unread = %d", unread)
	}
	var stored database.Feed
	db.First(&stored, feed.ID)
	if !stored.HasSynced || stored.UnreadCount != 0 {
		t.Fatalf("feed after first sync: has_synced=%v unread=%d", stored.HasSynced, stored.UnreadCount)
	}
}

func TestFetchAllMutualExclusionAndSingleflight(t *testing.T) {
	ConfigureNetworkPolicy(true)
	entered := make(chan struct{}, 10)
	release := make(chan struct{})
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		entered <- struct{}{}
		<-release
		fmt.Fprint(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>S</title></channel></rss>`)
	}))
	defer srv.Close()

	db := newServiceTestDB(t)
	feed := database.Feed{URL: srv.URL, HasSynced: true}
	db.Create(&feed)

	done := make(chan FetchSummary, 1)
	go func() {
		done <- FetchAll(context.Background(), db, []database.Feed{feed}, FetchOptions{Concurrency: 1})
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("server was not hit")
	}

	// 第二轮全量抓取应立即返回 AlreadyRunning，不再发起 HTTP
	second := FetchAll(context.Background(), db, []database.Feed{feed}, FetchOptions{Concurrency: 1})
	if !second.AlreadyRunning {
		t.Fatalf("second FetchAll should be AlreadyRunning, got %+v", second)
	}

	// 同一订阅的并发 FetchAndSync 应合并为一次请求
	flightDone := make(chan *FetchResult, 2)
	f2 := feed
	f3 := feed
	go func() { flightDone <- FetchAndSync(db, &f2, FetchOptions{}) }()
	go func() { flightDone <- FetchAndSync(db, &f3, FetchOptions{}) }()
	time.Sleep(100 * time.Millisecond)
	close(release)
	first := <-done
	if first.AlreadyRunning || first.Failed != 0 {
		t.Fatalf("first summary = %+v", first)
	}
	for i := 0; i < 2; i++ {
		<-flightDone
	}
	// 第一轮 1 次 + 合并后的单飞 1 次（可能重合为 1 次，最多 2 次）
	if got := hits.Load(); got < 1 || got > 2 {
		t.Fatalf("http hits = %d, want 1-2", got)
	}
}

func TestFetchAllSkipsBackoffUnlessForced(t *testing.T) {
	ConfigureNetworkPolicy(true)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>S</title></channel></rss>`)
	}))
	defer srv.Close()

	db := newServiceTestDB(t)
	feed := database.Feed{URL: srv.URL, HasSynced: true, NextFetchAt: time.Now().UTC().Add(time.Hour)}
	db.Create(&feed)

	summary := FetchAll(context.Background(), db, []database.Feed{feed}, FetchOptions{})
	if summary.SkippedBackoff != 1 || hits.Load() != 0 {
		t.Fatalf("backoff skip failed: summary=%+v hits=%d", summary, hits.Load())
	}
	summary = FetchAll(context.Background(), db, []database.Feed{feed}, FetchOptions{IgnoreBackoff: true})
	if summary.SkippedBackoff != 0 || summary.Succeeded != 1 || hits.Load() != 1 {
		t.Fatalf("forced fetch failed: summary=%+v hits=%d", summary, hits.Load())
	}
}

func TestFailureSetsBackoff(t *testing.T) {
	ConfigureNetworkPolicy(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	db := newServiceTestDB(t)
	feed := database.Feed{URL: srv.URL, HasSynced: true}
	db.Create(&feed)
	res := FetchAndSync(db, &feed, FetchOptions{})
	if res.Err == nil {
		t.Fatal("expected error")
	}
	var stored database.Feed
	db.First(&stored, feed.ID)
	if stored.FailCount != 1 || stored.NextFetchAt.IsZero() {
		t.Fatalf("fail_count=%d next_fetch_at=%v", stored.FailCount, stored.NextFetchAt)
	}
	if time.Until(stored.NextFetchAt) < 90*time.Second {
		t.Fatalf("Retry-After not respected: next=%v", stored.NextFetchAt)
	}
	if failureBackoff(5) != 4*time.Hour {
		t.Fatalf("failureBackoff(5) = %v", failureBackoff(5))
	}
}

func TestSSRFPolicyBlocksPrivateNetworksWhenDisabled(t *testing.T) {
	ConfigureNetworkPolicy(false)
	t.Cleanup(func() { ConfigureNetworkPolicy(true) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "should not be reached")
	}))
	defer srv.Close()

	if _, err := NormalizeFeedURL(srv.URL); err == nil {
		t.Fatal("private URL should be rejected when SSRF protection is enabled")
	}
	if _, err := NormalizeFeedURL("https://93.184.216.34/feed.xml"); err != nil {
		t.Fatalf("public IP URL rejected unexpectedly: %v", err)
	}

	blocked := []string{"127.0.0.1", "10.0.0.1", "192.168.1.2", "172.16.0.1", "169.254.169.254", "100.64.0.1", "::1", "fc00::1", "fe80::1"}
	for _, raw := range blocked {
		if !isBlockedIP(net.ParseIP(raw)) {
			t.Fatalf("%s should be blocked", raw)
		}
	}
	if isBlockedIP(net.ParseIP("93.184.216.34")) {
		t.Fatal("public IP should not be blocked")
	}
}

func TestJSONFeedDiscovery(t *testing.T) {
	ConfigureNetworkPolicy(true)
	jsonFeed := `{"version":"https://jsonfeed.org/version/1.1","title":"JSON","items":[{"id":"1","content_text":"hi","url":"https://example.com/1"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.json":
			w.Header().Set("Content-Type", "application/feed+json")
			fmt.Fprint(w, jsonFeed)
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><head><link rel="alternate" type="application/feed+json" href="/feed.json"></head><body>home</body></html>`)
		}
	}))
	defer srv.Close()

	if !looksLikeFeed([]byte(jsonFeed)) {
		t.Fatal("JSON Feed should be recognized")
	}
	if !ProbeFeed(context.Background(), srv.URL+"/feed.json") {
		t.Fatal("ProbeFeed should accept JSON Feed")
	}
	discovered, auto, err := DiscoverFeedURL(srv.URL)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	want := srv.URL + "/feed.json"
	if !auto || discovered != want {
		t.Fatalf("discovered = %q auto=%v, want %q", discovered, auto, want)
	}
}

func TestReadLimitedAndSanitizeLink(t *testing.T) {
	if _, err := readLimited(strings.NewReader("01234567890"), 10, "响应"); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("oversized read should return clear error, got %v", err)
	}
	if got, err := readLimited(strings.NewReader("12345"), 10, "响应"); err != nil || string(got) != "12345" {
		t.Fatalf("normal read = %q, %v", got, err)
	}
	cases := map[string]string{
		"https://example.com/a": "https://example.com/a",
		"http://example.com/b":  "http://example.com/b",
		"javascript:alert(1)":   "",
		"data:text/html,hi":     "",
		"ftp://example.com/x":   "",
		"/relative":             "",
		"":                      "",
	}
	for raw, want := range cases {
		if got := sanitizeArticleLink(raw); got != want {
			t.Fatalf("sanitizeArticleLink(%q) = %q, want %q", raw, got, want)
		}
	}
}
