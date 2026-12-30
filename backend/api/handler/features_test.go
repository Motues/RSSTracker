package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"rss-tracker-backend/api/middleware"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/database"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newFeatureTestHandler(t *testing.T) *Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dsn := filepath.Join(t.TempDir(), "feature.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&database.Folder{}, &database.Feed{}, &database.Article{}, &database.ArticleTombstone{}, &database.Setting{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cfg := &config.Config{
		AppUsername:            config.DefaultUsername,
		AppPassword:            config.DefaultPassword,
		JWTSecret:              "test-secret",
		ArticleRetentionDays:   30,
		CleanupIntervalMinutes: 720,
		FetchInterval:          "8h",
		FetchConcurrency:       4,
	}
	return &Handler{DB: db, Config: cfg}
}

func decodeJSON(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return body
}

func TestGetArticlesSummaryAndTimeRange(t *testing.T) {
	h := newFeatureTestHandler(t)
	feed := database.Feed{URL: "https://example.com/feed", Title: "F", HasSynced: true}
	h.DB.Create(&feed)
	now := time.Now().UTC()
	create := func(guid, title, desc string, pub time.Time) database.Article {
		a := database.Article{FeedID: feed.ID, GUID: guid, Title: title, Description: desc, PubDate: pub}
		if err := h.DB.Create(&a).Error; err != nil {
			t.Fatalf("create article: %v", err)
		}
		return a
	}
	create("recent", "Recent", `<p>Hello <b>world</b></p><script>evil()</script>`, now.Add(-time.Hour))
	create("old", "Old", "old desc", now.AddDate(0, 0, -10))

	router := gin.New()
	router.GET("/api/articles", h.GetArticles)

	// 默认不返回完整 description，只返回纯文本摘要
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/articles?read_status=all", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	body := decodeJSON(t, w)
	data := body["data"].(map[string]any)
	articles := data["articles"].([]any)
	if len(articles) != 2 {
		t.Fatalf("articles = %d", len(articles))
	}
	first := articles[0].(map[string]any)
	if first["summary"] != "Hello world" {
		// script 标签内文本应被跳过
		t.Fatalf("summary = %q", first["summary"])
	}
	if first["description"] != "" {
		t.Fatalf("description should be omitted in list, got %q", first["description"])
	}

	// include_description=1 返回完整内容
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/articles?read_status=all&include_description=1", nil))
	body = decodeJSON(t, w)
	articles = body["data"].(map[string]any)["articles"].([]any)
	if !strings.Contains(articles[0].(map[string]any)["description"].(string), "<b>world</b>") {
		t.Fatalf("description not returned with include_description=1: %v", articles[0].(map[string]any)["description"])
	}

	// 时间范围筛选：range=7d 只返回最近一篇
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/articles?read_status=all&range=7d", nil))
	body = decodeJSON(t, w)
	articles = body["data"].(map[string]any)["articles"].([]any)
	if len(articles) != 1 || articles[0].(map[string]any)["title"] != "Recent" {
		t.Fatalf("range filter result = %v", articles)
	}
}

