package database

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMigrateNormalizesTimesToUTCWithBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&Folder{}, &Feed{}, &Article{}, &ArticleTombstone{}, &Setting{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}

	cst := time.FixedZone("CST", 8*3600)
	local := time.Date(2026, 6, 2, 10, 0, 0, 0, cst) // 02:00 UTC
	feed := Feed{URL: "https://example.com/feed", HasSynced: true, LastFetch: local, LastFetchAttempt: local, NextFetchAt: local}
	if err := db.Create(&feed).Error; err != nil {
		t.Fatalf("create feed: %v", err)
	}
	article := Article{FeedID: feed.ID, GUID: "g1", Title: "A", PubDate: local}
	if err := db.Create(&article).Error; err != nil {
		t.Fatalf("create article: %v", err)
	}
	tombstone := ArticleTombstone{FeedID: feed.ID, GUID: "g0", RemovedAt: local}
	if err := db.Create(&tombstone).Error; err != nil {
		t.Fatalf("create tombstone: %v", err)
	}

	// 迁移前确实存的是 +08:00
	var before string
	db.Raw("SELECT CAST(pub_date AS TEXT) FROM articles WHERE id = ?", article.ID).Scan(&before)
	if !strings.HasSuffix(before, "+08:00") {
		t.Fatalf("expected +08:00 before migration, got %q", before)
	}

	if err := Migrate(db, dbPath); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// 备份文件存在
	backups, _ := filepath.Glob(dbPath + ".bak-*")
	if len(backups) == 0 {
		t.Fatal("expected a backup file before time normalization")
	}

	var after string
	db.Raw("SELECT CAST(pub_date AS TEXT) FROM articles WHERE id = ?", article.ID).Scan(&after)
	if !strings.HasSuffix(after, "+00:00") {
		t.Fatalf("pub_date not normalized to UTC text: %q", after)
	}
	var stored Article
	if err := db.First(&stored, article.ID).Error; err != nil {
		t.Fatalf("reload article: %v", err)
	}
	if !stored.PubDate.Equal(local) || stored.PubDate.Location() != time.UTC {
		t.Fatalf("pub_date instant/location changed: %v (%s)", stored.PubDate, stored.PubDate.Location())
	}

	var storedFeed Feed
	db.First(&storedFeed, feed.ID)
	for name, value := range map[string]time.Time{
		"last_fetch":         storedFeed.LastFetch,
		"last_fetch_attempt": storedFeed.LastFetchAttempt,
		"next_fetch_at":      storedFeed.NextFetchAt,
	} {
		if !value.Equal(local) || value.Location() != time.UTC {
			t.Fatalf("feed.%s not normalized: %v (%s)", name, value, value.Location())
		}
	}
	var storedTombstone ArticleTombstone
	db.First(&storedTombstone, tombstone.ID)
	if !storedTombstone.RemovedAt.Equal(local) || storedTombstone.RemovedAt.Location() != time.UTC {
		t.Fatalf("removed_at not normalized: %v (%s)", storedTombstone.RemovedAt, storedTombstone.RemovedAt.Location())
	}

	// 复合索引存在
	assertIndexExists(t, db, "articles", "idx_articles_pubdate_id")
	assertIndexExists(t, db, "articles", "idx_articles_read_pubdate_id")
	assertIndexExists(t, db, "articles", "idx_articles_feed_read_pubdate_id")
	assertIndexExists(t, db, "articles", "idx_articles_starred_pubdate_id")
	assertIndexExists(t, db, "feeds", "idx_feeds_folder_sort")

	// 再次迁移应幂等，不再产生新的备份
	if err := Migrate(db, dbPath); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	backups2, _ := filepath.Glob(dbPath + ".bak-*")
	if len(backups2) != len(backups) {
		t.Fatalf("second migration should not create another backup: %d -> %d", len(backups), len(backups2))
	}
}

func assertIndexExists(t *testing.T, db *gorm.DB, table, index string) {
	t.Helper()
	var count int64
	db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND name = ?", table, index).Scan(&count)
	if count != 1 {
		t.Fatalf("index %s on %s not found", index, table)
	}
}

func TestParseStoredTime(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Time
	}{
		{"2026-06-02 10:00:00+08:00", time.Date(2026, 6, 2, 2, 0, 0, 0, time.UTC)},
		{"2026-06-02 02:00:00+00:00", time.Date(2026, 6, 2, 2, 0, 0, 0, time.UTC)},
		{"2026-06-02T10:00:00+08:00", time.Date(2026, 6, 2, 2, 0, 0, 0, time.UTC)},
		{"2026-06-02 02:00:00", time.Date(2026, 6, 2, 2, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, ok := parseStoredTime(tc.raw)
		if !ok || !got.Equal(tc.want) {
			t.Fatalf("parseStoredTime(%q) = %v, %v; want %v", tc.raw, got, ok, tc.want)
		}
	}
	if _, ok := parseStoredTime("not-a-time"); ok {
		t.Fatal("invalid time should fail")
	}
}
