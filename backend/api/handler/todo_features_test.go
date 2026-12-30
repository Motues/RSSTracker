package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/internal/settings"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTodoTestHandler(t *testing.T) *Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	service.ConfigureNetworkPolicy(true)
	dbPath := filepath.Join(t.TempDir(), "todo.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&database.Folder{}, &database.Feed{}, &database.Article{}, &database.ArticleTombstone{},
		&database.Setting{}, &database.Rule{}, &database.FeedFetchHistory{}, &database.SavedFilter{}, &database.APIToken{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := database.SetupFTS(db); err != nil {
		t.Fatalf("setup fts: %v", err)
	}
	cfg := &config.Config{
		AppUsername:            config.DefaultUsername,
		AppPassword:            config.DefaultPassword,
		DBPath:                 dbPath,
		JWTSecret:              "test-secret",
		ArticleRetentionDays:   30,
		CleanupIntervalMinutes: 720,
		FetchInterval:          "8h",
		FetchConcurrency:       4,
		AllowPrivateNetworks:   true,
	}
	h := &Handler{DB: db, Config: cfg}
	h.Settings = settings.NewStore(db, cfg)
	h.Jobs = service.NewJobManager(db, func() service.FetchOptions {
		cur := h.Settings.Get()
		return service.FetchOptions{Concurrency: cur.FetchConcurrency, RetentionDays: cur.RetentionDays, DefaultInterval: cur.FetchInterval}
	})
	return h
}

func performJSON(t *testing.T, router http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func multipartRequest(t *testing.T, method, path, field, filename, content string, extra map[string]string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	for key, value := range extra {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func waitJobDone(t *testing.T, h *Handler, id string) service.FetchJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		job, ok := h.Jobs.Get(id)
		if ok && job.Status != "running" {
			return job
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s not finished: %+v", id, job)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAsyncFetchJobEndpointsAndSSE(t *testing.T) {
	h := newTodoTestHandler(t)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Good</title><description>d</description><item><title>New</title><guid>n1</guid><link>https://example.com/n1</link></item></channel></rss>`)
	}))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer bad.Close()
	feeds := []database.Feed{
		{URL: good.URL, HasSynced: true},
		{URL: bad.URL, HasSynced: true},
		{URL: good.URL + "/paused", HasSynced: true, FetchPaused: true},
	}
	for i := range feeds {
		if err := h.DB.Create(&feeds[i]).Error; err != nil {
			t.Fatalf("create feed: %v", err)
		}
	}
	router := gin.New()
	router.POST("/api/fetch", h.StartFetchJob)
	router.GET("/api/fetch/current", h.GetCurrentFetchJob)
	router.GET("/api/fetch/jobs/:id", h.GetFetchJob)
	router.GET("/api/fetch/jobs/:id/events", h.StreamFetchJobEvents)
	router.POST("/api/fetch/jobs/:id/retry", h.RetryFetchJob)

	w := performJSON(t, router, http.MethodPost, "/api/fetch", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("start job = %d body=%s", w.Code, w.Body.String())
	}
	body := decodeJSON(t, w)
	data := body["data"].(map[string]any)
	jobID := data["job_id"].(string)
	if jobID == "" {
		t.Fatal("empty job_id")
	}
	job := waitJobDone(t, h, jobID)
	if job.Total != 3 || job.Succeeded != 1 || job.Failed != 1 || job.SkippedPaused != 1 || job.NewArticles != 1 {
		t.Fatalf("job summary wrong: %+v", job)
	}

	w = performJSON(t, router, http.MethodGet, "/api/fetch/jobs/"+jobID, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get job = %d", w.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/fetch/jobs/"+jobID+"/events", nil)
	se := httptest.NewRecorder()
	router.ServeHTTP(se, req)
	if !strings.Contains(se.Body.String(), "event: progress") || !strings.Contains(se.Body.String(), jobID) {
		t.Fatalf("sse body = %q", se.Body.String())
	}

	w = performJSON(t, router, http.MethodPost, "/api/fetch/jobs/"+jobID+"/retry", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("retry = %d body=%s", w.Code, w.Body.String())
	}
	retryBody := decodeJSON(t, w)
	retryData := retryBody["data"].(map[string]any)
	retryID := retryData["job_id"].(string)
	if retryID == jobID {
		t.Fatal("retry returned same job id")
	}
	retryJob := waitJobDone(t, h, retryID)
	if retryJob.Total != 1 || retryJob.Failed != 1 {
		t.Fatalf("retry job wrong: %+v", retryJob)
	}
}
func TestFeedOptionsDiagnosticsAndReset(t *testing.T) {
	h := newTodoTestHandler(t)
	rssBody := `<?xml version="1.0"?><rss version="2.0"><channel><title>Diag Feed</title><description>d</description><item><title>One</title><guid>g1</guid><link>https://example.com/1</link></item></channel></rss>`
	mux := http.NewServeMux()
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, rssBody)
	})
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/feed", http.StatusFound) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	feed := database.Feed{URL: srv.URL + "/feed", HasSynced: true}
	if err := h.DB.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	router := gin.New()
	router.PUT("/api/feeds/:id", h.UpdateFeed)
	router.GET("/api/feeds/status", h.GetFeedStatus)
	router.GET("/api/feeds/:id/diagnostics", h.GetFeedDiagnostics)
	router.POST("/api/feeds/:id/test", h.TestFeed)
	router.POST("/api/feeds/:id/reset-failures", h.ResetFeedFailures)
	router.POST("/api/feeds/:id/reprobe", h.ReprobeFeed)

	w := performJSON(t, router, http.MethodPut, fmt.Sprintf("/api/feeds/%d", feed.ID), map[string]any{
		"fetch_paused": true, "fetch_interval": "1h", "fetch_priority": 1, "retention_days": 7, "auto_disable_after_failures": 2,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update feed = %d body=%s", w.Code, w.Body.String())
	}
	var stored database.Feed
	h.DB.First(&stored, feed.ID)
	if !stored.FetchPaused || stored.FetchInterval != "@every 1h" || stored.FetchPriority != 1 || stored.RetentionDays == nil || *stored.RetentionDays != 7 || stored.AutoDisableAfterFailures != 2 {
		t.Fatalf("feed options not saved: %+v", stored)
	}
	for _, bad := range []map[string]any{
		{"fetch_priority": 5}, {"retention_days": 4000}, {"auto_disable_after_failures": 101}, {"fetch_interval": "not-a-schedule"},
	} {
		w = performJSON(t, router, http.MethodPut, fmt.Sprintf("/api/feeds/%d", feed.ID), bad)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid option %v = %d, want 400", bad, w.Code)
		}
	}

	w = performJSON(t, router, http.MethodPost, fmt.Sprintf("/api/feeds/%d/test", feed.ID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("test feed = %d body=%s", w.Code, w.Body.String())
	}
	testData := decodeJSON(t, w)["data"].(map[string]any)
	if testData["ok"] != true || testData["title"] != "Diag Feed" {
		t.Fatalf("test result wrong: %v", testData)
	}

	service.RecordFetchHistory(h.DB, feed.ID, time.Now().UTC(), 200, srv.URL+"/feed", []string{srv.URL + "/feed"}, 30, false, true, "")
	w = performJSON(t, router, http.MethodGet, fmt.Sprintf("/api/feeds/%d/diagnostics", feed.ID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("diagnostics = %d", w.Code)
	}
	diagData := decodeJSON(t, w)["data"].(map[string]any)
	if len(diagData["history"].([]any)) != 1 {
		t.Fatalf("history wrong: %v", diagData)
	}
	w = performJSON(t, router, http.MethodGet, "/api/feeds/status", nil)
	statusBody := decodeJSON(t, w)["data"].(map[string]any)
	statusFeed := statusBody["feeds"].([]any)[0].(map[string]any)
	if statusFeed["last_http_status"].(float64) != 200 || statusFeed["fetch_paused"] != true {
		t.Fatalf("status fields wrong: %v", statusFeed)
	}

	h.DB.Model(&database.Feed{}).Where("id = ?", feed.ID).Updates(map[string]any{
		"fail_count": 3, "is_failed": true, "last_error": "boom", "auto_disabled": true, "fetch_paused": true,
	})
	w = performJSON(t, router, http.MethodPost, fmt.Sprintf("/api/feeds/%d/reset-failures", feed.ID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("reset failures = %d body=%s", w.Code, w.Body.String())
	}
	h.DB.First(&stored, feed.ID)
	if stored.FailCount != 0 || stored.IsFailed || stored.AutoDisabled || stored.FetchPaused || stored.LastError != "" {
		t.Fatalf("reset did not restore feed: %+v", stored)
	}
}

func TestRulesEngineEndpointsAndFetch(t *testing.T) {
	h := newTodoTestHandler(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0"?><rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><channel><title>Rule Feed</title><description>d</description>
			<item><title>Buy SPAM now</title><guid>r1</guid><link>https://example.com/1</link><description>spam desc</description></item>
			<item><title>Normal post</title><guid>r2</guid><link>https://example.com/2</link><description>ok</description></item>
			</channel></rss>`)
	}))
	defer srv.Close()
	router := gin.New()
	router.GET("/api/rules", h.GetRules)
	router.POST("/api/rules", h.CreateRule)
	router.PUT("/api/rules/:id", h.UpdateRule)
	router.DELETE("/api/rules/:id", h.DeleteRule)
	router.POST("/api/rules/:id/apply", h.ApplyRule)
	router.GET("/api/articles", h.GetArticles)

	if w := performJSON(t, router, http.MethodPost, "/api/rules", map[string]any{"name": "bad", "mark_read": true}); w.Code != http.StatusBadRequest {
		t.Fatalf("missing condition status = %d", w.Code)
	}
	if w := performJSON(t, router, http.MethodPost, "/api/rules", map[string]any{"name": "bad", "keyword": "x"}); w.Code != http.StatusBadRequest {
		t.Fatalf("missing action status = %d", w.Code)
	}

	w := performJSON(t, router, http.MethodPost, "/api/rules", map[string]any{
		"name": "spam filter", "keyword": "spam", "mark_read": true, "ignore": true,
		"highlight_label": "垃圾", "highlight_color": "red",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create rule = %d body=%s", w.Code, w.Body.String())
	}
	ruleID := uint(decodeJSON(t, w)["data"].(map[string]any)["id"].(float64))
	w = performJSON(t, router, http.MethodPut, fmt.Sprintf("/api/rules/%d", ruleID), map[string]any{"star": true})
	if w.Code != http.StatusOK {
		t.Fatalf("update rule = %d body=%s", w.Code, w.Body.String())
	}

	feed := database.Feed{URL: srv.URL, HasSynced: true}
	h.DB.Create(&feed)
	existing := database.Article{FeedID: feed.ID, GUID: "old-spam", Title: "old spam", PubDate: time.Now().UTC(), IsRead: false}
	h.DB.Create(&existing)
	w = performJSON(t, router, http.MethodPost, fmt.Sprintf("/api/rules/%d/apply", ruleID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("apply rule = %d body=%s", w.Code, w.Body.String())
	}
	h.DB.First(&existing, existing.ID)
	if !existing.IsIgnored || !existing.IsStarred || existing.HighlightLabel != "垃圾" {
		t.Fatalf("apply rule did not update article: %+v", existing)
	}

	res := service.FetchAndSync(h.DB, &feed, h.fetchOptions())
	if res.Err != nil || res.NewArticles != 2 || res.Ignored != 1 {
		t.Fatalf("fetch with rules wrong: %+v", res)
	}
	w = performJSON(t, router, http.MethodGet, "/api/articles?read_status=all", nil)
	listData := decodeJSON(t, w)["data"].(map[string]any)
	articles := listData["articles"].([]any)
	if len(articles) != 1 {
		t.Fatalf("visible articles = %d, want 1 (ignored hidden)", len(articles))
	}
	for _, item := range articles {
		if strings.Contains(item.(map[string]any)["title"].(string), "SPAM") {
			t.Fatalf("ignored article visible: %v", item)
		}
	}

	w = performJSON(t, router, http.MethodDelete, fmt.Sprintf("/api/rules/%d", ruleID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete rule = %d", w.Code)
	}
	w = performJSON(t, router, http.MethodGet, "/api/articles?read_status=all", nil)
	articles = decodeJSON(t, w)["data"].(map[string]any)["articles"].([]any)
	if len(articles) != 3 {
		t.Fatalf("articles after delete = %d, want 3", len(articles))
	}
}

func TestSavedFiltersCRUD(t *testing.T) {
	h := newTodoTestHandler(t)
	router := gin.New()
	router.GET("/api/saved-filters", h.GetSavedFilters)
	router.POST("/api/saved-filters", h.CreateSavedFilter)
	router.PUT("/api/saved-filters/:id", h.UpdateSavedFilter)
	router.DELETE("/api/saved-filters/:id", h.DeleteSavedFilter)
	params := map[string]any{
		"keyword": "go", "filter_status": "unread", "starred_only": true, "time_range": "7d",
		"sort_order": "desc", "view_mode": "card", "grouped": false, "page_size": 20,
	}
	w := performJSON(t, router, http.MethodPost, "/api/saved-filters", map[string]any{"name": "未读收藏", "params": params})
	if w.Code != http.StatusOK {
		t.Fatalf("create filter = %d body=%s", w.Code, w.Body.String())
	}
	id := int(decodeJSON(t, w)["data"].(map[string]any)["id"].(float64))
	if w := performJSON(t, router, http.MethodPost, "/api/saved-filters", map[string]any{"name": "未读收藏", "params": params}); w.Code != http.StatusBadRequest {
		t.Fatalf("duplicate name = %d", w.Code)
	}
	if w := performJSON(t, router, http.MethodPost, "/api/saved-filters", map[string]any{"name": "bad", "params": map[string]any{"filter_status": "bogus"}}); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid params = %d", w.Code)
	}
	w = performJSON(t, router, http.MethodPut, fmt.Sprintf("/api/saved-filters/%d", id), map[string]any{"name": "未读收藏2"})
	if w.Code != http.StatusOK {
		t.Fatalf("update filter = %d", w.Code)
	}
	w = performJSON(t, router, http.MethodGet, "/api/saved-filters", nil)
	list := decodeJSON(t, w)["data"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "未读收藏2" {
		t.Fatalf("list wrong: %v", list)
	}
	if w := performJSON(t, router, http.MethodDelete, fmt.Sprintf("/api/saved-filters/%d", id), nil); w.Code != http.StatusOK {
		t.Fatalf("delete filter = %d", w.Code)
	}
}
func TestArticleBatchUndoAndMarkAbove(t *testing.T) {
	h := newTodoTestHandler(t)
	feed := database.Feed{URL: "https://example.com/f", HasSynced: true}
	h.DB.Create(&feed)
	now := time.Now().UTC()
	arts := []database.Article{
		{FeedID: feed.ID, GUID: "a1", Title: "one", PubDate: now.Add(-time.Hour)},
		{FeedID: feed.ID, GUID: "a2", Title: "two", PubDate: now.Add(-2 * time.Hour)},
		{FeedID: feed.ID, GUID: "a3", Title: "three", PubDate: now.Add(-3 * time.Hour)},
	}
	for i := range arts {
		if err := h.DB.Create(&arts[i]).Error; err != nil {
			t.Fatalf("create article: %v", err)
		}
	}
	h.DB.Model(&database.Feed{}).Where("id = ?", feed.ID).Update("unread_count", 3)
	router := gin.New()
	router.POST("/api/articles/batch", h.BatchArticles)
	router.POST("/api/articles/undo", h.UndoArticles)
	router.POST("/api/articles/mark-above-read", h.MarkAboveRead)
	router.POST("/api/articles/mark-all-read", h.MarkAllRead)
	router.GET("/api/articles", h.GetArticles)

	w := performJSON(t, router, http.MethodPost, "/api/articles/batch", map[string]any{"action": "mark_read", "ids": []uint{arts[0].ID, arts[1].ID}})
	if w.Code != http.StatusOK {
		t.Fatalf("batch read = %d body=%s", w.Code, w.Body.String())
	}
	batchData := decodeJSON(t, w)["data"].(map[string]any)
	undoToken := batchData["undo_token"].(string)
	if undoToken == "" || batchData["affected"].(float64) != 2 {
		t.Fatalf("batch response wrong: %v", batchData)
	}
	var stored database.Feed
	h.DB.First(&stored, feed.ID)
	if stored.UnreadCount != 1 {
		t.Fatalf("unread after batch = %d, want 1", stored.UnreadCount)
	}
	w = performJSON(t, router, http.MethodPost, "/api/articles/undo", map[string]any{"token": undoToken})
	if w.Code != http.StatusOK {
		t.Fatalf("undo = %d body=%s", w.Code, w.Body.String())
	}
	h.DB.First(&stored, feed.ID)
	if stored.UnreadCount != 3 {
		t.Fatalf("unread after undo = %d, want 3", stored.UnreadCount)
	}
	if w := performJSON(t, router, http.MethodPost, "/api/articles/undo", map[string]any{"token": undoToken}); w.Code != http.StatusGone {
		t.Fatalf("second undo = %d, want 410", w.Code)
	}

	w = performJSON(t, router, http.MethodPost, "/api/articles/batch", map[string]any{"action": "star", "ids": []uint{arts[0].ID}})
	if w.Code != http.StatusOK {
		t.Fatalf("star batch = %d", w.Code)
	}
	var a1 database.Article
	h.DB.First(&a1, arts[0].ID)
	if !a1.IsStarred {
		t.Fatal("article not starred")
	}

	w = performJSON(t, router, http.MethodPost, "/api/articles/mark-above-read?read_status=all&sort=desc", map[string]any{"article_id": arts[1].ID})
	if w.Code != http.StatusOK {
		t.Fatalf("mark above = %d body=%s", w.Code, w.Body.String())
	}
	aboveData := decodeJSON(t, w)["data"].(map[string]any)
	if aboveData["affected"].(float64) != 2 {
		t.Fatalf("mark above affected = %v, want 2", aboveData["affected"])
	}
	var a3 database.Article
	h.DB.First(&a3, arts[2].ID)
	if a3.IsRead {
		t.Fatal("a3 should remain unread")
	}
	w = performJSON(t, router, http.MethodPost, "/api/articles/undo", map[string]any{"token": aboveData["undo_token"].(string)})
	if w.Code != http.StatusOK {
		t.Fatalf("undo mark above = %d", w.Code)
	}

	w = performJSON(t, router, http.MethodPost, "/api/articles/mark-all-read?read_status=all", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("mark all = %d body=%s", w.Code, w.Body.String())
	}
	allData := decodeJSON(t, w)["data"].(map[string]any)
	if allData["affected"].(float64) != 3 || allData["undo_token"] == "" {
		t.Fatalf("mark all data wrong: %v", allData)
	}
}

func TestBackupExportAndRestore(t *testing.T) {
	h := newTodoTestHandler(t)
	folder := database.Folder{Name: "技术", SortOrder: 1}
	h.DB.Create(&folder)
	feed := database.Feed{URL: "https://example.com/feed", Title: "Feed", FolderID: &folder.ID, HasSynced: true, UnreadCount: 1}
	h.DB.Create(&feed)
	article := database.Article{FeedID: feed.ID, GUID: "g1", Title: "Hello", Link: "https://example.com/1", PubDate: time.Now().UTC(), IsStarred: true, Author: "Alice"}
	h.DB.Create(&article)
	rule := database.Rule{Name: "r", Enabled: true, Keyword: "x", Star: true}
	h.DB.Create(&rule)
	filter := database.SavedFilter{Name: "f", Params: `{"keyword":"","filter_status":"unread","starred_only":false,"time_range":"all","sort_order":"desc","view_mode":"card","grouped":false,"page_size":10}`}
	h.DB.Create(&filter)
	if _, err := h.Settings.Update(settings.Settings{RetentionDays: 9, RetentionScope: "all", FetchConcurrency: 2, FetchInterval: "@every 2h"}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	h.DB.Create(&database.Setting{Name: "account_username", Value: "root"})
	apiToken := database.APIToken{Name: "ci", TokenHash: "hash1", Prefix: "rsst_1234567", Scope: "read"}
	h.DB.Create(&apiToken)

	router := gin.New()
	router.GET("/api/backup/export", h.ExportBackup)
	router.POST("/api/backup/import", h.ImportBackup)
	w := performJSON(t, router, http.MethodGet, "/api/backup/export", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("export = %d body=%s", w.Code, w.Body.String())
	}
	exported := w.Body.Bytes()
	var payload service.BackupPayload
	if err := json.Unmarshal(exported, &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	if len(payload.Feeds) != 1 || len(payload.Articles) != 1 || len(payload.Rules) != 1 || len(payload.SavedFilters) != 1 {
		t.Fatalf("export content wrong: %+v", payload)
	}
	if strings.Contains(string(exported), "account_username") || strings.Contains(string(exported), "hash1") {
		t.Fatal("export leaked account or token data")
	}

	h.DB.Where("1 = 1").Delete(&database.Article{})
	h.DB.Where("1 = 1").Delete(&database.Feed{})
	h.DB.Where("1 = 1").Delete(&database.Folder{})
	h.DB.Where("1 = 1").Delete(&database.Rule{})
	h.DB.Where("1 = 1").Delete(&database.SavedFilter{})
	h.Settings.Update(settings.Settings{RetentionDays: 1, RetentionScope: "read", FetchConcurrency: 1, FetchInterval: "@every 1h"})

	req := multipartRequest(t, http.MethodPost, "/api/backup/import", "file", "backup.json", string(exported), nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("import = %d body=%s", w.Code, w.Body.String())
	}
	data := decodeJSON(t, w)["data"].(map[string]any)
	backupFile := data["backup_file"].(string)
	if _, err := os.Stat(filepath.Join(filepath.Dir(h.Config.DBPath), backupFile)); err != nil {
		t.Fatalf("pre-restore backup file missing: %v", err)
	}
	var feedCount, articleCount, ruleCount, filterCount, tokenCount, accountCount int64
	h.DB.Model(&database.Feed{}).Count(&feedCount)
	h.DB.Model(&database.Article{}).Count(&articleCount)
	h.DB.Model(&database.Rule{}).Count(&ruleCount)
	h.DB.Model(&database.SavedFilter{}).Count(&filterCount)
	h.DB.Model(&database.APIToken{}).Count(&tokenCount)
	h.DB.Model(&database.Setting{}).Where("name = ?", "account_username").Count(&accountCount)
	if feedCount != 1 || articleCount != 1 || ruleCount != 1 || filterCount != 1 || tokenCount != 1 || accountCount != 1 {
		t.Fatalf("restore counts wrong: feeds=%d articles=%d rules=%d filters=%d tokens=%d account=%d", feedCount, articleCount, ruleCount, filterCount, tokenCount, accountCount)
	}
	current := h.Settings.Get()
	if current.RetentionDays != 9 || current.RetentionScope != "all" || current.FetchConcurrency != 2 || current.FetchInterval != "@every 2h" {
		t.Fatalf("settings not restored: %+v", current)
	}
	var restored database.Article
	h.DB.First(&restored)
	if !restored.IsStarred || restored.Author != "Alice" {
		t.Fatalf("article state not restored: %+v", restored)
	}
	badReq := multipartRequest(t, http.MethodPost, "/api/backup/import", "file", "bad.json", "{not json", nil)
	badW := httptest.NewRecorder()
	router.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusBadRequest {
		t.Fatalf("invalid backup = %d", badW.Code)
	}
}

func TestOPMLPreviewAndSelectiveImport(t *testing.T) {
	h := newTodoTestHandler(t)
	existing := database.Feed{URL: "https://example.com/existing.xml", HasSynced: true}
	h.DB.Create(&existing)
	opml := `<?xml version="1.0"?><opml version="2.0"><body><outline text="技术"><outline text="前端"><outline text="New Feed" type="rss" xmlUrl="https://example.com/new.xml"/><outline text="Existing" type="rss" xmlUrl="https://example.com/existing.xml"/><outline text="Bad" type="rss" xmlUrl="ftp://example.com/bad.xml"/></outline></outline></body></opml>`
	router := gin.New()
	router.POST("/api/feeds/import/preview", h.PreviewImportFeeds)
	router.POST("/api/feeds/import", h.ImportFeeds)

	req := multipartRequest(t, http.MethodPost, "/api/feeds/import/preview", "file", "feeds.opml", opml, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("preview = %d body=%s", w.Code, w.Body.String())
	}
	preview := decodeJSON(t, w)["data"].(map[string]any)
	summary := preview["summary"].(map[string]any)
	if summary["new"].(float64) != 1 || summary["duplicate"].(float64) != 1 || summary["invalid"].(float64) != 1 || summary["new_folders"].(float64) != 1 {
		t.Fatalf("preview summary wrong: %v", summary)
	}
	entries := preview["entries"].([]any)
	if len(entries) != 3 || entries[0].(map[string]any)["status"] != "new" || entries[1].(map[string]any)["status"] != "duplicate" || entries[2].(map[string]any)["status"] != "invalid" {
		t.Fatalf("preview entries wrong: %v", entries)
	}
	if entries[0].(map[string]any)["folder"] != "技术 / 前端" {
		t.Fatalf("folder path wrong: %v", entries[0])
	}

	req = multipartRequest(t, http.MethodPost, "/api/feeds/import", "file", "feeds.opml", opml, map[string]string{
		"selected": "[0]", "auto_discover": "false", "fetch_mode": "none",
	})
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("import = %d body=%s", w.Code, w.Body.String())
	}
	importData := decodeJSON(t, w)["data"].(map[string]any)
	if importData["imported"].(float64) != 1 || importData["new_folders"].(float64) != 1 || importData["fetch_started"] != false {
		t.Fatalf("import data wrong: %v", importData)
	}
	var feed database.Feed
	if err := h.DB.Where("url = ?", "https://example.com/new.xml").First(&feed).Error; err != nil {
		t.Fatalf("new feed not imported: %v", err)
	}
	var folder database.Folder
	h.DB.First(&folder, *feed.FolderID)
	if folder.Name != "技术 / 前端" {
		t.Fatalf("folder = %q", folder.Name)
	}
	var feedCount int64
	h.DB.Model(&database.Feed{}).Count(&feedCount)
	if feedCount != 2 {
		t.Fatalf("feeds = %d, want 2", feedCount)
	}

	req = multipartRequest(t, http.MethodPost, "/api/feeds/import", "file", "feeds.opml", opml, map[string]string{"selected": "[99]"})
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad selection = %d", w.Code)
	}
}

func TestSearchHandlerSyntaxAndIgnoredExclusion(t *testing.T) {
	h := newTodoTestHandler(t)
	folder := database.Folder{Name: "技术"}
	h.DB.Create(&folder)
	feed := database.Feed{URL: "https://example.com/search", Title: "Tech", FolderID: &folder.ID, HasSynced: true}
	h.DB.Create(&feed)
	now := time.Now().UTC()
	articles := []database.Article{
		{FeedID: feed.ID, GUID: "s1", Title: "中文测试标题", PubDate: now, IsStarred: true},
		{FeedID: feed.ID, GUID: "s2", Title: "测试短词", PubDate: now.Add(-48 * time.Hour), IsRead: true},
		{FeedID: feed.ID, GUID: "s3", Title: "Hidden spam", PubDate: now, IsIgnored: true},
	}
	for i := range articles {
		if err := h.DB.Create(&articles[i]).Error; err != nil {
			t.Fatalf("create article: %v", err)
		}
	}
	router := gin.New()
	router.GET("/api/articles", h.GetArticles)
	doQuery := func(query string) []any {
		w := performJSON(t, router, http.MethodGet, "/api/articles?"+query, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("query %s = %d body=%s", query, w.Code, w.Body.String())
		}
		return decodeJSON(t, w)["data"].(map[string]any)["articles"].([]any)
	}
	if got := doQuery("read_status=all&q=is:starred"); len(got) != 1 || got[0].(map[string]any)["guid"] != "s1" {
		t.Fatalf("is:starred wrong: %v", got)
	}
	if got := doQuery("read_status=all&q=is:unread"); len(got) != 1 || got[0].(map[string]any)["guid"] != "s1" {
		t.Fatalf("is:unread wrong: %v", got)
	}
	if got := doQuery(fmt.Sprintf("read_status=all&q=feed:%d", feed.ID)); len(got) != 2 {
		t.Fatalf("feed filter wrong: %v", got)
	}
	if got := doQuery("read_status=all&q=folder:技术"); len(got) != 2 {
		t.Fatalf("folder filter wrong: %v", got)
	}
	if got := doQuery("read_status=all&q=中文测试"); len(got) != 1 {
		t.Fatalf("fts chinese wrong: %v", got)
	}
	if got := doQuery("read_status=all&q=测试"); len(got) != 2 {
		t.Fatalf("short chinese fallback wrong: %v", got)
	}
	cutoff := now.Add(-24 * time.Hour).Format("2006-01-02")
	if got := doQuery("read_status=all&q=after:" + cutoff); len(got) != 1 {
		t.Fatalf("after filter wrong: %v", got)
	}
	if w := performJSON(t, router, http.MethodGet, "/api/articles?q=after:bad-date", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid search syntax = %d, want 400", w.Code)
	}
}

func TestAPITokenEndpoints(t *testing.T) {
	h := newTodoTestHandler(t)
	router := gin.New()
	router.GET("/api/tokens", h.GetAPITokens)
	router.POST("/api/tokens", h.CreateAPIToken)
	router.DELETE("/api/tokens/:id", h.DeleteAPIToken)
	if w := performJSON(t, router, http.MethodPost, "/api/tokens", map[string]any{"name": "bad", "scope": "write"}); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid scope = %d", w.Code)
	}
	w := performJSON(t, router, http.MethodPost, "/api/tokens", map[string]any{"name": "ci", "scope": "read"})
	if w.Code != http.StatusOK {
		t.Fatalf("create token = %d body=%s", w.Code, w.Body.String())
	}
	data := decodeJSON(t, w)["data"].(map[string]any)
	plain, _ := data["token"].(string)
	id := int(data["id"].(float64))
	if !strings.HasPrefix(plain, "rsst_") || data["prefix"] == "" {
		t.Fatalf("token data wrong: %v", data)
	}
	var stored database.APIToken
	h.DB.First(&stored, id)
	if stored.TokenHash == plain || stored.TokenHash == "" {
		t.Fatal("token hash not stored hashed")
	}
	w = performJSON(t, router, http.MethodGet, "/api/tokens", nil)
	list := decodeJSON(t, w)["data"].([]any)
	if len(list) != 1 {
		t.Fatalf("token list len = %d", len(list))
	}
	if _, leaked := list[0].(map[string]any)["token"]; leaked {
		t.Fatal("list leaked token plaintext")
	}
	if w := performJSON(t, router, http.MethodDelete, fmt.Sprintf("/api/tokens/%d", id), nil); w.Code != http.StatusOK {
		t.Fatalf("delete token = %d", w.Code)
	}
}
