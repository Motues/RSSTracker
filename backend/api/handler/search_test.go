package handler

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/internal/database"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// openSearchMemoryDB 打开一个不建表的 SQLite 内存库（用于测试 FTS 不可用分支）。
func openSearchMemoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

// newSearchMemoryDB 打开一个带 folders/feeds/articles 表的 SQLite 内存库。
func newSearchMemoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := openSearchMemoryDB(t)
	if err := db.AutoMigrate(&database.Folder{}, &database.Feed{}, &database.Article{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

type searchSeed struct {
	techFolder database.Folder
	newsFolder database.Folder
	goFeed     database.Feed
	aiFeed     database.Feed
	rustFeed   database.Feed
}

func mustCreate(t *testing.T, db *gorm.DB, value any) {
	t.Helper()
	if err := db.Create(value).Error; err != nil {
		t.Fatalf("create %T: %v", value, err)
	}
}

func seedSearchFixture(t *testing.T, db *gorm.DB) searchSeed {
	t.Helper()

	tech := database.Folder{Name: "Tech"}
	news := database.Folder{Name: "News"}
	mustCreate(t, db, &tech)
	mustCreate(t, db, &news)

	goFeed := database.Feed{URL: "https://example.com/go", Title: "Go Weekly", CustomTitle: "Go 周刊", FolderID: &tech.ID, HasSynced: true}
	aiFeed := database.Feed{URL: "https://example.com/ai", Title: "AI Daily", FolderID: &news.ID, HasSynced: true}
	rustFeed := database.Feed{URL: "https://example.com/rust", Title: "Rust Blog", HasSynced: true}
	mustCreate(t, db, &goFeed)
	mustCreate(t, db, &aiFeed)
	mustCreate(t, db, &rustFeed)

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	articles := []database.Article{
		{FeedID: goFeed.ID, GUID: "s1", Title: "Kafka Streams in Production", Description: "event driven pipeline", PubDate: base, IsStarred: true},
		{FeedID: goFeed.ID, GUID: "s2", Title: "人工智能前沿", Description: "golang search engine", PubDate: time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), IsRead: true},
		{FeedID: aiFeed.ID, GUID: "s3", Title: "Machine Learning Notes", Description: "neural networks", PubDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
		{FeedID: rustFeed.ID, GUID: "s4", Title: "Rust Async Runtime", Description: "tokio executor", PubDate: time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC), IsRead: true, IsStarred: true},
		{FeedID: rustFeed.ID, GUID: "s5", Title: "智能搜索", Description: "articles_fts 中文搜索", PubDate: base},
	}
	for i := range articles {
		mustCreate(t, db, &articles[i])
	}

	return searchSeed{
		techFolder: tech,
		newsFolder: news,
		goFeed:     goFeed,
		aiFeed:     aiFeed,
		rustFeed:   rustFeed,
	}
}

func searchTitles(t *testing.T, db *gorm.DB, raw string) []string {
	t.Helper()
	search, err := parseArticleSearch(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	var rows []database.Article
	if err := search.apply(db.Model(&database.Article{})).Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatalf("search %q: %v", raw, err)
	}
	titles := make([]string, 0, len(rows))
	for _, row := range rows {
		titles = append(titles, row.Title)
	}
	return titles
}

func assertSearchTitles(t *testing.T, db *gorm.DB, raw string, want ...string) {
	t.Helper()
	got := searchTitles(t, db, raw)
	sort.Strings(got)
	sort.Strings(want)
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("search %q = %v, want %v", raw, got, want)
	}
}

// searchSQL 返回 apply 生成的 SQL（不实际执行），用于断言 FTS / LIKE 分支。
func searchSQL(t *testing.T, db *gorm.DB, raw string) string {
	t.Helper()
	search, err := parseArticleSearch(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	var rows []database.Article
	return db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return search.apply(tx.Model(&database.Article{})).Find(&rows)
	})
}