func TestUpdateFeedFolderFieldSemantics(t *testing.T) {
	h := newFeatureTestHandler(t)
	folder := database.Folder{Name: "News"}
	h.DB.Create(&folder)
	feed := database.Feed{URL: "https://example.com/feed", Title: "F"}
	h.DB.Create(&feed)

	router := gin.New()
	router.PUT("/api/feeds/:id", h.UpdateFeed)
	put := func(payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/feeds/1", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	// 移到分组
	if w := put(`{"folder_id":1}`); w.Code != http.StatusOK {
		t.Fatalf("move to folder status=%d body=%s", w.Code, w.Body.String())
	}
	var stored database.Feed
	h.DB.First(&stored, feed.ID)
	if stored.FolderID == nil || *stored.FolderID != folder.ID {
		t.Fatalf("folder_id = %v", stored.FolderID)
	}

	// 未传 folder_id 不改分组
	if w := put(`{"custom_title":"新标题"}`); w.Code != http.StatusOK {
		t.Fatalf("update title status=%d body=%s", w.Code, w.Body.String())
	}
	h.DB.First(&stored, feed.ID)
	if stored.FolderID == nil || *stored.FolderID != folder.ID {
		t.Fatalf("omitted folder_id changed folder: %v", stored.FolderID)
	}
	if stored.CustomTitle != "新标题" {
		t.Fatalf("custom title = %q", stored.CustomTitle)
	}

	// 显式 null 移到未分组
	if w := put(`{"folder_id":null}`); w.Code != http.StatusOK {
		t.Fatalf("move to none status=%d body=%s", w.Code, w.Body.String())
	}
	h.DB.First(&stored, feed.ID)
	if stored.FolderID != nil {
		t.Fatalf("folder_id should be nil, got %v", *stored.FolderID)
	}

	// 不存在的分组报错
	if w := put(`{"folder_id":9999}`); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown folder status = %d", w.Code)
	}

	// UpdateFolder 名称长度校验
	folderRouter := gin.New()
	folderRouter.PUT("/api/folders/:id", h.UpdateFolder)
	req := httptest.NewRequest(http.MethodPut, "/api/folders/1", strings.NewReader(`{"name":"`+strings.Repeat("长", 61)+`"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	folderRouter.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || decodeJSON(t, w)["message_key"] != "api.errors.folderNameTooLong" {
		t.Fatalf("long folder name: status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestManualCleanupValidationAndVacuum(t *testing.T) {
	h := newFeatureTestHandler(t)
	feed := database.Feed{URL: "https://example.com/feed", HasSynced: true}
	h.DB.Create(&feed)
	old := database.Article{FeedID: feed.ID, GUID: "old", PubDate: time.Now().UTC().AddDate(0, 0, -31), IsRead: true}
	h.DB.Create(&old)

	router := gin.New()
	router.POST("/api/maintenance/cleanup", h.ManualCleanup)
	call := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/maintenance/cleanup?"+query, nil))
		return w
	}

	for _, tc := range []struct{ query, key string }{
		{"days=abc", "api.errors.retentionDaysOutOfRange"},
		{"days=-1", "api.errors.retentionDaysOutOfRange"},
		{"days=999999", "api.errors.retentionDaysOutOfRange"},
		{"scope=bad", "api.errors.invalidRetentionScope"},
		{"vacuum=maybe", "api.errors.invalidRequest"},
	} {
		w := call(tc.query)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d body = %s", tc.query, w.Code, w.Body.String())
		}
		if got := decodeJSON(t, w)["message_key"]; got != tc.key {
			t.Fatalf("%s: key = %v, want %s", tc.query, got, tc.key)
		}
	}

	// 合法参数：删除超期已读文章并执行 VACUUM
	w := call("days=30&scope=read&vacuum=true")
	if w.Code != http.StatusOK {
		t.Fatalf("cleanup status = %d body = %s", w.Code, w.Body.String())
	}
	data := decodeJSON(t, w)["data"].(map[string]any)
	if data["deleted"].(float64) != 1 || data["vacuumed"] != true {
		t.Fatalf("cleanup data = %v", data)
	}
}

func TestGetFeedStatusDoesNotMutateUnreadCount(t *testing.T) {
	h := newFeatureTestHandler(t)
	feed := database.Feed{URL: "https://example.com/feed", Title: "F", HasSynced: true, UnreadCount: 99, FinalURL: "https://example.com/final"}
	h.DB.Create(&feed)
	h.DB.Create(&database.Article{FeedID: feed.ID, GUID: "a1", PubDate: time.Now().UTC(), IsRead: false})

	router := gin.New()
	router.GET("/api/feeds/status", h.GetFeedStatus)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/feeds/status", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	body := decodeJSON(t, w)
	feeds := body["data"].(map[string]any)["feeds"].([]any)
	item := feeds[0].(map[string]any)
	if item["unread_count"].(float64) != 1 {
		t.Fatalf("status unread_count = %v", item["unread_count"])
	}
	if _, ok := item["fetching"]; !ok {
		t.Fatal("status response should include fetching")
	}
	if item["final_url"] != "https://example.com/final" {
		t.Fatalf("final_url = %v", item["final_url"])
	}

	var stored database.Feed
	h.DB.First(&stored, feed.ID)
	if stored.UnreadCount != 99 {
		t.Fatalf("GET /feeds/status must not mutate unread_count: got %d", stored.UnreadCount)
	}
}

func TestMarkReadUnreadMaintainsUnreadCount(t *testing.T) {
	h := newFeatureTestHandler(t)
	feed := database.Feed{URL: "https://example.com/feed", HasSynced: true, UnreadCount: 2}
	h.DB.Create(&feed)
	article := database.Article{FeedID: feed.ID, GUID: "a1", PubDate: time.Now().UTC(), IsRead: false}
	h.DB.Create(&article)

	router := gin.New()
	router.PATCH("/api/articles/:id/read", h.MarkRead)
	router.PATCH("/api/articles/:id/unread", h.MarkUnread)
	call := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	path := "/api/articles/" + itoa(article.ID)

	for i := 0; i < 2; i++ {
		if w := call(http.MethodPatch, path+"/read"); w.Code != http.StatusOK {
			t.Fatalf("mark read status = %d body = %s", w.Code, w.Body.String())
		}
		var stored database.Feed
		h.DB.First(&stored, feed.ID)
		if stored.UnreadCount != 1 {
			t.Fatalf("after mark read #%d unread_count = %d, want 1", i+1, stored.UnreadCount)
		}
	}
	for i := 0; i < 2; i++ {
		if w := call(http.MethodPatch, path+"/unread"); w.Code != http.StatusOK {
			t.Fatalf("mark unread status = %d body = %s", w.Code, w.Body.String())
		}
		var stored database.Feed
		h.DB.First(&stored, feed.ID)
		if stored.UnreadCount != 2 {
			t.Fatalf("after mark unread #%d unread_count = %d, want 2", i+1, stored.UnreadCount)
		}
	}
}

func itoa(v uint) string {
	return strconv.FormatUint(uint64(v), 10)
}

func TestApplyFeedSuggestUsesNewURL(t *testing.T) {
	h := newFeatureTestHandler(t)
	oldHits := make(chan struct{}, 4)
	oldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		oldHits <- struct{}{}
		io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Old</title></channel></rss>`)
	}))
	defer oldSrv.Close()
	newHits := make(chan struct{}, 4)
	newSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		newHits <- struct{}{}
		io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>New</title></channel></rss>`)
	}))
	defer newSrv.Close()

	feed := database.Feed{URL: oldSrv.URL + "/old", SuggestedURL: newSrv.URL + "/new", FailCount: 3, IsFailed: true, LastError: "broken"}
	h.DB.Create(&feed)

	router := gin.New()
	router.POST("/api/feeds/:id/apply-suggest", h.ApplyFeedSuggest)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/feeds/1/apply-suggest", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("apply suggest status = %d body = %s", w.Code, w.Body.String())
	}

	select {
	case <-newHits:
	case <-time.After(3 * time.Second):
		t.Fatal("new URL was not fetched after apply-suggest")
	}
	select {
	case <-oldHits:
		t.Fatal("old URL must not be fetched after apply-suggest")
	default:
	}
	// 等待异步抓取写入标题，确认使用的是新链接
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var check database.Feed
		h.DB.First(&check, feed.ID)
		if check.Title == "New" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	var stored database.Feed
	h.DB.First(&stored, feed.ID)
	if stored.URL != newSrv.URL+"/new" || stored.SuggestedURL != "" || stored.FailCount != 0 || stored.IsFailed {
		t.Fatalf("feed after apply-suggest = %+v", stored)
	}
}

func TestOverviewAndHealthEndpoints(t *testing.T) {
	h := newFeatureTestHandler(t)
	h.Version = "1.2.3"
	h.Commit = "abc123"
	h.StartedAt = time.Now()

	folder := database.Folder{Name: "News"}
	h.DB.Create(&folder)
	h.DB.Create(&database.Feed{URL: "https://example.com/feed", Title: "F", FolderID: &folder.ID})

	router := gin.New()
	router.GET("/api/overview", h.Overview)
	router.GET("/api/health", h.Health)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("overview status = %d body = %s", w.Code, w.Body.String())
	}
	data := decodeJSON(t, w)["data"].(map[string]any)
	if len(data["feeds"].([]any)) != 1 || len(data["folders"].([]any)) != 1 {
		t.Fatalf("overview data = %v", data)
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("health status = %d body = %s", w.Code, w.Body.String())
	}
	health := decodeJSON(t, w)["data"].(map[string]any)
	if health["status"] != "ok" || health["version"] != "1.2.3" || health["commit"] != "abc123" {
		t.Fatalf("health data = %v", health)
	}
}

func TestImportOPMLRejectsOversizedAndInvalidURLs(t *testing.T) {
	h := newFeatureTestHandler(t)
	router := gin.New()
	router.POST("/api/feeds/import", h.ImportFeeds)

	makeRequest := func(content string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, _ := writer.CreateFormFile("file", "feeds.opml")
		io.WriteString(part, content)
		writer.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/feeds/import", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	// 非法 URL 跳过并计数
	w := makeRequest(`<?xml version="1.0"?><opml version="2.0"><body>
