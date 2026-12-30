package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"rss-tracker-backend/internal/database"
	"testing"
	"time"
)

func TestRulesMatchApplyAndDelete(t *testing.T) {
	db := newServiceTestDB(t)
	feed := database.Feed{URL: "https://example.com/feed", HasSynced: true}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	rule := database.Rule{
		Name: "spam", Enabled: true, FeedID: &feed.ID, Keyword: "spam",
		MarkRead: true, Ignore: true, HighlightLabel: "营销", HighlightColor: "red",
	}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatalf("create rule: %v", err)
	}
	article := database.Article{
		FeedID: feed.ID, GUID: "a1", Title: "This is SPAM message", Description: "buy now",
		PubDate: time.Now().UTC(), IsRead: false,
	}
	article2 := database.Article{
		FeedID: feed.ID, GUID: "a2", Title: "Normal", Description: "hello", Author: "Alice",
		PubDate: time.Now().UTC(), IsRead: false,
	}
	if err := db.Create(&article).Error; err != nil || db.Create(&article2).Error != nil {
		t.Fatal("create articles failed")
	}

	// MatchRules 按条件匹配并合并动作
	rules, err := loadEnabledRules(db)
	if err != nil || len(rules) != 1 {
		t.Fatalf("load rules: %v len=%d", err, len(rules))
	}
	outcome := MatchRules(rules, feed.ID, "This is SPAM message", "buy now", "")
	if !outcome.MarkRead || !outcome.Ignore || outcome.HighlightLabel != "营销" || outcome.HighlightColor != "red" {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
	if outcome := MatchRules(rules, feed.ID, "Normal", "hello", ""); outcome.MarkRead || outcome.Ignore {
		t.Fatalf("non-matching rule applied: %+v", outcome)
	}

	affected, err := ApplyRuleToExistingArticles(db, rule)
	if err != nil || affected != 1 {
		t.Fatalf("apply existing: affected=%d err=%v", affected, err)
	}
	var stored database.Article
	db.First(&stored, article.ID)
	if !stored.IsIgnored || !stored.IsRead || stored.HighlightLabel != "营销" || stored.IgnoredRuleID == nil || *stored.IgnoredRuleID != rule.ID {
		t.Fatalf("rule not applied correctly: %+v", stored)
	}
	var feedAfter database.Feed
	db.First(&feedAfter, feed.ID)
	if feedAfter.UnreadCount != 1 {
		t.Fatalf("unread_count = %d, want 1 (ignored article excluded)", feedAfter.UnreadCount)
	}

	if err := DeleteRuleAndClearEffects(db, rule.ID); err != nil {
		t.Fatalf("delete rule: %v", err)
	}
	db.First(&stored, article.ID)
	if stored.IsIgnored || stored.HighlightLabel != "" || stored.HighlightColor != "" || stored.IgnoredRuleID != nil || stored.HighlightRuleID != nil {
		t.Fatalf("rule effects not cleared: %+v", stored)
	}
	db.First(&feedAfter, feed.ID)
	// 文章已被规则标记为已读，因此隐藏解除后仍不计未读
	if feedAfter.UnreadCount != 1 {
		t.Fatalf("unread_count after delete = %d, want 1", feedAfter.UnreadCount)
	}
}