func TestParseArticleSearch(t *testing.T) {
	t.Run("operators and terms", func(t *testing.T) {
		search, err := parseArticleSearch(`is:UNREAD IS:starred Feed:12 feed:"Go 周刊" folder:none FOLDER:tech after:2026-01-01 before:2026-02-01 "hello world" foo bar author:alice`)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if !reflect.DeepEqual(search.read, []bool{false}) {
			t.Fatalf("read = %v", search.read)
		}
		if !reflect.DeepEqual(search.starred, []bool{true}) {
			t.Fatalf("starred = %v", search.starred)
		}
		if !reflect.DeepEqual(search.feeds, []string{"12", "Go 周刊"}) {
			t.Fatalf("feeds = %v", search.feeds)
		}
		if !reflect.DeepEqual(search.folders, []string{"none", "tech"}) {
			t.Fatalf("folders = %v", search.folders)
		}
		wantAfter := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		if len(search.after) != 1 || !search.after[0].Equal(wantAfter) || search.after[0].Location() != time.UTC {
			t.Fatalf("after = %v", search.after)
		}
		wantBefore := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
		if len(search.before) != 1 || !search.before[0].Equal(wantBefore) || search.before[0].Location() != time.UTC {
			t.Fatalf("before = %v", search.before)
		}
		wantTerms := []string{"hello world", "foo", "bar", "author:alice"}
		if !reflect.DeepEqual(search.terms, wantTerms) {
			t.Fatalf("terms = %v, want %v", search.terms, wantTerms)
		}
	})

	t.Run("is aliases are case-insensitive", func(t *testing.T) {
		search, err := parseArticleSearch("IS:UNREAD is:read Is:Starred is:unstarred")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if !reflect.DeepEqual(search.read, []bool{false, true}) {
			t.Fatalf("read = %v", search.read)
		}
		if !reflect.DeepEqual(search.starred, []bool{true, false}) {
			t.Fatalf("starred = %v", search.starred)
		}
		if len(search.terms) != 0 {
			t.Fatalf("terms = %v", search.terms)
		}
	})

	t.Run("quoted phrase keeps colon and escaped quote", func(t *testing.T) {
		search, err := parseArticleSearch(`"is:unread" "say \"hi\""`)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		want := []string{"is:unread", `say "hi"`}
		if !reflect.DeepEqual(search.terms, want) {
			t.Fatalf("terms = %v, want %v", search.terms, want)
		}
	})

	t.Run("unknown prefix is free text", func(t *testing.T) {
		search, err := parseArticleSearch("author:alice node:js")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		want := []string{"author:alice", "node:js"}
		if !reflect.DeepEqual(search.terms, want) {
			t.Fatalf("terms = %v, want %v", search.terms, want)
		}
	})

	t.Run("blank input", func(t *testing.T) {
		search, err := parseArticleSearch("   ")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if !reflect.DeepEqual(search, articleSearch{}) {
			t.Fatalf("search = %+v", search)
		}
	})

	t.Run("invalid dates return apperr", func(t *testing.T) {
		for _, raw := range []string{"after:2026-13-01", "before:2026-02-30", "after:yesterday"} {
			_, err := parseArticleSearch(raw)
			if err == nil {
				t.Fatalf("parse %q: expected error", raw)
			}
			key, params, ok := apperr.Details(err)
			if !ok || key != "api.errors.invalidSearchQuery" {
				t.Fatalf("parse %q: key=%q params=%v ok=%v", raw, key, params, ok)
			}
			if detail, _ := params["detail"].(string); detail == "" {
				t.Fatalf("parse %q: missing detail in %v", raw, params)
			}
		}
	})
}