<outline text="bad1" xmlUrl="javascript:alert(1)"/>
<outline text="bad2" xmlUrl="not a url"/>
</body></opml>`)
	if w.Code != http.StatusOK {
		t.Fatalf("invalid url import status = %d body = %s", w.Code, w.Body.String())
	}
	data := decodeJSON(t, w)["data"].(map[string]any)
	if data["imported"].(float64) != 0 || data["invalid"].(float64) != 2 || data["skipped"].(float64) != 2 {
		t.Fatalf("invalid url import data = %v", data)
	}

	// 超大文件被拒绝
	oversized := `<?xml version="1.0"?><opml version="2.0"><body><!--` + strings.Repeat("x", maxOPMLBytes+128*1024) + `--></body></opml>`
	w = makeRequest(oversized)
	if w.Code != http.StatusBadRequest || decodeJSON(t, w)["message_key"] != "api.errors.fileTooLarge" {
		t.Fatalf("oversized import: status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAccountUpdateRotatesTokenAndLogoutAll(t *testing.T) {
	h := newAccountTestHandler(t)
	router := gin.New()
	router.POST("/api/login", h.Login)
	router.PUT("/api/account", h.UpdateAccount)
	router.POST("/api/account/logout-all", h.LogoutAll)
	router.GET("/api/protected", middleware.AuthMiddleware(h.Config.JWTSecret, h.Account.TokenVersion), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 200})
	})
	login := func(username, password string) string {
		w := accountRequest(t, router, http.MethodPost, "/api/login", map[string]any{"username": username, "password": password})
		if w.Code != http.StatusOK {
			t.Fatalf("login %s status = %d body = %s", username, w.Code, w.Body.String())
		}
		token, _ := decodeAccountResponse(t, w)["token"].(string)
		return token
	}
	protected := func(token string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/protected", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}

	oldToken := login(config.DefaultUsername, config.DefaultPassword)
	if code := protected(oldToken); code != http.StatusOK {
		t.Fatalf("old token protected status = %d", code)
	}

	// 修改密码后旧 Token 失效，响应里带新 Token
	w := accountRequest(t, router, http.MethodPut, "/api/account", map[string]any{
		"current_password": config.DefaultPassword,
		"new_password":     "new-password-1",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update account status = %d body = %s", w.Code, w.Body.String())
	}
	newToken, _ := decodeAccountResponse(t, w)["data"].(map[string]any)["token"].(string)
	if newToken == "" {
		t.Fatal("update account should return a fresh token")
	}
	if code := protected(oldToken); code != http.StatusUnauthorized {
		t.Fatalf("old token should be invalid after password change, got %d", code)
	}
	if code := protected(newToken); code != http.StatusOK {
		t.Fatalf("fresh token should be valid after account update, got %d", code)
	}

	// 退出所有设备后新 Token 也失效
	w = accountRequest(t, router, http.MethodPost, "/api/account/logout-all", nil)
	if w.Code != http.StatusOK || decodeAccountResponse(t, w)["message_key"] != "api.account.loggedOutAll" {
		t.Fatalf("logout-all status=%d body=%s", w.Code, w.Body.String())
	}
	if code := protected(newToken); code != http.StatusUnauthorized {
		t.Fatalf("token should be invalid after logout-all, got %d", code)
	}
}