func TestFetchAppliesRulesHistoryAndRetentionOverride(t *testing.T) {
	ConfigureNetworkPolicy(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		now := time.Now().UTC()
		old := now.AddDate(0, 0, -5).Format(time.RFC1123Z)
		fresh := now.Format(time.RFC1123Z)
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Rules Feed</title><description>d</description>
			<item><title>Spam offer</title><link>https://example.com/1</link><guid>s1</guid><pubDate>%s</pubDate><description>buy</description></item>
			<item><title>Good by Alice</title><link>https://example.com/2</link><guid>g2</guid><pubDate>%s</pubDate><author>Alice</author><description>hello</description></item>
			<item><title>Too old</title><link>https://example.com/3</link><guid>g3</guid><pubDate>%s</pubDate><description>old</description></item>
			</channel></rss>`, fresh, fresh, old)
	}))
	defer srv.Close()

	db := newServiceTestDB(t)
	retention := 2
	feed := database.Feed{URL: srv.URL, HasSynced: true, RetentionDays: &retention}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	rules := []database.Rule{
		{Name: "spam", Enabled: true, FeedID: &feed.ID, Keyword: "spam", MarkRead: true, Ignore: true, HighlightLabel: "垃圾", HighlightColor: "amber"},
		{Name: "alice", Enabled: true, FeedID: &feed.ID, Author: "Alice", Star: true},
	}
	for i := range rules {
		if err := db.Create(&rules[i]).Error; err != nil {
			t.Fatalf("create rule: %v", err)
		}
	}
	res := FetchAndSync(db, &feed, FetchOptions{RetentionDays: 30})
	if res.Err != nil {
		t.Fatalf("fetch: %v", res.Err)
	}
	if res.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1 (feed retention override 2 days)", res.Skipped)
	}
	if res.Ignored != 1 {
		t.Fatalf("ignored = %d, want 1", res.Ignored)
	}
	var articles []database.Article
	db.Where("feed_id = ?", feed.ID).Order("guid asc").Find(&articles)
	if len(articles) != 2 {
		t.Fatalf("articles = %d, want 2", len(articles))
	}
	if articles[0].GUID != "g2" || !articles[0].IsStarred || articles[0].IsRead {
		t.Fatalf("alice article wrong: %+v", articles[0])
	}
	if articles[1].GUID != "s1" || !articles[1].IsIgnored || !articles[1].IsRead || articles[1].HighlightLabel != "垃圾" {
		t.Fatalf("spam article wrong: %+v", articles[1])
	}
	var stored database.Feed
	db.First(&stored, feed.ID)
	if stored.UnreadCount != 1 {
		t.Fatalf("unread_count = %d, want 1", stored.UnreadCount)
	}
	history, err := LoadFetchHistory(db, feed.ID)
	if err != nil || len(history) != 1 {
		t.Fatalf("history len=%d err=%v", len(history), err)
	}
	if history[0].StatusCode != 200 || !history[0].Success {
		t.Fatalf("history wrong: %+v", history[0])
	}
}

func TestCleanupWithPolicies(t *testing.T) {
	db := newServiceTestDB(t)
	days7, days0 := 7, 0
	feed7 := database.Feed{URL: "https://example.com/f7", HasSynced: true, RetentionDays: &days7}
	feed0 := database.Feed{URL: "https://example.com/f0", HasSynced: true, RetentionDays: &days0}
	feedDefault := database.Feed{URL: "https://example.com/fd", HasSynced: true}
	for _, f := range []*database.Feed{&feed7, &feed0, &feedDefault} {
		if err := db.Create(f).Error; err != nil {
			t.Fatalf("create feed: %v", err)
		}
	}
	now := time.Now().UTC()
	makeArticle := func(feedID uint, guid string, ageDays int, read bool) {
		a := database.Article{FeedID: feedID, GUID: guid, PubDate: now.AddDate(0, 0, -ageDays), IsRead: read}
		if err := db.Create(&a).Error; err != nil {
			t.Fatalf("create article: %v", err)
		}
	}
	makeArticle(feed7.ID, "f7-old-read", 10, true)
	makeArticle(feed0.ID, "f0-old-read", 100, true)
	makeArticle(feedDefault.ID, "fd-old-read", 10, true)

	deleted, err := CleanupWithPolicies(db, 30, "read")
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1 (only feed7 override 7 days)", deleted)
	}
	var count int64
	db.Model(&database.Article{}).Where("guid = ?", "f7-old-read").Count(&count)
	if count != 0 {
		t.Fatal("f7 article should be deleted")
	}
	db.Model(&database.Article{}).Where("guid = ?", "f0-old-read").Count(&count)
	if count != 1 {
		t.Fatal("feed with retention 0 should never cleanup")
	}
	db.Model(&database.Article{}).Where("guid = ?", "fd-old-read").Count(&count)
	if count != 1 {
		t.Fatal("default 30-day feed should keep 10-day article")
	}
}

func TestTestFeedURLRedirectsAndRescanAlternatives(t *testing.T) {
	ConfigureNetworkPolicy(true)
	rssBody := `<?xml version="1.0"?><rss version="2.0"><channel><title>Alt Feed</title><description>d</description><item><title>One</title><guid>1</guid><link>https://example.com/1</link></item></channel></rss>`
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/feed.xml", http.StatusFound)
	})
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, rssBody)
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><link rel="alternate" type="application/rss+xml" href="/alt.xml"></head></html>`)
	})
	mux.HandleFunc("/alt.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, rssBody)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	result := TestFeedURL(context.Background(), srv.URL+"/old")
	if !result.OK || result.StatusCode != 200 || result.Title != "Alt Feed" || result.ItemCount != 1 {
		t.Fatalf("test feed result wrong: %+v", result)
	}
	if len(result.RedirectChain) == 0 || result.FinalURL != srv.URL+"/feed.xml" {
		t.Fatalf("redirect info wrong: final=%s chain=%v", result.FinalURL, result.RedirectChain)
	}

	db := newServiceTestDB(t)
	feed := database.Feed{URL: srv.URL + "/page", HasSynced: true}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	found, err := RescanFeedAlternatives(context.Background(), db, feed.ID, feed.URL)
	if err != nil {
		t.Fatalf("rescan: %v", err)
	}
	if found != srv.URL+"/alt.xml" {
		t.Fatalf("alternative = %q", found)
	}
	var stored database.Feed
	db.First(&stored, feed.ID)
	if stored.SuggestedURL != srv.URL+"/alt.xml" {
		t.Fatalf("suggested_url = %q", stored.SuggestedURL)
	}

	RecordFetchHistory(db, feed.ID, time.Now().UTC(), 200, srv.URL+"/alt.xml", []string{srv.URL + "/alt.xml"}, 42, false, true, "")
	latest, err := LatestFetchHistoryMap(db)
	if err != nil || latest[feed.ID].StatusCode != 200 {
		t.Fatalf("latest history wrong: %+v err=%v", latest, err)
	}
}

func TestFetchJobManagerProgressAndRetry(t *testing.T) {
	ConfigureNetworkPolicy(true)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Good</title><description>d</description><item><title>A</title><guid>a</guid><link>https://example.com/a</link></item></channel></rss>`)
	}))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer bad.Close()

	db := newServiceTestDB(t)
	feeds := []database.Feed{
		{URL: good.URL, HasSynced: true},
		{URL: bad.URL, HasSynced: true},
		{URL: good.URL + "/paused", HasSynced: true, FetchPaused: true},
	}
	for i := range feeds {
		if err := db.Create(&feeds[i]).Error; err != nil {
			t.Fatalf("create feed: %v", err)
		}
	}
	mgr := NewJobManager(db, func() FetchOptions { return FetchOptions{Concurrency: 2} })
	job, err := mgr.Start(feeds, FetchOptions{Concurrency: 2, IgnoreBackoff: true}, time.Minute)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, err := mgr.Start(feeds, FetchOptions{Concurrency: 2}, time.Minute); err != ErrFetchAlreadyRunning {
		t.Fatalf("second start err = %v, want already running", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		cur, ok := mgr.Get(job.ID)
		if ok && cur.Status != "running" {
			if cur.Succeeded != 1 || cur.Failed != 1 || cur.SkippedPaused != 1 || cur.NewArticles != 1 {
				t.Fatalf("job summary wrong: %+v", cur)
			}
			break
		}
		if time.Now().After(deadline) {
			cur, _ := mgr.Get(job.ID)
			t.Fatalf("job did not finish: %+v", cur)
		}
		time.Sleep(10 * time.Millisecond)
	}
	retryJob, err := mgr.RetryFailed(job.ID, time.Minute)
	if err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if retryJob.ID == job.ID || retryJob.Total != 1 {
		t.Fatalf("retry job wrong: %+v", retryJob)
	}
	// 等重试任务结束后清理
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cur, ok := mgr.Get(retryJob.ID); ok && cur.Status != "running" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}