func TestSearchApplyConditions(t *testing.T) {
	db := newSearchMemoryDB(t)
	if err := database.SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS: %v", err)
	}
	fixture := seedSearchFixture(t, db)

	goFeedID := fmt.Sprintf("feed:%d", fixture.goFeed.ID)
	rustFeedID := fmt.Sprintf("feed:%d", fixture.rustFeed.ID)
	techFolderID := fmt.Sprintf("folder:%d", fixture.techFolder.ID)

	cases := []struct {
		raw  string
		want []string
	}{
		{"is:unread", []string{"Kafka Streams in Production", "Machine Learning Notes", "智能搜索"}},
		{"is:read", []string{"人工智能前沿", "Rust Async Runtime"}},
		{"is:starred", []string{"Kafka Streams in Production", "Rust Async Runtime"}},
		{"is:unstarred", []string{"人工智能前沿", "Machine Learning Notes", "智能搜索"}},
		{"is:unread is:starred", []string{"Kafka Streams in Production"}},
		{"is:read is:unstarred", []string{"人工智能前沿"}},
		{goFeedID, []string{"Kafka Streams in Production", "人工智能前沿"}},
		{`feed:"Go 周刊"`, []string{"Kafka Streams in Production", "人工智能前沿"}},
		{"feed:AI", []string{"Machine Learning Notes"}},
		{"feed:go", []string{"Kafka Streams in Production", "人工智能前沿"}},
		{"feed:example.com/rust", []string{"Rust Async Runtime", "智能搜索"}},
		{goFeedID + " " + rustFeedID, nil},
		{techFolderID, []string{"Kafka Streams in Production", "人工智能前沿"}},
		{"folder:tech", []string{"Kafka Streams in Production", "人工智能前沿"}},
		{"folder:TECH", []string{"Kafka Streams in Production", "人工智能前沿"}},
		{"folder:none", []string{"Rust Async Runtime", "智能搜索"}},
		{"folder:news", []string{"Machine Learning Notes"}},
		{techFolderID + " folder:none", nil},
		{"after:2026-01-01", []string{"Kafka Streams in Production", "人工智能前沿", "Machine Learning Notes", "智能搜索"}},
		{"after:2026-02-01", []string{"Machine Learning Notes"}},
		{"before:2026-01-01", []string{"Rust Async Runtime"}},
		{"after:2026-01-01 before:2026-02-01", []string{"Kafka Streams in Production", "人工智能前沿", "智能搜索"}},
		{"golang", []string{"人工智能前沿"}},
		{"GOLANG", []string{"人工智能前沿"}},
		{"Go", []string{"人工智能前沿"}},
		{"tok", []string{"Rust Async Runtime"}},
		{"人工智能", []string{"人工智能前沿"}},
		{"智能搜", []string{"智能搜索"}},
		{"智能", []string{"人工智能前沿", "智能搜索"}},
		{"中文", []string{"智能搜索"}},
		{"golang 智能", []string{"人工智能前沿"}},
		{"智能 搜索", []string{"智能搜索"}},
		{`"search engine"`, []string{"人工智能前沿"}},
		{"kafka production", []string{"Kafka Streams in Production"}},
		{"feed:%", nil},
		{"feed:_", nil},
		{"folder:%", nil},
		{"folder:_", nil},
	}
	for _, tc := range cases {
		assertSearchTitles(t, db, tc.raw, tc.want...)
	}
}

func TestSearchFTSBranchSelection(t *testing.T) {
	db := newSearchMemoryDB(t)
	if err := database.SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS: %v", err)
	}
	seedSearchFixture(t, db)

	long, err := parseArticleSearch("人工智能")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !long.usesFTS() {
		t.Fatal("expected FTS for term with >=3 runes")
	}
	if sql := searchSQL(t, db, "人工智能"); !strings.Contains(sql, "articles_fts MATCH") {
		t.Fatalf("expected FTS query, got SQL: %s", sql)
	}

	// 恰好 3 个字符也满足 trigram 的最短长度，应走 FTS。
	three, err := parseArticleSearch("智能搜")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !three.usesFTS() {
		t.Fatal("expected FTS for term with exactly 3 runes")
	}

	short, err := parseArticleSearch("智能")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if short.usesFTS() {
		t.Fatal("expected LIKE fallback for 2-rune term")
	}
	shortSQL := searchSQL(t, db, "智能")
	if strings.Contains(shortSQL, "articles_fts MATCH") || !strings.Contains(shortSQL, "LIKE") {
		t.Fatalf("expected LIKE query, got SQL: %s", shortSQL)
	}

	// 功能结果：>=3 字走 FTS，2 字走 LIKE，二者都应命中。
	assertSearchTitles(t, db, "人工智能", "人工智能前沿")
	assertSearchTitles(t, db, "智能", "人工智能前沿", "智能搜索")
}

