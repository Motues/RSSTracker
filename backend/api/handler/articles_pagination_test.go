package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"rss-tracker-backend/internal/database"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 分页回归测试：验证游标分页在「边读边翻页」时不会漏条/重条，
// 这正是 offset 分页在 read_status=unread 下无法避免的问题。

func newPaginationTestHandler(t *testing.T) *Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dsn := filepath.Join(t.TempDir(), "paging.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&database.Folder{}, &database.Feed{}, &database.Article{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return &Handler{DB: db}
}

// seedArticles 写入 n 篇未读文章，第 i 篇的 pub_date 为 base+i 小时（越大越新）
func seedArticles(t *testing.T, h *Handler, n int) {
	t.Helper()
	feed := database.Feed{URL: "http://example.com/feed", Title: "测试源"}
	if err := h.DB.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		article := database.Article{
			FeedID:  feed.ID,
			GUID:    fmt.Sprintf("guid-%d", i),
			Title:   fmt.Sprintf("article %d", i),
			Link:    fmt.Sprintf("http://example.com/%d", i),
			PubDate: base.Add(time.Duration(i) * time.Hour),
		}
		if err := h.DB.Create(&article).Error; err != nil {
			t.Fatalf("create article: %v", err)
		}
	}
}

func requestArticles(t *testing.T, h *Handler, query string) (ids []uint, nextCursor string) {
	t.Helper()
	router := gin.New()
	router.GET("/api/articles", h.GetArticles)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/articles?"+query, nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data struct {
			Articles []struct {
				ID uint `json:"id"`
			} `json:"articles"`
			NextCursor string `json:"next_cursor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, a := range resp.Data.Articles {
		ids = append(ids, a.ID)
	}
	return ids, resp.Data.NextCursor
}

// 读完第一页后翻页，第二页必须正好接在第一页后面
func TestCursorPaginationContinuesAfterReading(t *testing.T) {
	h := newPaginationTestHandler(t)
	seedArticles(t, h, 30)

	all, _ := requestArticles(t, h, "size=30&read_status=unread")
	if len(all) != 30 {
		t.Fatalf("expected 30 articles, got %d", len(all))
	}

	page1, cursor1 := requestArticles(t, h, "size=10&read_status=unread")
	if len(page1) != 10 || cursor1 == "" {
		t.Fatalf("page1 len = %d, cursor = %q", len(page1), cursor1)
	}

	// 模拟用户读掉第一页的前 3 篇：未读集合缩小，offset 分页从这里开始漂移
	for _, id := range page1[:3] {
		if err := h.DB.Model(&database.Article{}).Where("id = ?", id).
			Update("is_read", true).Error; err != nil {
			t.Fatalf("mark read: %v", err)
		}
	}

	page2, _ := requestArticles(t, h,
		"size=10&read_status=unread&page=2&cursor="+url.QueryEscape(cursor1))
	if len(page2) != 10 {
		t.Fatalf("page2 len = %d, want 10", len(page2))
	}
	for i := range page2 {
		if page2[i] != all[10+i] {
			t.Fatalf("page2[%d] = %d, want %d (游标分页不应跳过已读文章)", i, page2[i], all[10+i])
		}
	}

	// 第一页重新拉取时会跳过已读的 3 篇，但仍然从最新的未读开始
	page1Again, _ := requestArticles(t, h, "size=10&read_status=unread")
	if page1Again[0] != all[3] {
		t.Fatalf("page1 again starts at %d, want %d", page1Again[0], all[3])
	}
}

// pub_date 完全相同的文章必须有稳定顺序，否则翻页仍会重复或漏条
func TestCursorPaginationStableWithDuplicatePubDates(t *testing.T) {
	h := newPaginationTestHandler(t)
	feed := database.Feed{URL: "http://example.com/feed", Title: "测试源"}
	if err := h.DB.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	sameTime := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		article := database.Article{
			FeedID:  feed.ID,
			GUID:    fmt.Sprintf("dup-%d", i),
			Title:   fmt.Sprintf("dup %d", i),
			PubDate: sameTime,
		}
		if err := h.DB.Create(&article).Error; err != nil {
			t.Fatalf("create article: %v", err)
		}
	}

	seen := map[uint]bool{}
	var order []uint
	cursor := ""
	for page := 0; page < 10; page++ {
		query := "size=3&read_status=unread"
		if cursor != "" {
			query += "&cursor=" + url.QueryEscape(cursor)
		}
		ids, next := requestArticles(t, h, query)
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			if seen[id] {
				t.Fatalf("article %d 在翻页过程中重复出现", id)
			}
			seen[id] = true
			order = append(order, id)
		}
		cursor = next
		if cursor == "" {
			break
		}
	}

	if len(order) != 10 {
		t.Fatalf("翻页共取到 %d 篇，want 10", len(order))
	}
}

// 升序排序下也要按同一组排序键往后翻
func TestCursorPaginationAscending(t *testing.T) {
	h := newPaginationTestHandler(t)
	seedArticles(t, h, 12)

	page1, cursor1 := requestArticles(t, h, "size=5&sort=asc&read_status=unread")
	if len(page1) != 5 || cursor1 == "" {
		t.Fatalf("page1 len = %d, cursor = %q", len(page1), cursor1)
	}
	page2, _ := requestArticles(t, h,
		"size=5&sort=asc&read_status=unread&cursor="+url.QueryEscape(cursor1))
	if len(page2) != 5 {
		t.Fatalf("page2 len = %d, want 5", len(page2))
	}
	// 升序时 id 递增，且第二页第一条必须比第一页最后一条大
	if page2[0] <= page1[len(page1)-1] {
		t.Fatalf("ascending page2[0] = %d should be greater than page1 last = %d", page2[0], page1[len(page1)-1])
	}
}

// 总数正好是 size 的整数倍时，最后一页不应再给出游标，否则前端会多出一个空白页
func TestCursorPaginationNoExtraPageWhenExactMultiple(t *testing.T) {
	h := newPaginationTestHandler(t)
	seedArticles(t, h, 10)

	page1, cursor1 := requestArticles(t, h, "size=5&read_status=unread")
	if len(page1) != 5 || cursor1 == "" {
		t.Fatalf("page1 len = %d, cursor = %q", len(page1), cursor1)
	}
	page2, cursor2 := requestArticles(t, h,
		"size=5&read_status=unread&cursor="+url.QueryEscape(cursor1))
	if len(page2) != 5 {
		t.Fatalf("page2 len = %d, want 5", len(page2))
	}
	if cursor2 != "" {
		t.Fatalf("last page cursor = %q, want empty", cursor2)
	}
}

// 非法游标应返回 400，而不是悄悄退回第一页
func TestCursorPaginationRejectsInvalidCursor(t *testing.T) {
	h := newPaginationTestHandler(t)
	seedArticles(t, h, 3)

	router := gin.New()
	router.GET("/api/articles", h.GetArticles)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/articles?cursor=not-a-cursor", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}