func TestSearchLikeFallbackWhenFTSUnavailable(t *testing.T) {
	db := newSearchMemoryDB(t)
	feed := database.Feed{URL: "https://example.com/fallback", Title: "Fallback", HasSynced: true}
	mustCreate(t, db, &feed)
	article := database.Article{FeedID: feed.ID, GUID: "fb1", Title: "Kafka Streams", Description: "distributed log", PubDate: time.Now().UTC()}
	mustCreate(t, db, &article)

	// 在缺少 articles 表的库上初始化失败，进程级 FTS 状态被置为不可用。
	if err := database.SetupFTS(openSearchMemoryDB(t)); err == nil {
		t.Fatal("SetupFTS without articles table should fail")
	}
	if database.FTSAvailable() {
		t.Fatal("FTSAvailable() = true after failed SetupFTS")
	}
	if sql := searchSQL(t, db, "kafka"); strings.Contains(sql, "articles_fts MATCH") || !strings.Contains(sql, "LIKE") {
		t.Fatalf("expected LIKE fallback when FTS unavailable, got SQL: %s", sql)
	}
	assertSearchTitles(t, db, "kafka", "Kafka Streams")

	// 恢复状态，避免影响同包后续测试。
	if err := database.SetupFTS(db); err != nil {
		t.Fatalf("restore FTS: %v", err)
	}
	if !database.FTSAvailable() {
		t.Fatal("FTSAvailable() = false after restoring FTS")
	}
}

func TestSearchFreeTextSafety(t *testing.T) {
	db := newSearchMemoryDB(t)
	if err := database.SetupFTS(db); err != nil {
		t.Fatalf("SetupFTS: %v", err)
	}
	feed := database.Feed{URL: "https://example.com/safety", Title: "Safety", HasSynced: true}
	mustCreate(t, db, &feed)

	pub := time.Now().UTC()
	articles := []database.Article{
		{FeedID: feed.ID, GUID: "q1", Title: `He said "mark"`, Description: `C:\temp\data path`, PubDate: pub},
		{FeedID: feed.ID, GUID: "q2", Title: "100%_done", Description: "literal percent", PubDate: pub},
		{FeedID: feed.ID, GUID: "q3", Title: "100XXdone", Description: "placeholder", PubDate: pub},
		{FeedID: feed.ID, GUID: "q4", Title: `a\b`, Description: "backslash", PubDate: pub},
	}
	for i := range articles {
		mustCreate(t, db, &articles[i])
	}

	// 引号短语内的转义引号：FTS 查询需要把内部双引号转义为两个双引号。
	assertSearchTitles(t, db, `"said \"mark\""`, `He said "mark"`)
	// 反斜杠在 FTS 查询中是普通字符。
	assertSearchTitles(t, db, "C:\\temp", `He said "mark"`)
	// 短词回退 LIKE 时，%、_、反斜杠都必须按字面量匹配。
	assertSearchTitles(t, db, "%_", "100%_done")
	// 长词走 FTS 时，%、_ 也应按字面量匹配。
	assertSearchTitles(t, db, "100%_done", "100%_done")
	// 以反斜杠结尾的 2 字符词走 LIKE。
	assertSearchTitles(t, db, "a\\", `a\b`)
	// 单个反斜杠（1 字符）走 LIKE，命中标题/描述里含反斜杠的文章。
	assertSearchTitles(t, db, "\\", `He said "mark"`, `a\b`)
}
